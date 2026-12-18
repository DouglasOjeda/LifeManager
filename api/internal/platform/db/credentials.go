package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// credentialMaxAge is how long fetched credentials are trusted before
	// the next new connection fetches them again.
	credentialMaxAge = 5 * time.Minute
	// fetchTimeout bounds one Secrets Manager call, so a hung call cannot
	// hold up every new connection.
	fetchTimeout = 10 * time.Second
	// sqlstateInvalidPassword is what Postgres returns for a wrong password.
	sqlstateInvalidPassword = "28P01"
)

// credentials are the username and password Postgres accepts.
type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// secretFetcher reads the current credentials. Secrets Manager in prod, a
// fake in tests.
type secretFetcher interface {
	fetch(ctx context.Context) (credentials, error)
}

// credentialCache hands out credentials for new connections. RDS rotates
// the master password every 7 days, so reading it once at startup would
// break every new connection after the next rotation. Instead the cache
// refetches when its copy is older than maxAge, and right after Postgres
// rejects a password (invalidate). A rotation then costs at most one failed
// connection attempt.
//
// The mutex is held during the fetch on purpose: when several connections
// open at once, one fetches and the rest wait for its result.
type credentialCache struct {
	fetcher secretFetcher
	maxAge  time.Duration
	now     func() time.Time

	mu        sync.Mutex
	creds     credentials
	fetchedAt time.Time
	valid     bool
}

func newCredentialCache(f secretFetcher) *credentialCache {
	return &credentialCache{fetcher: f, maxAge: credentialMaxAge, now: time.Now}
}

// get returns cached credentials, fetching first when there are none, they
// are older than maxAge, or they were invalidated. A failed fetch is not
// cached: the next call tries again.
func (c *credentialCache) get(ctx context.Context) (credentials, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.valid && c.now().Sub(c.fetchedAt) < c.maxAge {
		return c.creds, nil
	}
	creds, err := c.fetcher.fetch(ctx)
	if err != nil {
		return credentials{}, err
	}
	c.creds, c.fetchedAt, c.valid = creds, c.now(), true
	return creds, nil
}

// invalidate makes the next get fetch fresh credentials.
func (c *credentialCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.valid = false
}

// useCredentialCache makes every new connection in the pool take its user
// and password from cache, and invalidates the cache when Postgres says the
// password is wrong.
func useCredentialCache(pc *pgxpool.Config, cache *credentialCache) {
	pc.BeforeConnect = func(ctx context.Context, cc *pgx.ConnConfig) error {
		creds, err := cache.get(ctx)
		if err != nil {
			return fmt.Errorf("getting database credentials: %w", err)
		}
		cc.User = creds.Username
		cc.Password = creds.Password
		return nil
	}
	// pgxpool has no hook for a failed connect, but pgx reports the result
	// of every connect to a ConnectTracer on the connection config.
	pc.ConnConfig.Tracer = authFailureTracer{cache: cache}
}

// authFailureTracer invalidates the cache when a connect fails because the
// password was wrong, which is what happens right after a rotation. The
// Tracer field is typed as a QueryTracer, and pgx checks for ConnectTracer
// on top of it, so the query methods exist but do nothing.
type authFailureTracer struct {
	cache *credentialCache
}

var _ pgx.ConnectTracer = authFailureTracer{}

func (authFailureTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (authFailureTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (authFailureTracer) TraceConnectStart(ctx context.Context, _ pgx.TraceConnectStartData) context.Context {
	return ctx
}

func (t authFailureTracer) TraceConnectEnd(_ context.Context, data pgx.TraceConnectEndData) {
	if isAuthError(data.Err) {
		t.cache.invalidate()
	}
}

func isAuthError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == sqlstateInvalidPassword
}

// secretsManagerFetcher reads an RDS managed secret.
type secretsManagerFetcher struct {
	client   *secretsmanager.Client
	secretID string
}

// newSecretsManagerFetcher builds a client with the default credential chain
// (the EC2 instance role in prod, your AWS profile on a laptop). The region
// comes from the secret's ARN, so AWS_REGION does not have to be set.
func newSecretsManagerFetcher(ctx context.Context, secretARN string) (*secretsManagerFetcher, error) {
	parsed, err := arn.Parse(secretARN)
	if err != nil {
		return nil, fmt.Errorf("parsing DB_SECRET_ARN: %w", err)
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(parsed.Region))
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}
	return &secretsManagerFetcher{client: secretsmanager.NewFromConfig(awsCfg), secretID: secretARN}, nil
}

func (f *secretsManagerFetcher) fetch(ctx context.Context) (credentials, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	out, err := f.client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(f.secretID)})
	if err != nil {
		return credentials{}, fmt.Errorf("reading database secret: %w", err)
	}
	return parseSecret(aws.ToString(out.SecretString))
}

// parseSecret reads the RDS secret JSON, {"username":"...","password":"..."}.
// The error never includes the secret itself.
func parseSecret(s string) (credentials, error) {
	var c credentials
	if err := json.Unmarshal([]byte(s), &c); err != nil {
		return credentials{}, errors.New("database secret is not valid JSON")
	}
	if c.Username == "" || c.Password == "" {
		return credentials{}, errors.New("database secret is missing username or password")
	}
	return c, nil
}

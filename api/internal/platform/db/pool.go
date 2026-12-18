package db

import (
	"context"
	"crypto/x509"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
)

// rdsCABundle holds the root CAs that sign RDS server certificates in
// us-east-1, from https://truststore.pki.rds.amazonaws.com/us-east-1/us-east-1-bundle.pem.
// The roots are valid until 2061 and later; replace the file if AWS ever
// adds a new CA and the instance moves to it.
//
//go:embed certs/rds-us-east-1-bundle.pem
var rdsCABundle []byte

// Connect creates a connection pool and pings the database so a bad address
// or password fails here instead of on the first query. The server, `server
// migrate` and lmctl all connect through here.
func Connect(ctx context.Context, cfg config.DB) (*pgxpool.Pool, error) {
	pc, err := poolConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("creating pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}
	return pool, nil
}

// poolConfig builds the pool settings. With a URL (local dev) that is all
// there is. With a secret (RDS) the connection uses TLS checked against the
// RDS CAs, and every new connection takes its user and password from a
// cache of the Secrets Manager secret.
func poolConfig(ctx context.Context, cfg config.DB) (*pgxpool.Config, error) {
	if !cfg.UsesSecret() {
		pc, err := pgxpool.ParseConfig(cfg.URL)
		if err != nil {
			// The URL may hold a password, so it is not echoed.
			return nil, errors.New("parsing DATABASE_URL: invalid connection string")
		}
		return pc, nil
	}

	pc, err := rdsPoolConfig(cfg)
	if err != nil {
		return nil, err
	}
	fetcher, err := newSecretsManagerFetcher(ctx, cfg.SecretARN)
	if err != nil {
		return nil, err
	}
	useCredentialCache(pc, newCredentialCache(fetcher))
	return pc, nil
}

// rdsPoolConfig points at the RDS endpoint with sslmode=verify-full: the
// connection is encrypted and the server must present a certificate for
// cfg.Host signed by one of the embedded RDS roots. User and password are
// filled in per connection by useCredentialCache.
func rdsPoolConfig(cfg config.DB) (*pgxpool.Config, error) {
	u := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:     "/" + cfg.Name,
		RawQuery: "sslmode=verify-full",
	}
	pc, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, fmt.Errorf("building RDS connection config: %w", err)
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(rdsCABundle) {
		return nil, errors.New("loading embedded RDS CA bundle: no certificates found")
	}
	tlsCfg := pc.ConnConfig.TLSConfig
	if tlsCfg == nil || len(pc.ConnConfig.Fallbacks) > 0 {
		return nil, errors.New("building RDS connection config: expected TLS with no plaintext fallback")
	}
	// verify-full already set ServerName to the host and turned on
	// verification; only the trusted roots change, from the system store to
	// the RDS ones.
	tlsCfg.RootCAs = roots
	return pc, nil
}

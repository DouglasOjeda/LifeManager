package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
)

// fakeFetcher returns its results in order (repeating the last one) and
// counts calls.
type fakeFetcher struct {
	mu      sync.Mutex
	results []fetchResult
	calls   int
}

type fetchResult struct {
	creds credentials
	err   error
}

func (f *fakeFetcher) fetch(context.Context) (credentials, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.results[min(f.calls, len(f.results)-1)]
	f.calls++
	return r.creds, r.err
}

func (f *fakeFetcher) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// fakeClock is a settable now().
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestCache(f *fakeFetcher) (*credentialCache, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	c := newCredentialCache(f)
	c.now = clock.now
	return c, clock
}

var (
	credsA = credentials{Username: "admin", Password: "first"}
	credsB = credentials{Username: "admin", Password: "second"}
)

func TestCredentialCache(t *testing.T) {
	ctx := t.Context()
	f := &fakeFetcher{results: []fetchResult{{creds: credsA}, {creds: credsB}, {creds: credsA}}}
	c, clock := newTestCache(f)

	steps := []struct {
		name      string
		before    func()
		want      credentials
		wantCalls int
	}{
		{name: "first get fetches", want: credsA, wantCalls: 1},
		{name: "second get is cached", want: credsA, wantCalls: 1},
		{name: "still cached just under max age", before: func() { clock.advance(credentialMaxAge - time.Second) }, want: credsA, wantCalls: 1},
		{name: "refetches at max age", before: func() { clock.advance(time.Second) }, want: credsB, wantCalls: 2},
		{name: "fresh copy is cached again", before: func() { clock.advance(time.Minute) }, want: credsB, wantCalls: 2},
		{name: "invalidate forces a refetch", before: c.invalidate, want: credsA, wantCalls: 3},
		{name: "cached after the forced refetch", want: credsA, wantCalls: 3},
	}
	for _, s := range steps {
		if s.before != nil {
			s.before()
		}
		got, err := c.get(ctx)
		if err != nil {
			t.Fatalf("%s: get: %v", s.name, err)
		}
		if got != s.want {
			t.Errorf("%s: got %+v, want %+v", s.name, got, s.want)
		}
		if n := f.count(); n != s.wantCalls {
			t.Errorf("%s: fetch calls = %d, want %d", s.name, n, s.wantCalls)
		}
	}
}

func TestCredentialCacheDoesNotCacheErrors(t *testing.T) {
	boom := errors.New("secrets manager down")
	f := &fakeFetcher{results: []fetchResult{{err: boom}, {creds: credsA}}}
	c, _ := newTestCache(f)

	if _, err := c.get(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("first get err = %v, want %v", err, boom)
	}
	got, err := c.get(t.Context())
	if err != nil {
		t.Fatalf("second get: %v", err)
	}
	if got != credsA || f.count() != 2 {
		t.Fatalf("got %+v after %d calls, want %+v after 2", got, f.count(), credsA)
	}
}

func TestCredentialCacheFailedRefetchKeepsNothing(t *testing.T) {
	// After an invalidate, a failed fetch must not fall back to the old
	// password: it is known to be wrong.
	f := &fakeFetcher{results: []fetchResult{{creds: credsA}, {err: errors.New("down")}, {creds: credsB}}}
	c, _ := newTestCache(f)

	if _, err := c.get(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.invalidate()
	if _, err := c.get(t.Context()); err == nil {
		t.Fatal("get after invalidate and failed fetch returned no error")
	}
	if got, err := c.get(t.Context()); err != nil || got != credsB {
		t.Fatalf("get = %+v, %v, want %+v", got, err, credsB)
	}
}

func TestCredentialCacheConcurrentGetsFetchOnce(t *testing.T) {
	f := &fakeFetcher{results: []fetchResult{{creds: credsA}}}
	c, _ := newTestCache(f)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if got, err := c.get(t.Context()); err != nil || got != credsA {
				t.Errorf("get = %+v, %v", got, err)
			}
		})
	}
	wg.Wait()
	if n := f.count(); n != 1 {
		t.Fatalf("fetch calls = %d, want 1", n)
	}
}

func TestAuthFailureTracerInvalidatesOnlyOnBadPassword(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		wantInvalidate bool
	}{
		{name: "success", err: nil},
		{name: "bad password", err: fmt.Errorf("connect: %w", &pgconn.PgError{Code: "28P01"}), wantInvalidate: true},
		{name: "unknown database", err: fmt.Errorf("connect: %w", &pgconn.PgError{Code: "3D000"})},
		{name: "network error", err: errors.New("dial tcp: connection refused")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeFetcher{results: []fetchResult{{creds: credsA}}}
			c, _ := newTestCache(f)
			if _, err := c.get(t.Context()); err != nil {
				t.Fatal(err)
			}

			authFailureTracer{cache: c}.TraceConnectEnd(t.Context(), pgx.TraceConnectEndData{Err: tt.err})

			if _, err := c.get(t.Context()); err != nil {
				t.Fatal(err)
			}
			want := 1
			if tt.wantInvalidate {
				want = 2
			}
			if n := f.count(); n != want {
				t.Fatalf("fetch calls = %d, want %d", n, want)
			}
		})
	}
}

func TestUseCredentialCacheSetsUserAndPassword(t *testing.T) {
	pc, err := pgxpool.ParseConfig("postgres://ignored:ignored@localhost/x")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeFetcher{results: []fetchResult{{creds: credsA}}}
	c, _ := newTestCache(f)
	useCredentialCache(pc, c)

	cc := pc.ConnConfig.Copy()
	if err := pc.BeforeConnect(t.Context(), cc); err != nil {
		t.Fatalf("BeforeConnect: %v", err)
	}
	if cc.User != credsA.Username || cc.Password != credsA.Password {
		t.Fatalf("user/password = %q/%q, want %q/%q", cc.User, cc.Password, credsA.Username, credsA.Password)
	}
	if _, ok := cc.Tracer.(pgx.ConnectTracer); !ok {
		t.Fatal("connection config has no ConnectTracer")
	}
}

func TestParseSecret(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    credentials
		wantErr bool
	}{
		{name: "rds shape", in: `{"username":"lifemanager_admin","password":"p@ss"}`, want: credentials{Username: "lifemanager_admin", Password: "p@ss"}},
		{name: "extra fields ignored", in: `{"username":"u","password":"p","engine":"postgres"}`, want: credentials{Username: "u", Password: "p"}},
		{name: "not json", in: `hunter2`, wantErr: true},
		{name: "no password", in: `{"username":"u"}`, wantErr: true},
		{name: "no username", in: `{"password":"p"}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSecret(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRDSPoolConfig(t *testing.T) {
	pc, err := rdsPoolConfig(config.DB{SecretARN: "arn", Host: "lifemanager.abc.us-east-1.rds.amazonaws.com", Port: 5432, Name: "lifemanager"})
	if err != nil {
		t.Fatalf("rdsPoolConfig: %v", err)
	}
	cc := pc.ConnConfig
	if cc.Host != "lifemanager.abc.us-east-1.rds.amazonaws.com" || cc.Port != 5432 || cc.Database != "lifemanager" {
		t.Fatalf("host/port/db = %s/%d/%s", cc.Host, cc.Port, cc.Database)
	}
	if len(cc.Fallbacks) != 0 {
		t.Fatalf("has %d fallbacks, want none (no plaintext retry)", len(cc.Fallbacks))
	}
	tlsCfg := cc.TLSConfig
	if tlsCfg == nil || tlsCfg.InsecureSkipVerify || tlsCfg.RootCAs == nil {
		t.Fatalf("TLS config does not verify against the RDS roots: %+v", tlsCfg)
	}
	if tlsCfg.ServerName != cc.Host {
		t.Fatalf("ServerName = %q, want %q", tlsCfg.ServerName, cc.Host)
	}
	//nolint:staticcheck // Subjects is deprecated for system pools only; this pool is built from PEM.
	if n := len(tlsCfg.RootCAs.Subjects()); n != 3 {
		t.Fatalf("RDS roots = %d, want 3 (RSA2048, RSA4096, ECC384)", n)
	}
}

// TestRotationAgainstRealPostgres checks the whole loop against the test
// database: the first secret holds a stale password, Postgres rejects it
// with 28P01, the tracer invalidates the cache, and the next connection
// fetches the new password and gets in. Without the tracer the stale
// password would stay cached for five minutes.
func TestRotationAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	user := u.User.Username()
	password, _ := u.User.Password()

	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeFetcher{results: []fetchResult{
		{creds: credentials{Username: user, Password: "stale-" + password}},
		{creds: credentials{Username: user, Password: password}},
	}}
	useCredentialCache(pc, newCredentialCache(f))

	pool, err := pgxpool.NewWithConfig(t.Context(), pc)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := pool.Ping(t.Context()); !isAuthError(err) {
		t.Fatalf("first ping err = %v, want SQLSTATE 28P01", err)
	}
	if err := pool.Ping(t.Context()); err != nil {
		t.Fatalf("second ping: %v", err)
	}
	if n := f.count(); n != 2 {
		t.Fatalf("fetch calls = %d, want 2", n)
	}
}

// Package testutil holds helpers for integration tests that need a real
// Postgres.
package testutil

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/db"
)

// NewTestDB returns a pool connected to a fresh schema in the test database
// (TEST_DATABASE_URL) with every migration applied. The schema is dropped
// when the test ends, so tests can run in parallel without seeing each
// other's rows. The test is skipped when TEST_DATABASE_URL is unset.
func NewTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set: run `cp .env.example .env && make db-up`, then use make test-api")
	}

	// t.Context() is cancelled before cleanups run, so cleanups use their
	// own context.
	ctx := t.Context()
	schema := "test_" + randomHex(t, 8)
	quoted := pgx.Identifier{schema}.Sanitize()

	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connecting to test database: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()

	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatalf("creating schema %s: %v", schema, err)
	}
	t.Cleanup(func() {
		conn, err := pgx.Connect(context.Background(), dsn)
		if err != nil {
			t.Errorf("connecting to drop schema %s: %v", schema, err)
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Errorf("dropping schema %s: %v", schema, err)
		}
	})

	// public stays on the path for extensions (citext lives there).
	searchPath := schema + ",public"

	schemaDSN, err := withSearchPath(dsn, searchPath)
	if err != nil {
		t.Fatalf("building test DSN: %v", err)
	}
	if err := db.Migrate(ctx, config.DB{URL: schemaDSN}); err != nil {
		t.Fatalf("migrating schema %s: %v", schema, err)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parsing TEST_DATABASE_URL: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = searchPath
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("creating test pool: %v", err)
	}
	// Registered after the drop, so it runs first: the pool closes before
	// the schema is dropped.
	t.Cleanup(pool.Close)

	return pool
}

// withSearchPath adds a search_path runtime parameter to a URL style DSN.
func withSearchPath(dsn, searchPath string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("search_path", searchPath)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("reading random bytes: %v", err)
	}
	return hex.EncodeToString(b)
}

// Package db holds database plumbing shared by the whole API: the connection
// pool and schema migrations.
package db

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	dbfiles "github.com/DouglasOjeda/LifeManager/api/db"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
)

// migrateLockID is the Postgres advisory lock key held while migrating.
// Any fixed number works; it only has to be the same for every caller.
const migrateLockID int64 = 7_243_901_116

// Migrate applies every pending up migration embedded in the binary to the
// database cfg points at. Running it again when everything is applied is a
// no op. It connects through Connect, so RDS credentials from Secrets
// Manager work the same as for the server.
//
// Concurrent runs (two deploys, or parallel tests) wait for each other on a
// Postgres advisory lock instead of racing. The lock is blocking, so a waiter
// starts the moment the previous run finishes. goose's own session locker
// polls every 5 seconds, which made parallel tests crawl.
func Migrate(ctx context.Context, cfg config.DB) error {
	pool, err := Connect(ctx, cfg)
	if err != nil {
		return fmt.Errorf("connecting for migrations: %w", err)
	}
	defer pool.Close()
	// goose wants a database/sql handle; this one borrows from the pool.
	// Closing it leaves the pool open, hence the separate Close above.
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()

	lockConn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("connecting for migration lock: %w", err)
	}
	defer func() { _ = lockConn.Close() }()
	if _, err := lockConn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrateLockID); err != nil {
		return fmt.Errorf("taking migration lock: %w", err)
	}
	// Closing the session also releases the lock, so this is belt and braces.
	defer func() {
		_, _ = lockConn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrateLockID)
	}()

	migrations, err := fs.Sub(dbfiles.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("reading embedded migrations: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations,
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return fmt.Errorf("creating migration provider: %w", err)
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}
	for _, r := range results {
		slog.InfoContext(ctx, "applied migration", "file", r.Source.Path, "duration", r.Duration)
	}
	return nil
}

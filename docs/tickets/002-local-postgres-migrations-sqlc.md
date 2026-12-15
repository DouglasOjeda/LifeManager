# 002: Local Postgres, migrations and sqlc

**Depends on:** 001
**Phase:** Foundation

## Goal

Run Postgres locally in Docker, apply goose migrations, and generate typed Go from SQL with sqlc. After this, every later ticket adds tables by writing a migration and queries by writing SQL.

## Context

ARCHITECTURE.md: "Stack", "Data rules", "Local development". We use pgx/v5 as the driver and sqlc in pgx mode.

## Scope

1. `docker-compose.yml` at repo root with two services:
   - `db`: `postgres:17`, port `5432:5432`, user/password/db `lifemanager`/`lifemanager`/`lifemanager`, named volume `pgdata`, healthcheck with `pg_isready`.
   - `db_test`: `postgres:17`, port `5433:5432`, db `lifemanager_test`, no volume (tmpfs is fine, data is throwaway), healthcheck.
2. `.env.example` gets:
   ```
   DATABASE_URL=postgres://lifemanager:lifemanager@localhost:5432/lifemanager?sslmode=disable
   TEST_DATABASE_URL=postgres://lifemanager:lifemanager@localhost:5433/lifemanager_test?sslmode=disable
   ```
3. `api/db/migrations/00001_init.sql`: goose format (`-- +goose Up` / `-- +goose Down`). Content: `CREATE EXTENSION IF NOT EXISTS citext;` only. (`gen_random_uuid()` is built into Postgres 13+, no extension needed.) Real tables come in 006.
4. `api/db/embed.go`:
   ```go
   package db
   import "embed"
   //go:embed migrations/*.sql
   var Migrations embed.FS
   ```
5. `api/internal/platform/db/migrate.go`: `func Migrate(ctx context.Context, dsn string) error` that uses goose's Go API (`goose.NewProvider` with the embedded FS, dialect postgres) to apply all up migrations. This is what prod uses later, so the binary needs no files on disk.
6. `api/internal/platform/db/pool.go`: `func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error)` that creates a pool, pings, and returns it.
7. `api/sqlc.yaml` (version 2): engine postgresql, schema `db/migrations`, queries `db/queries`, gen go package `store`, out `internal/store`, `sql_package: pgx/v5`, `emit_json_tags: true`, `json_tags_case_style: snake`, `emit_empty_slices: true`. Add type overrides so `uuid` maps to `github.com/google/uuid.UUID` and nullable uuid to `github.com/google/uuid.NullUUID` (or `pgtype.UUID` if simpler, but pick one and note it in ARCHITECTURE.md under "Data rules").
8. `api/db/queries/health.sql` with one query `-- name: Ping :one SELECT 1::int AS ok;` so sqlc has something to generate.
9. `api/internal/platform/testutil/db.go`: `func NewTestDB(t *testing.T) *pgxpool.Pool`. Reads `TEST_DATABASE_URL`, creates a uniquely named schema (`test_<random>`), sets `search_path` on the pool config to it, runs migrations into it, and drops the schema in `t.Cleanup`. Skip the test with a clear message if `TEST_DATABASE_URL` is unset. This lets tests run in parallel without stepping on each other.
10. Makefile targets: `db-up` (`docker compose up -d --wait db db_test`), `db-down`, `db-reset` (down with volume, up, migrate), `migrate` (runs `go run ./cmd/server migrate`, see note), `sqlc` (`cd api && go tool sqlc generate`), `db-shell` (`docker compose exec db psql -U lifemanager`).
11. `cmd/server/main.go`: if `os.Args[1] == "migrate"`, read `DATABASE_URL`, run `Migrate`, exit 0. Otherwise keep the placeholder behaviour.
12. One test `api/internal/platform/db/migrate_test.go` using `testutil.NewTestDB` that calls `store.New(pool).Ping(ctx)` and expects 1.

## Out of scope

Real tables (006). Config package (003). The goose migration search path in testutil can be simple; do not over engineer.

## Notes

- Load `.env` for local commands in the Makefile with `include .env` + `export` guarded by `-include` so it does not fail when `.env` is missing.
- New migration command for later tickets: `cd api && go tool goose -dir db/migrations create <name> sql`. Document this in the Makefile as `make migration name=foo`. Goose uses timestamps by default; pass `-s` for sequential numbering so files read `00002_...`.

## Acceptance criteria

- [ ] `make db-up` starts both databases and waits until healthy.
- [ ] `make migrate` applies `00001_init.sql`; running it again is a no-op.
- [ ] `make sqlc` generates `api/internal/store/` and the code compiles.
- [ ] `make test-api` runs the Ping test against `db_test` and passes.
- [ ] `make migration name=example` creates `api/db/migrations/00002_example.sql` (then delete it, do not commit it).

## Test steps

```
cp .env.example .env
make db-up && make migrate && make migrate
make sqlc && make test-api
```

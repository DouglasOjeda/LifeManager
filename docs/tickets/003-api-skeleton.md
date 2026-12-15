# 003: Go API skeleton

**Depends on:** 002
**Phase:** Foundation

## Goal

A real HTTP server with config, logging, JSON helpers, error format, health check and graceful shutdown. Every later endpoint plugs into this.

## Context

ARCHITECTURE.md: "API conventions", "Core vs modules", "Auth and security" (only the header and origin parts apply now).

## Scope

1. **Config** `internal/platform/config/config.go`. Load from env vars into a struct. Fail fast with a clear error listing every missing required var.
   | Var | Default | Notes |
   | --- | --- | --- |
   | `APP_ENV` | `local` | `local` or `prod` |
   | `HTTP_ADDR` | `:8080` | |
   | `DATABASE_URL` | required | |
   | `APP_ORIGIN` | `http://localhost:5173` | Used for Origin check and cookie Secure flag |
   | `ORIGIN_VERIFY_SECRET` | empty | If set, `/api` requests without matching `X-Origin-Verify` header get 403. Used in prod behind CloudFront (ticket 016/017). |
   | `LOG_LEVEL` | `info` | |
   Add all of them to `.env.example`.
2. **Logging** `internal/platform/logging`: `log/slog`, JSON handler when `APP_ENV=prod`, text handler locally.
3. **HTTP helpers** `internal/platform/httpx`:
   - `WriteJSON(w, status, v)`.
   - `DecodeJSON(r, &v)`: limits body to 1 MB, disallows unknown fields, returns `ValidationError` on bad JSON.
   - Error types: `ValidationError{Message string; Fields map[string]string}`, `ErrNotFound`, `ErrForbidden`, `ErrUnauthenticated`, `ErrConflict`. `WriteError(w, r, err)` maps them to the JSON error shape and status codes in ARCHITECTURE.md. Unknown errors log with the request id and return `internal` 500 with a generic message.
   - A `Handler` adapter: `type HandlerFunc func(w http.ResponseWriter, r *http.Request) error` plus `func H(f HandlerFunc) http.HandlerFunc` that calls `WriteError` when `f` returns an error. Handlers in later tickets use this so they can just `return err`.
4. **Middleware** (chi v5):
   - Request id (chi `middleware.RequestID`), real IP, recoverer that logs panics and returns the 500 JSON shape.
   - Request logger using slog: method, path, status, duration, request id. Never log bodies or cookies.
   - `OriginCheck(appOrigin)`: for non GET/HEAD/OPTIONS requests, require `Origin` header equal to `APP_ORIGIN`, else 403 `forbidden`.
   - `OriginVerify(secret)`: no op when secret is empty.
   - `NoStore`: sets `Cache-Control: no-store` and `X-Content-Type-Options: nosniff` on every API response.
5. **Router** `internal/platform/server/server.go`: builds the chi router. Mount `/api/v1` sub router with the middleware above. Add:
   - `GET /api/v1/health` returns `{"status":"ok"}` and checks the DB with `Ping` (returns 503 with `{"status":"db_unavailable"}` if the DB is down).
   - A place where modules mount later: `r.Mount("/budget", budget.Routes(deps))` will go here. For now leave a comment.
   - `Deps` struct in `internal/platform/server` holding pool, queries, config, logger. Later tickets add services to it.
6. **main.go**: subcommands `serve` (default) and `migrate`. `serve` loads config, connects DB, builds router, starts `http.Server` with sane timeouts (read header 5s, read 15s, write 30s, idle 60s), and shuts down gracefully on SIGINT/SIGTERM with a 10s timeout. In `local` env, `serve` runs migrations on startup; in `prod` it does not (deploys run `migrate` explicitly).
7. **Hot reload**: Makefile `api` target uses `air` via `go tool air` (add as a tool dependency) with a small `.air.toml` in `api/`.

## Out of scope

Auth, users, any real resource. CORS (not needed, Vite proxies).

## Acceptance criteria

- [ ] `make api` starts the server and `curl localhost:8080/api/v1/health` returns `{"status":"ok"}`.
- [ ] Stopping Postgres makes health return 503 `db_unavailable` without crashing the server.
- [ ] `curl -X POST localhost:8080/api/v1/health` with no Origin returns 403 with the error JSON shape (405 is also acceptable if the route only allows GET, but test the origin middleware with a unit test either way).
- [ ] Unit tests for `WriteError` mapping every error type to the right status and body.
- [ ] Unit tests for `OriginCheck` and `OriginVerify`.
- [ ] Missing `DATABASE_URL` prints a clear error and exits non zero.
- [ ] `go tool golangci-lint run ./...` is clean.

## Test steps

```
make db-up && make api
curl -i localhost:8080/api/v1/health
make test-api && make lint-api
```

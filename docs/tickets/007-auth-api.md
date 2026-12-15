# 007: Auth API: login, logout, me, sessions

**Depends on:** 006
**Phase:** Core

## Goal

Users can log in with email and password, get a session cookie, call `/me`, and log out. Middleware loads the session on every request and enforces roles. This is the security backbone, so it gets more tests than anything else.

## Context

ARCHITECTURE.md: "Auth and security", "Households and roles", "API conventions". No signup endpoint. Users are created by `lmctl` (ticket 008).

## Scope

### Package `internal/core/auth`

1. `password.go`:
   - `HashPassword(pw string) (string, error)`: argon2id, params `time=2, memory=64*1024 (64 MB), threads=2, keyLen=32`, 16 byte random salt, PHC format `$argon2id$v=19$m=65536,t=2,p=2$<salt b64>$<hash b64>`.
   - `VerifyPassword(pw, encoded string) (bool, error)`: parses the params from the string (so params can change later), constant time compare.
   - `ValidatePasswordPolicy(pw string) error`: min 12 chars, max 128.
2. `tokens.go`: `NewSessionToken() (token string, hash []byte)` with 32 bytes from `crypto/rand`, base64url no padding; hash is sha256 of the token string.
3. `service.go`: `Service` with methods:
   - `Login(ctx, email, password, userAgent, ip) (token string, user User, err error)`. Looks up the user. If not found, still runs a dummy `VerifyPassword` against a fixed hash so timing does not reveal whether the email exists. Wrong password or disabled user returns `ErrInvalidCredentials` (same error either way). Picks the user's first household membership; error if none. Creates the session with expiry now + 30 days.
   - `Authenticate(ctx, token) (Principal, error)`: hashes the token, loads the session. If less than 15 days remain, extends `expires_at` to now + 30 days and updates `last_seen_at` (only touch at most once per minute to avoid a write per request).
   - `Logout(ctx, token)`.
   - `Principal` struct: `UserID`, `HouseholdID`, `Role`, `Email`, `DisplayName`, `SessionID`.
4. `middleware.go`:
   - `LoadSession(svc)`: reads cookie `lm_session`; if valid, puts `Principal` in the request context. If missing or invalid, continues without a principal (does not reject).
   - `RequireAuth`: 401 `unauthenticated` if no principal.
   - `RequireRole(roles ...Role)`: 403 `forbidden` if the principal's role is not in the list. Role is loaded fresh from `household_members` (see 006).
   - `PrincipalFrom(ctx) (Principal, bool)` and `MustPrincipal(ctx) Principal` helpers.
   - Convenience: `CanWrite = RequireRole(Owner, Editor)`.
5. `ratelimit.go`: in memory limiter keyed by IP and by lowercased email, 10 failed attempts per 15 minutes each, returns 429 `rate_limited`. Use a simple map + mutex with periodic cleanup, or `golang.org/x/time/rate`. Successful login resets the email counter.

### Endpoints (mounted at `/api/v1/auth`)

| Method | Path | Auth | Body / Response |
| --- | --- | --- | --- |
| POST | `/login` | none | `{"email","password"}` → 200 `{"user": {...}, "household": {"id","name","role"}}` and sets cookie |
| POST | `/logout` | required | 204, clears cookie, deletes session |
| GET | `/me` | required | same shape as login response |

Cookie: name `lm_session`, `HttpOnly`, `Secure` when `APP_ORIGIN` starts with `https`, `SameSite=Lax`, `Path=/`, `Max-Age` 30 days. Logout sets `Max-Age=-1`.

User JSON: `{"id","email","display_name"}`. Never return `password_hash`.

### Wiring

- Add `auth.Service` to `server.Deps`. Apply `LoadSession` to the whole `/api/v1` router.
- Background goroutine in `serve` that runs `DeleteExpiredSessions` once an hour.

## Notes from earlier tickets

- **Client IP:** read it with chi's `middleware.GetClientIP(r.Context())`. Since 003 the router uses `middleware.ClientIPFromRemoteAddr` (in `internal/platform/server/server.go`), not `middleware.RealIP`, which chi deprecated because it trusts any `X-Forwarded-For` a client sends. Locally this is the real client. In prod every request would arrive from Caddy, so ticket 016 must switch to the header CloudFront and Caddy really set. Until then the per IP limit is only meaningful locally; the per email limit works everywhere.
- **From 006, do this first:** before writing any session code, add a sqlc override in `api/sqlc.yaml` so `timestamptz` maps to `time.Time` (and the nullable one to `*time.Time`), then run `make sqlc` and fix the 006 tests and `testutil` that build `pgtype.Timestamptz`. Otherwise `pgtype.Timestamptz{Time: t, Valid: true}` spreads through the auth code. `user_agent` stays `pgtype.Text` and `ip` stays `*netip.Addr`.
- **From 006, session lookup:** `GetSessionByTokenHash` already drops expired sessions and disabled users in SQL (it compares against the database `now()`), and returns `pgx.ErrNoRows` for both. It does not check membership. `GetMembership` returns `pgx.ErrNoRows` when the user is no longer in the session's household; treat that as unauthenticated, not as a 500.
- **From 006, testing expiry:** the expiry check in `GetSessionByTokenHash` and `DeleteExpiredSessions` uses the database clock (`now()`), not Go's. Faking the Go clock cannot make a session expire. The "expired session → 401" test has to insert a session whose `expires_at` is already in the past (see `internal/core/auth/store_test.go`).
- **From 006, JSON:** `store.User` has a `password_hash` json tag (sqlc emits tags for every column). Never encode `store.User` directly; map it to the `{"id","email","display_name"}` shape.
- **From 006, test users:** `testutil.CreateHouseholdWithUser` sets `password_hash` to `testutil.UnusableHash`, which no password matches. `LoginAs` should set a real hash with `UpdateUserPassword` (or create its own session row) before logging in.

## Out of scope

Signup, password reset, email verification, household switching, invites, "remember me" toggle, MFA.

## Tests (required)

- Password: hash then verify ok; wrong password fails; two hashes of the same password differ; verify a hash with different params still works.
- Policy: 11 chars rejected, 12 accepted.
- Login: success sets cookie with the right flags; wrong password → 401 with `unauthenticated` code and generic message "invalid email or password"; unknown email → same response; disabled user → same response.
- Rate limit: 11th failed attempt → 429.
- `/me` without cookie → 401; with valid cookie → 200; with expired session → 401; with a tampered token → 401.
- Logout: cookie cleared, old token no longer works.
- Sliding expiry: a session with 10 days left gets extended; one with 20 days left does not.
- `RequireRole`: viewer gets 403 on a test route wrapped with `CanWrite`, editor and owner get through.
- Origin check: POST `/login` without matching Origin → 403.

Use `httptest` + `testutil.NewTestDB`. Create a `testutil.LoginAs(t, srv, role) *http.Cookie` helper for later tickets.

## Acceptance criteria

- [ ] All tests above pass.
- [ ] No endpoint or log line ever includes a password, hash, or raw session token.
- [ ] Manual curl flow in test steps works.

## Test steps

```
make test-api
# after ticket 008 exists you can also do it by hand:
curl -i -c jar -H 'Origin: http://localhost:5173' -H 'Content-Type: application/json' \
  -d '{"email":"you@example.com","password":"..."}' localhost:8080/api/v1/auth/login
curl -i -b jar localhost:8080/api/v1/auth/me
```

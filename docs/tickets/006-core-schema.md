# 006: Core schema: users, households, sessions

**Depends on:** 003
**Phase:** Core

## Goal

Create the tables that every other feature hangs off: users, households, household members with roles, and sessions. Plus the sqlc queries for them.

## Context

ARCHITECTURE.md: "Households and roles", "Data rules", "Auth and security".

## Scope

1. Migration `api/db/migrations/00002_core_users_households.sql`:

```sql
-- +goose Up
CREATE TABLE users (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email         CITEXT NOT NULL UNIQUE,
  display_name  TEXT NOT NULL,
  password_hash TEXT NOT NULL,
  disabled_at   TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE households (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name       TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TYPE household_role AS ENUM ('owner', 'editor', 'viewer');

CREATE TABLE household_members (
  household_id UUID NOT NULL REFERENCES households(id) ON DELETE CASCADE,
  user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role         household_role NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (household_id, user_id)
);
CREATE INDEX household_members_user_idx ON household_members(user_id);

CREATE TABLE sessions (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  token_hash   BYTEA NOT NULL UNIQUE,      -- sha256 of the cookie token
  user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  household_id UUID NOT NULL REFERENCES households(id) ON DELETE CASCADE,
  expires_at   TIMESTAMPTZ NOT NULL,
  last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  user_agent   TEXT,
  ip           INET,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE INDEX sessions_expires_idx ON sessions(expires_at);

-- +goose Down
DROP TABLE sessions;
DROP TABLE household_members;
DROP TYPE household_role;
DROP TABLE households;
DROP TABLE users;
```

The session stores `household_id` so every request knows its household without another lookup. The role is NOT copied into the session; it is read fresh from `household_members` on each request (one indexed lookup) so a role change takes effect right away.

2. Queries `api/db/queries/users.sql`: `CreateUser`, `GetUserByEmail`, `GetUserByID`, `UpdateUserPassword`, `DisableUser`.
3. Queries `api/db/queries/households.sql`: `CreateHousehold`, `AddHouseholdMember`, `GetMembership(user_id, household_id)` returning role, `ListMembershipsForUser` ordered by `created_at`, `ListHouseholdMembers`.
4. Queries `api/db/queries/sessions.sql`: `CreateSession`, `GetSessionByTokenHash` (joins users, returns user fields too, excludes disabled users and expired sessions in the WHERE clause), `TouchSession(id, last_seen_at, expires_at)`, `DeleteSession`, `DeleteSessionsForUser`, `DeleteExpiredSessions`.
5. Run `make sqlc`.
6. Tests in `internal/core/household/store_test.go` (or similar) that use `testutil.NewTestDB` to: create a user, a household, add member as owner, read back membership, and confirm email uniqueness is case insensitive (`A@x.com` vs `a@x.com` conflicts).
7. Add to `platform/testutil`: `CreateHouseholdWithUser(t, pool, role) (householdID, userID)`. Later tickets use this a lot.

## Out of scope

Password hashing and login logic (007). HTTP endpoints.

## Acceptance criteria

- [ ] `make migrate` applies cleanly on a fresh DB, and `goose down` back to 00001 works.
- [ ] `make sqlc` output compiles; `sqlc diff` clean.
- [ ] Tests pass, including the case insensitive email test.
- [ ] `testutil.CreateHouseholdWithUser` exists and is used in at least one test.

## Test steps

```
make db-reset && make sqlc && make test-api
```

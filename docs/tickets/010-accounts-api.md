# 010: Accounts API (labels only)

**Depends on:** 007
**Phase:** Core

## Goal

Simple CRUD for accounts: Chase Checking, Amex, Cash. In iteration 1 an account is only a label that every expense points at. No balances. Lives in `core` because later modules (investments) will reuse accounts.

## Context

Read `docs/DESIGN.md` section "Accounts: labels only, on purpose". ARCHITECTURE.md "Data rules" (tenancy, archiving). Named `financial_accounts` in the DB to avoid confusion with user accounts.

## Data model

Migration `00003_core_financial_accounts.sql`:

```sql
-- +goose Up
CREATE TYPE financial_account_type AS ENUM ('checking', 'savings', 'credit_card', 'cash', 'other');

CREATE TABLE financial_accounts (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id UUID NOT NULL REFERENCES households(id),
  name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
  type         financial_account_type NOT NULL,
  last4        TEXT CHECK (last4 ~ '^[0-9]{4}$'),
  currency     CHAR(3) NOT NULL DEFAULT 'USD',  -- ARCHITECTURE.md "Currency"; not in the API yet
  sort_order   INT NOT NULL DEFAULT 0,
  archived_at  TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX financial_accounts_household_idx ON financial_accounts(household_id);
CREATE UNIQUE INDEX financial_accounts_name_uniq
  ON financial_accounts(household_id, lower(name)) WHERE archived_at IS NULL;

-- +goose Down
DROP TABLE financial_accounts;
DROP TYPE financial_account_type;
```

No balance columns on purpose. Iteration 2 adds `opening_balance_cents` and transfers in a new migration. Never store full account numbers; `last4` only, to tell two cards apart.

## Endpoints (`/api/v1/accounts`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/` | any | `?include_archived=true` optional. Sorted by `sort_order`, then name. |
| POST | `/` | owner, editor | `name`, `type`, `last4?` |
| GET | `/{id}` | any | 404 if not in household |
| PATCH | `/{id}` | owner, editor | any of `name`, `type`, `last4`, `sort_order` |
| POST | `/{id}/archive` | owner, editor | |
| POST | `/{id}/unarchive` | owner, editor | |

Response: `{"id","name","type","last4","sort_order","archived"}`.

## Code layout

`internal/core/accounts/`: `service.go`, `handlers.go`, `routes.go`, tests. Queries in `db/queries/financial_accounts.sql`, every one filtered by `household_id`. For PATCH use the `sqlc.narg()` + `COALESCE` pattern.

`lmctl create-user` seeds one account named "Cash" (type cash) for a new household so quick add works on day one.

## Validation

Name 1 to 60 chars trimmed, unique among active accounts (409 `conflict`), type in enum, last4 four digits if present.

## Notes from earlier tickets

- **From 007, testing endpoints:** `testutil.NewTestServer(t)` starts the full router (every middleware, real auth) on a fresh schema; `srv.Pool` is its database. `testutil.LoginAs(t, srv, role)` creates a new household with one user of that role, logs in through the API and returns the `lm_session` cookie. Call it twice for the cross household test (A and B). Non GET requests must send `Origin: testutil.AppOrigin`. To get the household id, call `GET /api/v1/auth/me` with the cookie. See `internal/core/auth/api_test.go` for a `send` helper.
- **From 007 review, do this first:** change `testutil.LoginAs` to insert the session row directly (`auth.NewSessionToken`, then `CreateSession`) instead of logging in through the API. Every real login runs argon2id (64 MB, about 50 ms), and since 007 only two hashes run at once across the process, so endpoint tests that log in a lot will crawl. Keep a real login only in the auth tests.
- **From 007, handlers:** `auth.LoadSession` already runs on all of `/api/v1`. Wrap reads with `auth.RequireAuth` and writes with `auth.CanWrite`, then read the household with `auth.MustPrincipal(r.Context()).HouseholdID`. `httpx.WithMessage(httpx.ErrNotFound, "...")` sets a custom message while keeping the code.
- **From 008, seeding on create-user:** the new household is created inside the transaction in `household.Service.CreateUser` (`internal/core/household/service.go`), only when `HouseholdName` is set (`CreatedHousehold` is true). Seed the "Cash" account inside that same transaction, so a failed seed also rolls back the user and household. That means the seed function should take a `*store.Queries` built on the transaction rather than open its own. `household` importing another `core` package is allowed. The existing `TestCreateUserThenLogIn` and `TestCreateUserInExistingHousehold` in `household/service_test.go` are the place to assert the seed happens for a new household and not when joining an existing one.

## Out of scope

Balances, transfers, reconciliation (iteration 2).

## Tests (required)

- CRUD and archive/unarchive happy paths; validation 400s with `fields`; duplicate name 409; same name allowed after archive.
- **Cross household:** 404 on get/patch/archive of another household's account; never in its list.
- **Viewer:** reads ok, writes 403.

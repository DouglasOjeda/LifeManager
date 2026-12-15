# 010: Financial accounts API

**Depends on:** 007
**Phase:** Core

## Goal

CRUD for financial accounts (checking, savings, credit cards, cash). These live in `core`, not `budget`, because the Investments module will reuse them later.

## Context

ARCHITECTURE.md: "Core vs modules", "Data rules" (money, sign convention, tenancy, archiving). Named `financial_accounts` to avoid confusion with user accounts.

## Data model

Migration `00003_core_financial_accounts.sql`:

```sql
-- +goose Up
CREATE TYPE financial_account_type AS ENUM
  ('checking', 'savings', 'credit_card', 'cash', 'loan', 'investment', 'other');

CREATE TABLE financial_accounts (
  id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id          UUID NOT NULL REFERENCES households(id),
  name                  TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  type                  financial_account_type NOT NULL,
  institution           TEXT,
  last4                 TEXT CHECK (last4 ~ '^[0-9]{4}$'),
  currency              CHAR(3) NOT NULL DEFAULT 'USD',
  opening_balance_cents BIGINT NOT NULL DEFAULT 0,
  opening_balance_date  DATE NOT NULL DEFAULT CURRENT_DATE,
  sort_order            INT NOT NULL DEFAULT 0,
  archived_at           TIMESTAMPTZ,
  created_by            UUID REFERENCES users(id),
  created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX financial_accounts_household_idx ON financial_accounts(household_id);
CREATE UNIQUE INDEX financial_accounts_name_uniq
  ON financial_accounts(household_id, lower(name)) WHERE archived_at IS NULL;

-- +goose Down
DROP TABLE financial_accounts;
DROP TYPE financial_account_type;
```

Never store full account numbers. `last4` only, to tell cards apart.

**Balance.** `current_balance_cents = opening_balance_cents + SUM(transactions.amount_cents WHERE posted_on >= opening_balance_date)`. Transactions do not exist yet (ticket 020), so in this ticket `current_balance_cents` equals `opening_balance_cents`. Write the list query so that ticket 020 only has to add a LEFT JOIN. For a credit card, a negative balance means you owe money; the UI will present it as "owed".

## Endpoints (`/api/v1/accounts`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/` | any | `?include_archived=true` optional. Sorted by `sort_order`, then name. |
| POST | `/` | owner, editor | Body: `name`, `type`, `institution?`, `last4?`, `opening_balance_cents`, `opening_balance_date` (YYYY-MM-DD). |
| GET | `/{id}` | any | 404 if not in household. |
| PATCH | `/{id}` | owner, editor | Any of the create fields plus `sort_order`. Partial update. |
| POST | `/{id}/archive` | owner, editor | Sets `archived_at`. |
| POST | `/{id}/unarchive` | owner, editor | |

Response shape:
```json
{"id":"...","name":"Chase Checking","type":"checking","institution":"Chase","last4":"1234",
 "currency":"USD","opening_balance_cents":150000,"opening_balance_date":"2026-12-01",
 "current_balance_cents":150000,"sort_order":0,"archived":false}
```

## Code layout

`internal/core/accounts/`: `service.go` (validation + store calls), `handlers.go`, `routes.go` (`func Routes(svc *Service) chi.Router`), `service_test.go`, `handlers_test.go`. Queries in `db/queries/financial_accounts.sql`. Every query takes `household_id` as a parameter and has it in the WHERE clause.

For PATCH with sqlc, use the `sqlc.narg()` + `COALESCE` pattern:
```sql
-- name: UpdateFinancialAccount :one
UPDATE financial_accounts SET
  name = COALESCE(sqlc.narg('name'), name),
  ...
  updated_at = now()
WHERE id = @id AND household_id = @household_id
RETURNING *;
```

## Validation

Name 1 to 100 chars trimmed, unique among active accounts in the household (409 `conflict` on duplicate), type in the enum, last4 exactly 4 digits if present, opening date not in the future.

## Out of scope

Transactions, balances over time, reconciliation, account groups.

## Tests (required)

- Create, list, get, patch, archive, unarchive happy paths.
- Validation errors return 400 with `fields`.
- Duplicate name → 409; same name allowed after the first is archived.
- **Cross household:** user in household B gets 404 on GET/PATCH/archive of household A's account, and A's accounts never appear in B's list.
- **Viewer:** GET works, POST/PATCH/archive → 403.

## Acceptance criteria

- [ ] All tests pass. `sqlc diff` clean.
- [ ] Every query in `financial_accounts.sql` filters by `household_id`.

## Test steps

```
make db-reset && make sqlc && make test-api
```

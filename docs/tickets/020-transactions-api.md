# 020: Transactions API

**Depends on:** 010, 011
**Phase:** Budget

## Goal

Store, list, edit and delete transactions. This is the heart of the budget module. It lives in `internal/modules/budget/transactions` and is the first code inside a module, so it also sets up the module's `Routes` mounting.

## Context

ARCHITECTURE.md: "Data rules" (cents, sign convention, tenancy), "API conventions" (keyset pagination), "Core vs modules". Categories rules from 011 (leaf only, transfer kind excluded from totals).

## Data model

Migration `00005_budget_transactions.sql`:

```sql
-- +goose Up
CREATE TABLE transactions (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id    UUID NOT NULL REFERENCES households(id),
  account_id      UUID NOT NULL REFERENCES financial_accounts(id),
  posted_on       DATE NOT NULL,
  amount_cents    BIGINT NOT NULL CHECK (amount_cents <> 0),
  payee           TEXT NOT NULL DEFAULT '' CHECK (length(payee) <= 200),
  memo            TEXT NOT NULL DEFAULT '' CHECK (length(memo) <= 500),
  category_id     UUID REFERENCES categories(id),
  cleared         BOOLEAN NOT NULL DEFAULT false,
  import_batch_id UUID,            -- FK added in 023
  import_hash     TEXT,            -- set by CSV import (023)
  created_by      UUID REFERENCES users(id),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX transactions_household_date_idx ON transactions(household_id, posted_on DESC, id DESC);
CREATE INDEX transactions_account_date_idx  ON transactions(account_id, posted_on DESC, id DESC);
CREATE INDEX transactions_category_idx      ON transactions(household_id, category_id, posted_on);

-- +goose Down
DROP TABLE transactions;
```

`category_id` NULL means uncategorized. That is a normal state (imports arrive uncategorized).

## Module wiring

- `internal/modules/budget/routes.go`: `func Routes(d Deps) chi.Router` mounting `/transactions`. `Deps` is a small struct the server builds (pool, queries, logger). Mount at `/api/v1/budget` in `platform/server`.
- Apply `RequireAuth` to the whole module and `CanWrite` to write routes.

## Endpoints (`/api/v1/budget/transactions`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/` | any | Filters below. Returns `{"items": [...], "next_cursor": "..."}` |
| POST | `/` | write | Create one |
| GET | `/{id}` | any | |
| PATCH | `/{id}` | write | Partial update |
| DELETE | `/{id}` | write | 204 |
| POST | `/bulk-categorize` | write | `{"ids": [...], "category_id": "..." or null}`, max 500 ids, all must belong to the household or the whole request fails with 404 |

**List filters (query params):** `account_id`, `category_id` (or `uncategorized=true`), `from`, `to` (inclusive dates), `q` (case insensitive substring on payee and memo, use `ILIKE` with escaped `%`/`_`), `min_cents`, `max_cents` (on absolute amount), `limit` (default 50, max 200), `cursor`.

**Ordering and cursor:** `ORDER BY posted_on DESC, id DESC`. Cursor = base64url of JSON `{"d":"2026-12-01","id":"<uuid>"}`. Next page: `WHERE (posted_on, id) < (@d, @id)`. Fetch `limit + 1` rows to know if there is a next page. Optional filters in sqlc use the `sqlc.narg('x')::type IS NULL OR column = sqlc.narg('x')` pattern.

**Transaction JSON:**
```json
{"id":"...","account_id":"...","posted_on":"2026-12-03","amount_cents":-4512,
 "payee":"H-E-B","memo":"","category_id":"...","cleared":false,
 "import_batch_id":null,"created_at":"..."}
```

**Create/patch validation:**
- `account_id` belongs to the household and is not archived (404 if not in household, 400 if archived).
- `category_id`, if set, belongs to the household, is not archived, and is a leaf (has no children). 400 otherwise.
- `amount_cents` is a non zero integer within ±1,000,000,000 (ten million dollars, sanity bound).
- `posted_on` valid date, not more than 1 year in the future.
- Trim payee and memo.

### Account balances

Update the account list query from 010 so `current_balance_cents` = opening balance + sum of transactions on or after the opening balance date. Add a test.

### Category kind check

Implement the check deferred in 011: PATCH on a category's `kind` returns 409 if any transaction uses it.

## Out of scope

CSV import (022, 023), splits, transfers linking two accounts (a transfer is two transactions with a transfer category, entered separately), attachments, recurring.

## Tests (required)

- CRUD happy paths.
- Every validation rule above.
- Pagination: insert 120 transactions across dates with ties on the same date; walk pages of 50 and confirm all 120 appear exactly once in the right order.
- Each filter on its own and combined.
- `q` with `%` in the search text does not act as a wildcard.
- Bulk categorize: works; one foreign id fails the whole request and changes nothing.
- Account balance includes transactions; ignores ones before the opening balance date.
- **Cross household** on every endpoint, including using another household's `account_id` or `category_id` in a create.
- **Viewer** 403 on all writes.

## Acceptance criteria

- [ ] All tests pass, `sqlc diff` clean.
- [ ] Listing 10,000 transactions (seed in a test or script) with a filter returns the first page in under 50ms locally; check `EXPLAIN` uses the indexes.

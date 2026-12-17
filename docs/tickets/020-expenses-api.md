# 020: Expenses and income API

**Depends on:** 010, 011
**Phase:** Budget

## Goal

Store, list, view, edit and delete expenses and income entries. This is the first code in the budget module, so it also sets up the module's route mounting.

## Context

`docs/DESIGN.md` sections "Concepts" and "Quick add". ARCHITECTURE.md "Data rules" (cents, sign convention, tenancy). Every entry has a subcategory and an account. There is no "uncategorized".

## Data model

Migration `00005_budget_transactions.sql`:

```sql
-- +goose Up
CREATE TABLE transactions (
  id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id            UUID NOT NULL REFERENCES households(id),
  occurred_on             DATE NOT NULL,
  amount_cents            BIGINT NOT NULL CHECK (amount_cents <> 0),
  category_id             UUID NOT NULL REFERENCES categories(id),
  account_id              UUID NOT NULL REFERENCES financial_accounts(id),
  description             TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 120),
  notes                   TEXT NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
  original_cents          BIGINT CHECK (original_cents > 0),   -- optional price before discount, positive
  recurring_occurrence_id UUID,      -- FK added in 026
  created_by              UUID REFERENCES users(id),
  created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX transactions_household_date_idx ON transactions(household_id, occurred_on DESC, id DESC);
CREATE INDEX transactions_category_date_idx  ON transactions(household_id, category_id, occurred_on);

-- +goose Down
DROP TABLE transactions;
```

**Sign.** Stored per the ARCHITECTURE.md convention: expenses negative, income positive. The API hides this: clients send a positive `amount_cents` and the server sets the sign from the category's kind. An optional `is_refund: true` on an expense category stores it positive, which reduces that category's spending (returned item). Responses include both `amount_cents` (signed, as stored) and `display_cents` (always positive) plus `is_refund`.

**Discount.** `original_cents` is optional and only allowed on expenses that are not refunds. It must be greater than the amount paid (`display_cents`). `discount_cents = original_cents - display_cents`, computed, never stored. Spending, plans and results always use the amount paid; the discount is only reported.

## Config

Add `APP_TIMEZONE` (default `America/Chicago`) to config and `.env.example`. "Today" anywhere in the API means today in this timezone. Add a small `platform/clock` package with an injectable `Clock` interface so tests can fix the date.

## Module wiring

`internal/modules/budget/routes.go`: `func Routes(d Deps) chi.Router`, mounted at `/api/v1/budget`. `RequireAuth` on the whole module, `CanWrite` on writes.

## Endpoints (`/api/v1/budget/transactions`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/` | any | Filters below. `{"items": [...], "next_cursor": "..."}` |
| POST | `/` | write | `occurred_on`, `amount_cents` (positive), `category_id`, `account_id`, `description?`, `notes?`, `is_refund?`, `original_cents?` |
| GET | `/{id}` | any | Detail shape (below) |
| PATCH | `/{id}` | write | Any create field. Changing category to the other kind re-signs the amount. |
| DELETE | `/{id}` | write | 204 |
| GET | `/entry-hints` | any | Data for quick add, see below |

**List filters:** `month` (`2026-12`) or `from`/`to`, `category_id` (a subcategory), `parent_id` (all subcategories of a parent), `account_id`, `kind` (`expense`/`income`), `discounted=true` (only entries with an original price), `limit` (default 50, max 200), `cursor`. Order `occurred_on DESC, created_at DESC, id DESC`. Keyset cursor = base64url JSON of the last row's sort values; fetch `limit + 1` to know if there is more. Optional filters via `sqlc.narg('x') IS NULL OR ...`. Also return `total_display_cents` for the filter (sum, computed in a second query) so list screens can show a total, plus `total_discount_cents`.

**Item / detail shape:**
```json
{"id":"...","occurred_on":"2026-12-03","amount_cents":-4512,"display_cents":4512,"is_refund":false,
 "kind":"expense","description":"HEB weekly shop","notes":"",
 "original_cents":5200,"discount_cents":688,
 "category":{"id":"...","name":"Groceries","parent_id":"...","parent_name":"Food"},
 "account":{"id":"...","name":"Amex","type":"credit_card"},
 "recurring":null,
 "created_at":"..."}
```
`recurring` stays `null` until 026, which fills it with `{"rule_id","name"}`. Join category, parent and account names in the query (one query, no N+1).

**Entry hints** `GET /entry-hints?kind=expense`:
```json
{"top_categories": ["<id>", ...],          // up to 6 most used subcategories in the last 60 days, active only
 "last_account_by_category": {"<cat id>": "<account id>"},
 "last_account_id": "<id or null>"}
```
If there is not enough history (new user), fill `top_categories` with the first subcategories of Food, Transportation and Personal so chips are never empty.

## Validation

- `category_id`: belongs to household, is a subcategory (not a parent), not archived on create. Editing an existing expense whose subcategory was later archived is allowed as long as the category is not changed.
- `account_id`: belongs to household, not archived on create (same rule on edit).
- `amount_cents`: positive integer, at most 100,000,000 ($1M sanity bound).
- `occurred_on`: valid date, not more than 1 year in the future or 10 years in the past.
- `is_refund` only allowed for expense categories.
- `original_cents`: only on non refund expenses, must be greater than `amount_cents`, same $1M bound. Send `null` in PATCH to clear it. Changing to an income category or a refund clears it or returns 400 (pick 400, explicit is better).
- Trim text fields.

## Notes from earlier tickets

- **From 010, account checks:** `GetFinancialAccount` filters by household and returns archived accounts too (`ArchivedAt` set), which is what you want for showing an old expense. For the "not archived on create" rule, check `ArchivedAt == nil` after the lookup, or add a query that filters both. A missing row (another household's id) should be a 400 on `account_id`, not a 404.
- **From 010, tests:** `testutil.LoginAs` inserts the session directly, so endpoint tests can log in as often as needed. `accounts.SeedDefaults(ctx, q, householdID)` gives a test household its Cash account in one call.

- **From 011, category checks:** `GetCategory(id, household)` returns parents and archived subcategories too. A subcategory is a row with `ParentID.Valid`; reject parents and, on create, rows with `ArchivedAt != nil`. A missing row (another household's id) is a 400 on `category_id`, like accounts. The subcategory row carries its own `kind` (copied from the parent, and a move can only go to a parent of the same kind), so the sign can come from it without joining the parent.
- **From 011, tests:** `categories.SeedDefaults(ctx, q, householdID)` gives a test household the 11 parents and 30 starter subcategories. Run it inside a transaction (`pgx.BeginFunc`); `internal/core/categories/seed_test.go` has a `seed` helper that does. Starter names can be renamed, so look parents up by `slug`.
- **From 011 review, composite foreign keys:** a plain `REFERENCES categories(id)` lets a row point at another household's category; only the service would stop it. `categories` has `UNIQUE (household_id, id)` for this, and its own `parent_id` uses `FOREIGN KEY (household_id, parent_id) REFERENCES categories(household_id, id)`. Do the same in `transactions`: `FOREIGN KEY (household_id, category_id) REFERENCES categories(household_id, id)` and the same for `account_id`. `financial_accounts` (00003, merged) has no `UNIQUE (household_id, id)` yet, so this ticket's migration adds it first. Plans (022) and recurring (026) follow the same rule; worth one line in ARCHITECTURE.md "Data rules" next to the cascade rule.
- **From 011 review, UUIDs in request bodies:** a malformed UUID in a `uuid.UUID` body field fails the decode with uuid's own error, which has no field name, so the 400 says "request body is not valid JSON". Read `category_id` and `account_id` as strings and parse them in the handler, like `parseID` in `internal/core/categories/handlers.go`, so the 400 has `fields`.
- **From 011, entry hints fallback:** find "the first subcategories of Food, Transportation and Personal" by parent slug (`food`, `transportation`, `personal`) and lowest `sort_order`, active only, not by parent name, since parents can be renamed.

- **From 010 review, foreign keys to households:** `financial_accounts.household_id` has no `ON DELETE CASCADE`, while `household_members` and `sessions` do. The rule from here on: tables that only control access (members, sessions) cascade, and tables holding user data (accounts, categories, transactions, plans, recurring) do not, so deleting a household fails instead of silently wiping financial history. No code path deletes a household today. Follow this for `transactions` and every budget table, and write the rule into ARCHITECTURE.md "Data rules" in that PR.

## Out of scope

Recurring (026), splits, attachments, search by text (iteration 2), balances.

## Tests (required)

- Create expense → stored negative; income → positive; refund → positive on an expense category.
- PATCH category from expense to income flips sign.
- Every validation rule, including parent category rejected and archived category rejected on create.
- Pagination over 120 rows with ties on the same date: every row exactly once, right order.
- Filters: month boundaries (first and last day in, next month's first day out), `parent_id`, `account_id`, `kind`; `total_display_cents` correct with a refund in the set.
- Discount: stored and returned with computed `discount_cents`; rejected on income, on refunds, and when not greater than the amount; `discounted=true` filter and `total_discount_cents` correct.
- Entry hints: ranking by count in last 60 days, archived excluded, fallback for a new household, last account per category.
- **Cross household** on every endpoint, including another household's `category_id` or `account_id` in a create.
- **Viewer** 403 on writes.

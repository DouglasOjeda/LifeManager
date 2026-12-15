# 011: Categories API with defaults

**Depends on:** 007
**Phase:** Core

## Goal

A two level category tree (group → category, for example "Housing" → "Rent") per household, with a sensible default set, so transactions and budgets have something to point at. Lives in `core` because asset maintenance costs (car repair) will reuse categories later.

## Data model

Migration `00004_core_categories.sql`:

```sql
-- +goose Up
CREATE TYPE category_kind AS ENUM ('expense', 'income', 'transfer');

CREATE TABLE categories (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id UUID NOT NULL REFERENCES households(id),
  parent_id    UUID REFERENCES categories(id),
  name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
  kind         category_kind NOT NULL,
  sort_order   INT NOT NULL DEFAULT 0,
  archived_at  TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX categories_household_idx ON categories(household_id);
CREATE UNIQUE INDEX categories_name_uniq
  ON categories(household_id, COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name))
  WHERE archived_at IS NULL;

-- +goose Down
DROP TABLE categories;
DROP TYPE category_kind;
```

Rules enforced in the service (not the DB):
- Max depth 2. A category whose parent has a parent is rejected.
- A child's `kind` must equal its parent's `kind`.
- Transactions and budgets point at child categories only (leaf). Groups are for display and roll ups. Enforce this in ticket 020 and 025; document it here.
- `transfer` kind is for moving money between your own accounts (paying the credit card from checking). Transfer categories are excluded from spending and income totals everywhere.

## Defaults

`internal/core/categories/defaults.go` holds a Go slice of groups and children. `SeedDefaults(ctx, householdID)` inserts them in one transaction and is idempotent (does nothing if the household already has any categories). Call it from `lmctl create-user` when it creates a new household (update ticket 008's code).

Suggested defaults:

- **Income** (income): Paycheck, Interest, Refunds, Other Income
- **Housing** (expense): Mortgage/Rent, Utilities, Internet, Home Maintenance, Home Insurance
- **Transportation** (expense): Fuel, Car Insurance, Car Maintenance, Parking/Tolls
- **Food** (expense): Groceries, Restaurants, Coffee
- **Personal** (expense): Clothing, Health, Haircut, Subscriptions
- **Pets** (expense): Pet Food, Vet
- **Fun** (expense): Entertainment, Hobbies, Travel, Gifts
- **Financial** (expense): Fees, Taxes
- **Other** (expense): Uncategorized Expense
- **Transfers** (transfer): Credit Card Payment, Transfer Between Accounts, Savings Contribution

## Endpoints (`/api/v1/categories`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/` | any | Returns a tree: `{"items":[{"id","name","kind","sort_order","archived","children":[...]}]}`. `?include_archived=true` optional. |
| POST | `/` | owner, editor | `name`, `kind`, `parent_id?`. |
| PATCH | `/{id}` | owner, editor | `name`, `sort_order`, `parent_id` (move). Kind cannot change if the category has transactions (check added in 020; for now allow). |
| POST | `/{id}/archive` | owner, editor | Archiving a group archives its children. |
| POST | `/{id}/unarchive` | owner, editor | |
| POST | `/reorder` | owner, editor | `{"ids": [...]}` sets `sort_order` by array position for siblings. |

## Code layout

`internal/core/categories/` same shape as accounts: service, handlers, routes, defaults, tests. Queries in `db/queries/categories.sql`. Build the tree in Go from a flat list (one query).

## Out of scope

Category rules / auto categorization, icons and colors (maybe later), deleting categories.

## Tests (required)

- Seed creates the full tree once; calling twice does not duplicate.
- Depth 3 rejected; mismatched kind rejected; duplicate sibling name → 409.
- Tree endpoint returns groups with sorted children.
- Cross household 404s and list isolation; viewer 403 on writes.

## Acceptance criteria

- [ ] All tests pass.
- [ ] A household created by `lmctl` has the default categories.

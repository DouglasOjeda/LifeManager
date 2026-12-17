# 011: Categories API: fixed parents, user subcategories

**Depends on:** 007
**Phase:** Core

## Goal

Two level categories. The app seeds fixed parent categories that can be renamed but never added to or deleted. Douglas creates subcategories under them. Every expense and every plan amount uses a subcategory. Fixed parents keep months comparable even when subcategories change.

## Context

Read `docs/DESIGN.md` sections "Concepts", "Parent categories" and "Archiving". Lives in `core` so later modules can reuse categories.

## Data model

Migration `00004_core_categories.sql`:

```sql
-- +goose Up
CREATE TYPE category_kind AS ENUM ('expense', 'income');
CREATE TYPE plan_period AS ENUM ('monthly', 'yearly');

CREATE TABLE categories (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id UUID NOT NULL REFERENCES households(id),
  parent_id    UUID,
  slug         TEXT,                 -- stable key for fixed parents: 'food', 'housing', ... NULL for subcategories
  name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 40),
  kind         category_kind NOT NULL,
  plan_period  plan_period NOT NULL DEFAULT 'monthly',  -- only meaningful on subcategories
  sort_order   INT NOT NULL DEFAULT 0,
  archived_at  TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK ((parent_id IS NULL) = (slug IS NOT NULL)),    -- parents have a slug, subcategories do not
  UNIQUE (household_id, id),                           -- also serves lookups by household
  FOREIGN KEY (household_id, parent_id) REFERENCES categories(household_id, id)  -- parent in the same household
);
CREATE UNIQUE INDEX categories_parent_slug_uniq ON categories(household_id, slug) WHERE slug IS NOT NULL;
CREATE UNIQUE INDEX categories_parent_name_uniq
  ON categories(household_id, lower(name)) WHERE parent_id IS NULL;
CREATE UNIQUE INDEX categories_sub_name_uniq
  ON categories(household_id, parent_id, lower(name)) WHERE parent_id IS NOT NULL AND archived_at IS NULL;

-- +goose Down
DROP TABLE categories;
DROP TYPE plan_period;
DROP TYPE category_kind;
```

## Rules (enforced in the service)

- Parents are only created by `SeedDefaults`. The API can rename a parent and reorder parents, nothing else. Archiving a parent → 400.
- A subcategory must have a parent. Its `kind` is copied from the parent (clients do not send kind). Depth is exactly 2.
- A subcategory can move to a different parent of the same kind. Its past expenses move with it (they point at the subcategory). That is fine and expected.
- `plan_period` can be changed on a subcategory. Changing it does not delete plan rows; the plan ticket (022) defines how each period is read.
- Archived subcategories are excluded from pickers but still returned when `include_archived=true`. The month view (024) includes them when they have activity or plan in that month.

## Defaults

`internal/core/categories/defaults.go`, seeded by `SeedDefaults(ctx, householdID)` in one transaction, idempotent (does nothing if parents exist). Call it from `lmctl create-user` for a new household (small update to ticket 008's code).

| Parent (slug) | Kind | Starter subcategories |
| --- | --- | --- |
| Housing (`housing`) | expense | Rent/Mortgage, Home Maintenance, Home Insurance |
| Food (`food`) | expense | Groceries, Restaurants, Coffee |
| Transportation (`transportation`) | expense | Gas, Car Maintenance, Car Insurance (yearly), Parking/Tolls |
| Utilities (`utilities`) | expense | Electric, Water, Internet, Phone |
| Health (`health`) | expense | Medical, Pharmacy, Fitness |
| Personal (`personal`) | expense | Clothing, Haircut, Subscriptions |
| Entertainment (`entertainment`) | expense | Going Out, Hobbies, Travel |
| Giving (`giving`) | expense | Gifts, Charity |
| Savings (`savings`) | expense | Emergency Fund, General Savings |
| Other (`other`) | expense | Miscellaneous |
| Income (`income`) | income | Paycheck, Other Income |

Order in the table is the default `sort_order`. "Car Insurance" starts with `plan_period = yearly` as an example.

## Endpoints (`/api/v1/categories`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/` | any | Tree: `{"items":[{"id","slug","name","kind","sort_order","children":[{"id","name","kind","plan_period","sort_order","archived"}]}]}`. `?include_archived=true`. |
| POST | `/` | write | Create subcategory: `name`, `parent_id`, `plan_period?` |
| PATCH | `/{id}` | write | Parent: `name`, `sort_order` only. Subcategory: `name`, `parent_id`, `plan_period`, `sort_order`. |
| POST | `/{id}/archive` | write | Subcategories only |
| POST | `/{id}/unarchive` | write | |

Build the tree in Go from one flat query.

## Notes from earlier tickets

- **From 007, testing endpoints:** `testutil.NewTestServer(t)` starts the full router (every middleware, real auth) on a fresh schema; `srv.Pool` is its database. `testutil.LoginAs(t, srv, role)` creates a new household with one user of that role, logs in through the API and returns the `lm_session` cookie. Call it twice for the cross household test (A and B). Non GET requests must send `Origin: testutil.AppOrigin`. To get the household id, call `GET /api/v1/auth/me` with the cookie. See `internal/core/auth/api_test.go` for a `send` helper.
- **From 007, handlers:** `auth.LoadSession` already runs on all of `/api/v1`. Wrap reads with `auth.RequireAuth` and writes with `auth.CanWrite`, then read the household with `auth.MustPrincipal(r.Context()).HouseholdID`. `httpx.WithMessage(httpx.ErrNotFound, "...")` sets a custom message while keeping the code.
- **From 008, seeding on create-user:** the new household is created inside the transaction in `household.Service.CreateUser` (`internal/core/household/service.go`), only when `HouseholdName` is set (`CreatedHousehold` is true). Seed the default categories with `SeedDefaults` inside that same transaction, so a failed seed also rolls back the user and household. That means the seed function should take a `*store.Queries` built on the transaction rather than open its own. `household` importing another `core` package is allowed. The existing `TestCreateUserThenLogIn` and `TestCreateUserInExistingHousehold` in `household/service_test.go` are the place to assert the seed happens for a new household and not when joining an existing one.

- **From 010, LoginAs is fast now:** `testutil.LoginAs` inserts the session row directly instead of logging in through the API (the 007 note above about it logging in is out of date). Call it as often as you like.
- **From 010, a pattern to copy:** `internal/core/accounts` is the first CRUD package: `service.go` (validation into `httpx.ValidationError` with `fields`, a `result()` helper that maps no rows to 404 and a unique violation to 409), thin `handlers.go`, `routes.go`, and `api_test.go` with `send`/`wantError` helpers. The router gets its service through `server.Deps`, set in `cmd/server/main.go` and `testutil.NewTestServer`.
- **From 010, PATCH bodies:** use `httpx.Optional[T]` for each field so a missing field (keep), `null` and a value are told apart. The accounts handler shows how to turn `null` into a 400 for fields that cannot be cleared.
- **From 010, seeding:** `household.Service.CreateUser` already calls `accounts.SeedDefaults(ctx, q, household.ID)` in the transaction. Add the categories seed next to it, and add its assertions next to the Cash account ones in `TestCreateUserThenLogIn` and `TestCreateUserInExistingHousehold`.

- **From 010 review, fix `httpx.Optional` first:** a wrong type inside an `Optional` field loses the field name. `{"sort_order":3000000000}` gives "request body has the wrong type" where a plain field gives "sort_order has the wrong type". The inner `json.Unmarshal` in `Optional.UnmarshalJSON` returns its own `*json.UnmarshalTypeError` with no field, and `decodeMessage` falls back to the generic message. Fix it in `httpx` (the accounts PATCH gets the fix too) and add the case to `optional_test.go` or `json_test.go`, so a 400 names the field.
- **From 010 review, foreign keys to households:** user data tables do not get `ON DELETE CASCADE` on `household_id` (only access tables like `household_members` and `sessions` do), so `categories` follows `financial_accounts` here. See the same note in 020, which writes the rule into ARCHITECTURE.md.

## Out of scope

Icons and colors, deleting, more than two levels, user created parents.

## Tests (required)

- Seed creates 11 parents with starters; calling twice creates nothing.
- Creating a parent (no `parent_id`) → 400; subcategory under a subcategory → 400; kind copied from parent.
- Renaming a parent works; archiving a parent → 400.
- Duplicate active subcategory name under the same parent → 409; allowed after archive; allowed under a different parent.
- Moving a subcategory to a parent of the other kind → 400.
- Cross household 404s and list isolation; viewer 403 on writes.

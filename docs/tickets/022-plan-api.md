# 022: Yearly plan API

**Depends on:** 020
**Phase:** Budget

## Goal

Store the plan: for a given year, a planned amount per subcategory per month (or one yearly amount for yearly items), and copy a whole plan to the next year.

## Context

`docs/DESIGN.md` sections "Concepts" (Plan, Yearly item) and screen "6. Plan". Parents are never planned directly; they add up their subcategories.

## Data model

Migration `00006_budget_plan.sql`:

```sql
-- +goose Up
CREATE TABLE plan_amounts (
  household_id  UUID NOT NULL REFERENCES households(id),
  year          SMALLINT NOT NULL CHECK (year BETWEEN 2000 AND 2100),
  category_id   UUID NOT NULL REFERENCES categories(id),
  month         SMALLINT CHECK (month BETWEEN 1 AND 12),   -- NULL = yearly amount
  planned_cents BIGINT NOT NULL CHECK (planned_cents >= 0),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX plan_amounts_uniq
  ON plan_amounts(household_id, year, category_id, COALESCE(month, 0));

-- +goose Down
DROP TABLE plan_amounts;
```

**How rows are read**, based on the subcategory's current `plan_period`:
- `monthly`: rows with `month` 1 to 12. Missing month = 0.
- `yearly`: the one row with `month IS NULL`. Missing = 0.
- Rows of the other shape are ignored (they stay in the table harmlessly if the period was switched; PUT cleans them up).

Amounts are always positive. For income subcategories it means expected income.

## Endpoints (`/api/v1/budget/plans`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/{year}` | any | Full plan, shape below |
| PUT | `/{year}/categories/{category_id}` | write | Body is exactly one of: `{"every_month": 35000}`, `{"months": [12 ints]}`, `{"yearly": 120000}`. Must match the subcategory's `plan_period` (`yearly` body only for yearly subcategories) else 400. Replaces all of that subcategory's rows for the year in one transaction. All zeros deletes the rows. |
| POST | `/{year}/copy-from/{from_year}` | write | Copies every row from `from_year`. 409 if `year` already has any rows, unless `?overwrite=true`. Returns `{"copied": N}`. Skips archived subcategories. |
| GET | `/years` | any | Years that have a plan, for the year picker |

GET response:
```json
{
  "year": 2027,
  "totals": {
    "expense_monthly_cents": [300000, ...12],
    "income_monthly_cents":  [420000, ...12],
    "yearly_items_cents": 120000
  },
  "parents": [
    {"id":"...","slug":"food","name":"Food","kind":"expense",
     "monthly_cents":[50000, ...12],
     "categories":[
       {"id":"...","name":"Groceries","plan_period":"monthly","archived":false,
        "months":[35000, ...12], "same_every_month": true, "yearly_cents": null}
     ]}
  ]
}
```
- Include every non archived subcategory, plus archived ones that have rows this year.
- `same_every_month` is true when all 12 values are equal (UI uses it to show one field).
- Parent `monthly_cents` sums only monthly subcategories. Yearly items are reported in `yearly_cents` and `totals.yearly_items_cents`, never spread into months (see DESIGN.md: yearly items are tracked separately).

## Code

`internal/modules/budget/plan/`: service, handlers, routes, tests. Build the response in Go from two queries (categories tree + plan rows for the year).

## Notes from earlier tickets

- From 020, composite foreign keys: write `plan_amounts.category_id` as `FOREIGN KEY (household_id, category_id) REFERENCES categories(household_id, id)` instead of the plain `REFERENCES categories(id)` above, and no `ON DELETE CASCADE` on `household_id`. Both rules are now in ARCHITECTURE.md "Data rules".
- From 020, module wiring: `internal/modules/budget/routes.go` mounts each budget package. Add `r.Mount("/plan", plan.Routes(plan.NewService(d.Queries, d.Clock)))` there; `RequireAuth` already covers the module, so routes only add `auth.CanWrite` to writes. "Today" (current year defaults) comes from `clock.Today(d.Clock)` in `platform/clock`; tests pin it with `testutil.NewTestServerWithClock(t, clock.Fixed(...))`.

## Out of scope

Plan history/versions, percent based plans, rollover.

## Tests (required)

- `every_month` writes 12 rows; `months` writes 12; `yearly` writes 1; all zero deletes.
- Wrong body shape for the period → 400. Parent category → 400.
- Switching a subcategory to yearly and back reads the right rows.
- Totals: parents and year totals correct, yearly items excluded from monthly sums.
- Copy: copies all, 409 on non empty target, overwrite replaces, archived skipped.
- Cross household and viewer checks.

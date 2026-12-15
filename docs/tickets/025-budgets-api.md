# 025: Monthly budgets API

**Depends on:** 020
**Phase:** Budget

## Goal

Set a planned amount per category per month, and get a month view comparing planned vs actual from transactions.

## Budget model (keep it simple)

Plain monthly budget: for each category, how much do I plan to spend (or earn) this month, and how much did I actually. No envelope rollover, no "to be budgeted" zero based logic in iteration 1. Those are iteration 2 ideas.

## Data model

Migration `00007_budget_lines.sql`:

```sql
-- +goose Up
CREATE TABLE budget_lines (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id  UUID NOT NULL REFERENCES households(id),
  month         DATE NOT NULL CHECK (EXTRACT(DAY FROM month) = 1),
  category_id   UUID NOT NULL REFERENCES categories(id),
  planned_cents BIGINT NOT NULL CHECK (planned_cents >= 0),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (household_id, month, category_id)
);

-- +goose Down
DROP TABLE budget_lines;
```

`planned_cents` is always positive. For expense categories it means "plan to spend X", for income "expect to earn X". Transfer categories cannot have budget lines (400).

## Actuals

For a month `M` (first day) and a leaf category `c`:
- `activity_cents = SUM(amount_cents)` of transactions with `category_id = c` and `posted_on` in `[M, M + 1 month)`.
- Expense: `actual_cents = -activity_cents` (so spending $50 shows as 50; a refund in that category reduces it, and it can go negative).
- Income: `actual_cents = activity_cents`.
- `remaining_cents = planned_cents - actual_cents` for expense (negative means over budget). For income, `remaining` = planned minus actual (positive means still expecting money).

Do the aggregation in one SQL query grouped by category, joined with budget lines and the category list. Not N queries.

## Endpoints (`/api/v1/budget/months`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/{yyyy-mm}` | any | Month view (below) |
| PUT | `/{yyyy-mm}/lines/{category_id}` | write | `{"planned_cents": 50000}`. Upsert. `0` deletes the line. Category must be a non archived leaf of kind expense or income. |
| POST | `/{yyyy-mm}/copy-previous` | write | Copies lines from the previous month for categories that have no line yet this month. Returns `{"copied": N}`. |

Month view response:
```json
{
  "month": "2026-12",
  "income":  {"planned_cents": 600000, "actual_cents": 300000},
  "expense": {"planned_cents": 450000, "actual_cents": 210000},
  "uncategorized": {"count": 7, "activity_cents": -18000},
  "groups": [
    {"id": "...", "name": "Food", "kind": "expense",
     "planned_cents": 80000, "actual_cents": 61234, "remaining_cents": 18766,
     "categories": [
       {"id": "...", "name": "Groceries", "planned_cents": 60000, "actual_cents": 50000, "remaining_cents": 10000, "transaction_count": 12}
     ]}
  ]
}
```
- Include every non archived leaf expense/income category, plus archived ones that have activity or a line this month.
- Groups sorted by `sort_order`, income groups first.
- Transfers are excluded from all totals.
- Uncategorized is reported separately so the totals are honest about what is missing.

## Out of scope

Rollover, yearly budgets, budget templates, goals.

## Tests (required)

- Upsert, update, delete via 0.
- Copy previous: copies only missing, returns count, second call copies 0.
- Actuals: expense with purchases and a refund, income, transactions on the first and last day of the month included, next month's first day excluded.
- Transfers excluded; uncategorized counted separately.
- Invalid month string → 400; group (non leaf) category → 400; transfer category → 400.
- Cross household and viewer checks.

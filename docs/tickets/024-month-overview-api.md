# 024: Month overview API

**Depends on:** 022
**Phase:** Budget

## Goal

One endpoint that gives the month screen everything it needs: totals, the result line, income, parent rollups with their subcategories, and yearly items.

## Context

`docs/DESIGN.md` screens "1. Month" and "2. Parent category". Plan rows from 022, transactions from 020.

## Endpoint

`GET /api/v1/budget/months/{yyyy-mm}` (any role).

```json
{
  "month": "2026-12",
  "state": "current",                    // past | current | future, relative to today in APP_TIMEZONE
  "spending": {"actual_cents": 214000, "planned_cents": 300000},
  "income":   {"actual_cents": 420000, "planned_cents": 420000},
  "result":   {"direction": "under", "amount_cents": 86000},
  "discounts": {"saved_cents": 4200, "count": 6},   // sum of original - paid this month
  "plan_warning": null,                  // or {"spending_over_income_cents": 20000}
  "pending_recurring_count": 0,          // filled by 026
  "parents": [
    {"id":"...","slug":"food","name":"Food",
     "actual_cents": 30000, "planned_cents": 50000, "over": false,
     "categories": [
       {"id":"...","name":"Groceries","archived":false,
        "actual_cents": 22000, "planned_cents": 35000, "over": false, "count": 9}
     ]}
  ],
  "yearly_items": [
    {"id":"...","name":"Car Insurance","parent_name":"Transportation",
     "actual_this_month_cents": 0, "actual_year_to_date_cents": 60000, "planned_year_cents": 120000, "over": false}
  ]
}
```

### Definitions (put these in code comments too)

- **actual** for an expense subcategory = `-SUM(amount_cents)` of its transactions in the month (refunds reduce it; it can go below zero). For income = `SUM(amount_cents)`.
- **spending** = totals over expense subcategories with `plan_period = monthly` only. Yearly items are excluded from `spending`, from parent totals and from the result, and reported in `yearly_items`.
- **planned** comes from `plan_amounts` for that year and month (monthly subcategories).
- **result** = `spending.planned - spending.actual`. `direction` is `under` when ≥ 0, `over` when < 0; `amount_cents` is the absolute value. Same formula for every state; the UI words it by `state`.
- **discounts** = sum of `original_cents - (-amount_cents)` over this month's non refund expenses with `original_cents` set (yearly items included; it is a stat, not part of the plan). Never affects spending or result.
- **plan_warning** when `spending.planned + sum of yearly items planned / 12 > income.planned`. Use integer math; round the yearly twelfth down.
- **over** = `actual > planned` (a subcategory with no plan and any spending is over).
- **parents**: expense parents in `sort_order`; include a parent if it has any plan or activity this month, and set `"empty": true` on the rest but still return them (the UI hides them behind "Show all"). Subcategories inside a parent follow the same rule, and archived subcategories appear only if they have plan or activity.
- **yearly_items**: every yearly subcategory with a plan this year or activity this year. Year to date = Jan 1 through end of this month.

### Implementation

- `internal/modules/budget/overview/`. Two or three aggregate queries (actuals grouped by category for the month, actuals year to date for yearly items, plan rows for the year), combined with the categories tree in Go. No per category queries.
- Invalid month → 400.

## Notes from earlier tickets

- From 020, sums: `SumTransactions` in `api/db/queries/transactions.sql` already computes spending the way this ticket wants (`-amount_cents` for expenses, refunds reduce it; `amount_cents` for income) and the discount total (`original_cents + amount_cents` where an original is set). Reuse the same expressions so the month screen and the expense list totals always agree. `transactions_category_date_idx (household_id, category_id, occurred_on)` exists for the per subcategory month sums.
- From 020, "today" for current/past/future month comes from `clock.Today(clock)` in `platform/clock` (APP_TIMEZONE). Mount the overview package in `internal/modules/budget/routes.go`.
- From 022, reading plan rows: a `plan_amounts` row only counts when its shape matches the subcategory's **current** `plan_period` (`month` 1 to 12 for monthly, `month IS NULL` for yearly). Rows of the other shape linger after a period switch and must be ignored. Use the same predicate as `api/db/queries/plan_amounts.sql`: `(p.month IS NULL) = (c.plan_period = 'yearly')`, joined on `(household_id, category_id)`. Missing rows mean 0.
- From 022, the plan API's `totals.yearly_items_cents` counts only yearly expense subcategories; yearly income subcategories are in no total. Keep the month screen consistent with that (or change both).
- From 022, `budget.Deps` now has `Pool` for packages that write in a transaction; overview is read only and can keep using `Queries`.

## Out of scope

Year view (028), charts, account breakdowns.

## Tests (required)

Build a fixture household with a plan and transactions, then assert exact numbers:
- Parent rollups equal the sum of their subcategories.
- Refund reduces actual. Spending with no plan → `over: true`.
- Yearly item spending does not affect `spending` or `result`, and shows correct year to date.
- Month boundaries respected.
- `state` past/current/future using a fixed clock.
- `plan_warning` triggers exactly at the boundary.
- Discounts summed correctly and do not change spending or result.
- Empty parents flagged; archived subcategory with activity included, without activity excluded.
- Cross household isolation; viewer can read.

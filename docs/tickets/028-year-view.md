# 028: Year view

**Depends on:** 025
**Phase:** Budget

## Goal

A table of the whole year: parent categories by month, actual vs planned, with totals, to see patterns and how the year is going.

## Context

`docs/DESIGN.md` screen "7. Year view".

## API

`GET /api/v1/budget/years/{yyyy}` (any role):
```json
{
  "year": 2026,
  "months": ["2026-01", ...12],
  "current_month_index": 11,            // null if not the current year
  "parents": [
    {"id":"...","name":"Food",
     "actual_cents":[...12], "planned_cents":[...12], "total_actual_cents": 0, "total_planned_cents": 0,
     "categories":[{"id":"...","name":"Groceries","actual_cents":[...12],"planned_cents":[...12], "total_actual_cents":0, "total_planned_cents":0}]}
  ],
  "spending": {"actual_cents":[...12], "planned_cents":[...12]},
  "income":   {"actual_cents":[...12], "planned_cents":[...12]},
  "result_cents": [...12],              // planned - actual spending per month, negative = over
  "discounts_saved_cents": [...12], "total_discounts_saved_cents": 0,
  "yearly_items": [{"id":"...","name":"Car Insurance","actual_cents":[...12],"planned_year_cents":120000}]
}
```
Same definitions as 024 (yearly items separate, refunds reduce actuals). One aggregate query grouped by category and month plus the plan rows; build in Go. Tests check numbers match the month endpoint for every month of a fixture year, plus cross household isolation.

## UI `/budget/year/:year`

- Year switcher.
- Table: first column pinned (parent names, tap to expand subcategories), 12 month columns plus Total. Each cell shows actual on top, planned small below; red text when actual > planned. Future months show planned only, greyed.
- Bottom rows: Spending, Income, Result (under/over per month, green/red), Discounts saved (with year total).
- Yearly items section under the table.
- On phone: horizontal scroll with the sticky first column; current month column scrolled into view on load.
- Tapping a cell opens that parent (or subcategory) for that month (025 routes).
- Link to this screen from the month screen.

## Notes from earlier tickets

- From 022, a `plan_amounts` row only counts when its shape matches the subcategory's current `plan_period`: `(p.month IS NULL) = (c.plan_period = 'yearly')`. Ignore the rest (they linger after a period switch). Yearly items are never spread into months.
- From 024, the month numbers come from `overview.Service.Month`; its package comment in `api/internal/modules/budget/overview/service.go` lists every definition (actual, spending, planned, over, yearly items, yearly income). Ticket 025 changes the plan warning so yearly income counts like yearly expenses; follow it if the year view shows a warning. "Numbers match the month screen" means following those. `CategoryActuals` in `api/db/queries/overview.sql` sums per subcategory for a date range; for the year view add a sibling query grouped by month as well, with the same SUM expressions, rather than calling the month endpoint 12 times. Mount it in the `overview` package (for example `GET /api/v1/budget/years/{yyyy}`) next to the month route.
- From 025: the month screen has a "Plan" link at the bottom (`nav aria-label="Budget pages"` in `web/src/modules/budget/overview/MonthPage.tsx`) with a comment where "Year view" goes; add the link there, to the month's year. Add the year path to `budgetPaths` in `overview/month.ts`. Tapping a cell can open the month's parent screen with `budgetPaths.parent(parentId, month)`. Whole dollar amounts use `formatDollars` in `lib/money.ts`; bars and the over test are in `overview/overviewMath.ts` (`barPercent`). The plan API now also returns `totals.yearly_income_cents`.
- From 025's income fix: income has no parent screen; its entries are listed at `budgetPaths.income(month)` (`/budget/income?month=`). If the Income row's cells are tappable, link them there.
- From 026/027: the month route runs `rec.GenerateDueFirst` before it answers (`api/internal/modules/budget/routes.go`), so recurring entries due today are already in. Mount the year route with the same middleware, or the year can lag the month screen until the hourly job runs. On the web, use the query key `["budget", "year", ...]`: recurring writes (`modules/budget/recurring/api.ts`) and entry writes already invalidate `["budget", "year"]`.
- From 027: `BackLink` with `history` now asks `useCanGoBack()` (`web/src/core/ui/historyContext.ts`), which follows the app's own navigations (`HistoryProvider` in `Layout`). A page opened from several places can use it the same way.

## Out of scope

Charts, export.

## Acceptance criteria

- [ ] Numbers match the month screen for every month.
- [ ] Usable on iPhone with horizontal scroll and pinned column.
- [ ] Vitest: cell state (over, future, normal).

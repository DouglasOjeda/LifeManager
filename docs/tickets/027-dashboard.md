# 027: Home dashboard

**Depends on:** 026
**Phase:** Budget

## Goal

Make the shell's Home screen useful and prove the module pattern: each module can contribute a card to Home. Budget contributes the first one.

## Scope

### Module home widgets

Extend `ModuleDefinition` (from 004) with `homeWidgets?: ComponentType[]`. Home renders widgets from all enabled modules in registry order. Investments and Assets will add theirs later without touching Home.

### API

`GET /api/v1/budget/summary?month=yyyy-mm` (any role) returns:
```json
{
  "month": "2026-12",
  "net_balance_cents": 1234567,
  "accounts": [{"id": "...", "name": "...", "type": "...", "current_balance_cents": 0}],
  "spending": {"this_month_cents": 210000, "same_point_last_month_cents": 190000, "planned_cents": 450000},
  "top_categories": [{"id": "...", "name": "Groceries", "actual_cents": 50000}],
  "uncategorized_count": 7,
  "recent_transactions": [ /* last 5, same shape as transactions API */ ]
}
```
- `same_point_last_month_cents`: spending from the 1st of last month through the same day number (clamped to the month's length). Compare like with like.
- `top_categories`: top 5 expense categories by actual this month.
- Reuse the queries from 020 and 025 where possible; add one query for the comparison.
- Tests including cross household isolation.

### Budget home widgets (`src/modules/budget/home/`)

1. **Cash snapshot card:** net balance across accounts, with a small list of accounts and balances (credit cards as "owed").
2. **This month card:** "Spent $2,100 of $4,500 planned", a progress bar, and "$200 more than this point last month" (or less), in plain words.
3. **Top categories:** horizontal bars built with plain divs and Tailwind (no chart library yet).
4. **Needs attention:** uncategorized count linking to the filtered list; hidden when 0.
5. **Recent transactions:** last 5, tap to edit.

All cards load from the one summary query. Skeleton loaders while loading.

## Out of scope

Charts over time, net worth history (needs snapshots; good iteration 2 item), customizing which cards show.

## Acceptance criteria

- [ ] Home shows the budget cards with correct numbers matching the budget and accounts screens.
- [ ] Adding a module widget is one line in its `ModuleDefinition`.
- [ ] Looks good at 390px and on desktop.
- [ ] Vitest for the "more/less than last month" wording.

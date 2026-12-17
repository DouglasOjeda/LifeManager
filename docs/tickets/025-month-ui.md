# 025: Month screen and drill down UI

**Depends on:** 021, 024
**Phase:** Budget

## Goal

The app's home: the current month against the plan, with drill down from parent → subcategory → expenses → detail.

## Context

`docs/DESIGN.md` screens 1 to 4. Read them closely; this is the screen Douglas sees every time he opens the app.

## Scope

### Routing

- In iteration 1 the shell's `/` redirects to `/budget` (only one module exists). Leave a comment in the router to revisit when a second module arrives.
- `/budget?month=2026-12` (month in the URL, default current month).
- `/budget/c/:parentId?month=` parent screen.
- `/budget/c/:parentId/:categoryId?month=` subcategory expense list.
- `/budget/c/:parentId/all?month=` all expenses in a parent.
- Remove the temporary `/budget/expenses` page from 021 (keep `/budget/expenses/:id` detail).

### Month screen

1. Month switcher: ‹ December 2026 ›. Also horizontal swipe (pointer events, ignore mostly vertical swipes). Tapping the month name jumps back to the current month.
2. Summary card: "Spent $2,140 of $3,000" + bar; "Income $4,200 of $4,200"; result line worded by `state` exactly as in DESIGN.md; plan warning in amber if present; "Discounts saved this month $42" line when `discounts.saved_cents > 0`, linking to the month's expense list filtered with `discounted=true` (add route `/budget/discounts?month=`, same list component).
3. Parent rows: name, "$300 / $500", bar. Bar neutral up to 100%, red when `over`. Hidden `empty` parents behind "Show all categories".
4. Yearly items card (if any): "Car Insurance $600 / $1,200 this year" with bar.
5. Pending recurring card (when `pending_recurring_count > 0`, added for real in 027): show the count and link; for now render nothing when 0.
6. No plan for this year at all → a card "Set up your 2027 plan" linking to 023, and the bars show actuals only.
7. Links at the bottom: "Plan", "Year view" (028, hide until it exists).

### Parent screen

Header with the parent's total and bar, then subcategory rows with their bars and counts, then "All Food expenses (14) ›". The + button preselects nothing here (parent is not a subcategory) but quick add's "More…" picker opens scrolled to this parent.

### Expense list screen

Header: subcategory name, month, total (`total_display_cents`). Rows grouped by day ("Today", "Yesterday", "Wed, Dec 3"): description (or the subcategory name if empty), account small, amount right aligned (refunds shown with a minus/"refund" label). Infinite scroll. Tap → detail (021). The + button preselects this subcategory.

### Data

`src/modules/budget/overview/api.ts`: `monthKeys.month(m)` under the `["budget","month"]` prefix, `useMonthOverview(m)`. Prefetch the previous and next month on idle so swiping is instant.

### Look

Clean and calm. Numbers right aligned, tabular figures (`font-variant-numeric: tabular-nums`). Red only for over plan, never for normal spending.

## Notes from earlier tickets

- From 012: `CategoryPicker` has no way to open scrolled to one parent yet. Add an optional prop for it here (each parent group is a `section` labelled by the parent name).

## Out of scope

Charts, search, account filters on these screens.

## Acceptance criteria

- [ ] Opening the app lands on the current month with correct numbers (cross check against the API).
- [ ] Swipe and arrows change months; URL updates; back button works through drill down.
- [ ] Parent → subcategory → expense → detail → edit → back shows updated numbers everywhere.
- [ ] Past month shows "Finished $X under/over plan" with the savings hint.
- [ ] Yearly items never change the month totals.
- [ ] Vitest: result line wording per state, day grouping labels, swipe threshold logic.

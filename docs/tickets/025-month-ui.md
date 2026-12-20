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
- From 021: every budget screen sits under `BudgetLayout` (`web/src/modules/budget/BudgetLayout.tsx`), a layout route in `budgetModule.routes`. It owns the + button, the quick add sheet and the toast's Undo. Add the new screens as its children so they get the + button.
- From 021: to preselect a subcategory, call `useQuickAdd().open({ category: { id, kind } })` (`transactions/quickAddContext.ts`). Today the + button itself opens with nothing preselected. For "the + button preselects this subcategory", give `BudgetLayout` a way to know the current subcategory (for example read the `:categoryId` route param in the layout, or let the page set a default through the context) and pass it as `category` when + is tapped. `QuickAddSheet` takes it as `initialCategory`.
- From 021: removing the temporary list means deleting `transactions/ExpenseListPage.tsx`, its route (the `expenses` index in `budget/module.tsx`), the "Expenses" item in `budgetModule.nav`, and its tests at the bottom of `ExpenseDetailPage.test.tsx`. `ExpenseDetailPage` links back to `/budget/expenses` (`listPath`) and goes there after a delete: point both at the drill down instead (the entry's subcategory list for that month is a good target; `tx.category` has `id` and `parent_id`).
- From 021: `lib/dates.ts` has `currentMonth()`, `todayISO()`, `yesterdayISO()`, `formatLongDate()` ("Thu, Dec 3, 2026") and `formatShortDate()` ("Dec 3"), all on the phone's local calendar. Day group labels ("Today", "Yesterday", "Wed, Dec 3") can build on them.
- From 021: transaction mutations already invalidate `["budget","month"]` and `["budget","year"]`, so put `monthKeys` under that prefix and the month screen refreshes after quick add, edit, delete and Undo. Nothing is updated optimistically yet.
- From 023: the plan lives at `/budget/plan` (this year) and `/budget/plan/:year`. Link "Set up your 2027 plan" and the bottom "Plan" link there. Until now the only way in from the budget module is a "Set up the yearly plan" link on the placeholder `BudgetHomePage.tsx`; it goes away when this screen replaces that page. There is no "Plan" item in `budgetModule.nav`.
- From 023: plan saves already invalidate `["budget","month"]` and `["budget","year"]` (`modules/budget/plan/api.ts`), so `monthKeys` under that prefix refresh after a plan change too.
- From 023: the plan screen's "Spending is above income" warning uses 024's `plan_warning` test (monthly spending plus a twelfth of yearly items, rounded down, above planned income), per month, so both screens agree. Yearly **income** subcategories are listed in the plan's Income section but count in no total, matching 022 and 024. If the month screen wants whole dollar amounts ("$3,000" not "$3,000.00"), `formatPlanAmount` in `modules/budget/plan/planMath.ts` does that; move it to `lib/money.ts` (with tests) rather than copying it.
- From 024, the endpoint is `GET /api/v1/budget/months/{yyyy-mm}`; the Go types are in `api/internal/modules/budget/overview/service.go` and its package comment holds every definition. Shape details beyond the ticket's example: `empty` is always present (true or false) on every parent and subcategory, so "Show all" can filter on it; all 10 expense parents always come back, the Income parent never does (income is only the `income` totals). Yearly **income** subcategories count in no total today, matching 022 and the plan screen; see the fix below. `yearly_items` lists a yearly expense subcategory when it has a plan this year or any entry this calendar year (even one dated after this month), so the card does not change from month to month. A month outside 2000-01 to 2100-12 or not written `yyyy-mm` is a 400 on field `month`.
- **Fix to do in this ticket (found after 024): yearly income must count like yearly expenses in the plan warning.** Today a yearly income subcategory counts in no total, so a plan that puts money in and out yearly does not cancel. Douglas's real plan: FSA $3,500/yr and 401k $3,700/yr as yearly income (gross pay), and the same two as yearly expenses (Health, Savings). The warning adds the expenses' $600/mo to spending but drops the income's $600/mo, so it says "Spending is above income in every month" ($6,050 against $5,888.33) when the plan is really $438.33 under. Douglas chose this rule: **spending planned + floor(yearly expenses / 12) > income planned + floor(yearly income / 12)**. Change every place that runs the test, in this PR:
  - API `overview.Service.Month` (`api/internal/modules/budget/overview/service.go`): sum the yearly plan of yearly income subcategories (archived ones with amounts included, as for yearly items) and add its twelfth to the income side of `plan_warning`. Update the package comment. `income.planned_cents` stays monthly subcategories only, the same way `spending` leaves out yearly items, and yearly income is still not listed in `yearly_items`.
  - Plan API `Totals` (`api/internal/modules/budget/plan/service.go`): add `yearly_income_cents`, the yearly income twin of `yearly_items_cents`, so the plan API, the plan screen and the month screen stay consistent (022 note: "or change both").
  - Plan screen: `liveTotals` and `monthsOverIncome` in `web/src/modules/budget/plan/planMath.ts` track yearly income and put its twelfth on the income side; the cache update near `yearly_items_cents` sends the new total too. `PlanPage.tsx` shows "Plus yearly income $X/yr" under the income line, the way it shows "Plus yearly items $X/yr".
  - Tests: Go and Vitest cases for Douglas's case ($7,200 yearly in and out, no warning), the boundary with both sides rounded down, and yearly income alone pulling a plan back under. Update the existing tests that assert yearly income counts nowhere (`overview` `TestPlanWarning`, plan `TestGetTotals`, `planMath` tests).
- From 024, a subcategory's `count` is its entries this month. For "All Food expenses (14)", add up `count` over the parent's subcategories. `discounts.count` is how many entries had an original price.

## Fix after merge: income entries could not be reached

Found after #27 merged. The temporary `/budget/expenses` list from 021 was the only screen that listed income, and this ticket removed it. The drill down covers the 10 expense parents only, so income entries had no way in, and could not be edited or deleted on the phone. Fixed in its own PR (branch `ticket/025b-income-list`):

- The month screen's Income line is a link to `/budget/income?month=`, a new route that reuses the drill down's list (`IncomePage` in `overview/ExpenseListPage.tsx`, filtered with `kind=income`).
- On that list the + button opens quick add on Income (`QuickAddOptions.kind`, `QuickAddSheet`'s `initialKind`).
- An income entry's detail goes back to, and after a delete returns to, the month's income list instead of the month.
- DESIGN.md's Income line now says it can be tapped.

## Out of scope

Charts, search, account filters on these screens.

## Acceptance criteria

- [ ] Opening the app lands on the current month with correct numbers (cross check against the API).
- [ ] Swipe and arrows change months; URL updates; back button works through drill down.
- [ ] Parent → subcategory → expense → detail → edit → back shows updated numbers everywhere.
- [ ] Past month shows "Finished $X under/over plan" with the savings hint.
- [ ] Yearly items never change the month totals.
- [ ] Vitest: result line wording per state, day grouping labels, swipe threshold logic.

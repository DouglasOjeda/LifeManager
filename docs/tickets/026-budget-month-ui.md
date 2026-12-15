# 026: Budget month UI

**Depends on:** 021, 025
**Phase:** Budget

## Goal

The main budget screen: pick a month, see each category's planned vs actual with progress bars, edit planned amounts inline, and tap into the transactions behind a number.

## Screen `/budget` (Overview, becomes the budget module's landing tab)

1. **Month switcher** at the top: `‹ December 2026 ›`. Month in the URL (`/budget?month=2026-12`), default current month.
2. **Summary card:** Income actual / planned, Spending actual / planned, and "Left to spend" = expense planned minus expense actual. If uncategorized count > 0, a yellow line "7 uncategorized transactions (-$180.00)" linking to the filtered transaction list.
3. **Groups** (collapsible, expanded by default): group header with totals; category rows with:
   - name, `actual of planned` (e.g. "$500 of $600"), a progress bar.
   - Bar color: under 85% neutral, 85 to 100% amber, over 100% red. Income categories use a different neutral palette (more is good there).
   - Tap the planned amount to edit inline (`MoneyField`), save on blur or Enter via the PUT endpoint, optimistic update with rollback on error.
   - Tap the row elsewhere to open transactions filtered by that category and month.
4. **Empty month:** if no lines exist, show "Copy last month's budget" (calls copy-previous) and "Start from scratch".
5. Viewer: no inline editing, no copy button.

### Data

`src/modules/budget/budgets/api.ts`: `budgetKeys.month(m)`, `useBudgetMonth(m)`, `useSetPlanned(m)`, `useCopyPrevious(m)`. Transaction mutations from 021 must also invalidate `budgetKeys.all` so actuals stay right.

### Nav

`budgetModule.nav` becomes: Overview, Transactions, Accounts, Import. Bottom tab "Budget" lands on Overview.

## Out of scope

Charts (027 has a simple one), rollover, notes per category.

## Acceptance criteria

- [ ] Setting planned amounts for a month and adding transactions updates bars live.
- [ ] Month switching works and the URL updates.
- [ ] Copy last month works and only shows when the month is empty.
- [ ] Inline edit on iPhone shows the decimal keypad and does not zoom the page (font size at least 16px on inputs).
- [ ] Vitest: bar color thresholds, inline edit save and rollback.

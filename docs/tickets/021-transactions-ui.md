# 021: Transactions UI

**Depends on:** 012, 020
**Phase:** Budget

## Goal

See, search, add, edit, categorize and delete transactions, fast on an iPhone. Quick entry matters most: logging a purchase in the store should take a few seconds.

## Scope

### Data layer `src/modules/budget/transactions/api.ts`

- `transactionKeys` (`all`, `list(filters)`, `detail(id)`).
- `useTransactions(filters)` with `useInfiniteQuery` and `next_cursor`.
- `useCreateTransaction`, `useUpdateTransaction`, `useDeleteTransaction`, `useBulkCategorize`. On success, invalidate `transactionKeys.all` and `accountKeys.all` (balances change). Optimistic update for category changes is nice but optional.
- Filters live in the URL search params (so back/forward and sharing a filtered view work). A small `useTransactionFilters()` hook reads/writes them.

### Screens

1. **List** `/budget/transactions`:
   - Grouped by date with sticky date headers ("Today", "Yesterday", "Wed, Dec 3").
   - Row: payee (bold), category label or an "Uncategorized" chip, account name small, amount right aligned (`formatCents`; inflows green, outflows default text color, not red).
   - Infinite scroll (IntersectionObserver on a sentinel) with a "Load more" fallback button.
   - Filter bar: search box (debounced 300ms), account select, category select (includes "Uncategorized"), date range presets (This month, Last month, Last 90 days, Custom).
   - "Uncategorized: N" banner linking to the uncategorized filter, since imports land there.
   - Empty state with buttons "Add transaction" and "Import CSV" (import link can be disabled until 024).
2. **Add/Edit sheet** (bottom sheet on mobile):
   - Field order tuned for speed: amount first (autofocus, `inputMode="decimal"`), expense/income toggle (default expense, which makes the amount negative), payee, category, account (defaults to the last used account, remembered in `localStorage`), date (defaults to today), memo, cleared.
   - The user always types a positive amount; the toggle sets the sign. Unit test that "Expense 12.50" sends `-1250` and "Income 12.50" sends `1250`.
   - Category select: searchable, shows "Group › Category", only leaf categories, grouped by kind.
   - Payee autocomplete is nice to have; if added, use distinct recent payees from the loaded list (no new endpoint).
   - Delete button with confirm in edit mode.
3. **Bulk categorize:** long press or a "Select" button enters selection mode; pick a category for all selected.
4. **Floating "+" button** on all budget screens opens the add sheet.
5. **Account detail** `/budget/accounts/:id`: account header with balance, then the transaction list filtered to that account. Accounts list in the budget module links here.

### Budget module nav

Update `budgetModule.nav`: Overview (placeholder until 026), Transactions, Accounts. Bottom tab "Budget" lands on Transactions for now.

## Out of scope

Swipe actions, payee management, receipts, splitting.

## Acceptance criteria

- [ ] Add a transaction on an iPhone in under 10 seconds from opening the app (amount, payee, category, save).
- [ ] List scrolls smoothly through 1,000+ transactions (use a seed script `make seed-dev` that creates realistic fake data; add it in this ticket).
- [ ] Filters update the URL and survive refresh.
- [ ] Editing or deleting updates the list and account balances without refresh.
- [ ] Viewer sees no add/edit/delete/select controls.
- [ ] Vitest: sign toggle, filter URL sync, date grouping labels.

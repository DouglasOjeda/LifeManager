# 021: Quick add, expense detail and edit UI

**Depends on:** 012, 020
**Phase:** Budget

## Goal

The most important UX in the app: log an expense on the iPhone in about three taps plus the amount. Also the expense detail screen with edit and delete.

## Context

`docs/DESIGN.md` screens "4. Expense detail" and "5. Quick add", and principle 1. Read them before starting.

## Scope

### Data layer `src/modules/budget/transactions/api.ts`

`transactionKeys` (`all`, `list(filters)`, `detail(id)`, `hints(kind)`), `useTransactions(filters)` (`useInfiniteQuery`), `useTransaction(id)`, `useEntryHints(kind)`, `useCreateTransaction`, `useUpdateTransaction`, `useDeleteTransaction`. Every mutation invalidates `transactionKeys.all` and `["budget","month"]` and `["budget","year"]` prefixes (those keys are created in 025 and 028; invalidating a key nobody uses yet is harmless).

### Quick add sheet (`QuickAddSheet`)

- Global floating **+** button (bottom right, above the tab bar, 56px) on every budget screen. Opens a bottom sheet instantly (no route change, no spinner: hints are prefetched when the app loads).
- Layout top to bottom: Expense | Income toggle (Expense default); amount (`MoneyField`, autofocus, decimal keypad); subcategory chips from `top_categories` (6 chips + "More…" which opens `CategoryPicker`); a compact row with Account (defaults to `last_account_by_category[selected]`, else `last_account_id`, else first account), Date (Today / Yesterday / pick), and Description (optional text); Save button; "Refund" small toggle when Expense.
- A collapsed "More" link below that row reveals Notes and **Original price** (`MoneyField`). It stays closed by default and its state is not remembered, so the normal path never gets longer. With an original price above the amount, show "You saved $6.88" live; at or below the amount, show an inline error. Hidden for income and refunds.
- Selecting a chip and having an amount enables Save. Enter on the amount field also saves if a chip is selected.
- When opened from a parent or subcategory screen (025), preselect that subcategory (pass it as a prop).
- On save: close the sheet, show a toast "Saved $45.12 · Groceries" (plus " · $6.88 off" when discounted) with **Undo** (deletes it) for 5 seconds. Optimistically update the month query if easy; otherwise invalidation is fine as long as the month screen refreshes within a moment.
- Errors stay in the sheet with the message; nothing typed is lost.
- iOS details: the sheet must sit above the keyboard (use `visualViewport` resize, test on a real iPhone), inputs at 16px+ font, tap targets 44px+.

### Expense detail `/budget/expenses/:id`

Big amount (refunds shown with a "Refund" label), description, then rows: Date (`Wed, Dec 3, 2026`), Category (`Food › Groceries`), Account, Original price with "saved $6.88" (only when set), Notes, Recurring (hidden until 026). Buttons Edit and Delete (confirm). Edit opens the quick add sheet filled in, with "More" expanded if notes or an original price exist.

### Temporary list

Until 025 builds drilldown, add a simple `/budget/expenses` page listing this month's entries (newest first) linking to detail, so this ticket is testable end to end. 025 replaces it.

## Notes from earlier tickets

- From 004: `parseDollarsToCents` (`web/src/lib/money.ts`) parses what was typed and nothing more. It returns `0` for `"0"`, accepts `"12."` and `".5"`, and returns a negative number for `"-4.20"` or `"(4.20)"`. `MoneyField` and the quick add form must decide the sign from the Expense/Income/Refund toggles, and must reject `0` and typed negatives themselves.
- From the 004 review: switch the service worker from auto update to a "tap to update" prompt. Today `vite.config.ts` uses `registerType: "autoUpdate"`, so when a new version deploys the open app reloads itself, and a half typed expense is lost. Rare, but it hits the most important screen. Change it to `registerType: "prompt"`. Then use `useRegisterSW` from `virtual:pwa-register/react` (add `vite-plugin-pwa/react` to `types` in `tsconfig.app.json`) to show a small "New version available, tap to update" banner in the shell, which calls `updateServiceWorker(true)`. Never reload while the quick add sheet is open. Add a test that the banner shows when `needRefresh` is true.
- From 012: `MoneyField` (`web/src/core/ui/MoneyField.tsx`) works in cents: props `cents` and `onChange(cents | null)`. It rejects typed negatives by default (`allowNegative`) and takes `allowZero={false}` for quick add, so the toggles decide the sign. `parseMoneyInput` in `core/ui/moneyInput.ts` is the pure version. Use it with React Hook Form through a `Controller`.
- From 012: `Sheet` (`core/ui/Sheet.tsx`) is the bottom sheet / desktop modal. It does not handle the iOS keyboard yet: the `visualViewport` work belongs here. Render sheets only while open (the screens do `{open && <XSheet />}`) so each opening starts with fresh form values.
- From 012: toasts: `useToast().show({ message, action: { label: "Undo", onClick } })` from `core/ui/toastContext.ts`. `ToastProvider` wraps the shell in `Layout.tsx`, one toast at a time, 5 seconds by default. Run Undo from a component that stays mounted (the page, not the sheet that just closed); settings screens do this for archive.
- From 012: `CategoryPicker` (`core/categories/CategoryPicker.tsx`) takes `kind`, `selectedId`, `onSelect(option)` and `autoFocusSearch`. It is just the list; put it inside a `Sheet` for "More…". `useCategoryOptions({ kind })` gives the same options with labels like `Food › Groceries` for chips and the detail screen.
- From 012: account hooks are in `core/accounts/api.ts` (`useAccounts`, `accountKeys`). `formErrors(err, fields)` in `core/api/errors.ts` maps API 400/409 errors onto form fields.
- From 017: optional, one line: `z.config({ jitless: true })` in `web/src/main.tsx` (before anything builds a schema) stops zod's `Function("")` probe, which the production CSP blocks and reports in the console on every load. Nothing breaks without it.
- From 020, API behavior the form must follow: send `amount_cents` positive and let the server sign it. `is_refund` is only valid on expense categories. `original_cents` is only valid on non refund expenses and must be greater than the amount. PATCH checks the result as a whole, so switching an entry to Income, or turning on Refund, while it has an original price is a 400 on `original_cents`: the edit form must send `"original_cents": null` in the same PATCH when it hides the field. Likewise moving a refund to an income category needs `"is_refund": false` in the same PATCH. `null` clears `original_cents`; every other field rejects `null`.
- From 020, list: `GET /budget/transactions` returns `next_cursor: null` on the last page, and `total_display_cents` / `total_discount_cents` for the whole filter on every page. The total nets refunds out of spending; with no `kind`, `category_id` or `parent_id` filter it adds spending and income together, so the temporary list should pass `kind` if it shows a total.
- From 020, entry hints: `GET /budget/transactions/entry-hints?kind=expense|income` (default expense). `top_categories` is padded from the fallback parents only up to 6 and only with active subcategories, so it can still be short (or, for a household with every fallback archived and no history, empty); keep "More…" always visible. For income the fallback is the first Income subcategory. `last_account_by_category` and `last_account_id` only ever name active accounts.
- From 020, dates: the server decides "today" in `APP_TIMEZONE` (America/Chicago) and rejects `occurred_on` more than a year ahead or ten years back. Send the date the user picked as `YYYY-MM-DD` from the phone's local calendar, never `toISOString()` (that is UTC and flips to tomorrow in the evening).

## Out of scope

Payee/description autocomplete (iteration 2), receipts, Siri/Shortcuts.

## Acceptance criteria

- [ ] On a real iPhone (installed PWA), logging a $5 coffee takes: tap +, type 5, tap Coffee, tap Save. Four taps, done in under 5 seconds.
- [ ] Account defaults to the one last used for that subcategory.
- [ ] Undo in the toast removes the entry.
- [ ] Detail shows everything listed above; edit and delete work and lists update.
- [ ] Income toggle shows income subcategories and saves positive amounts.
- [ ] Entering an original price shows the live saved amount, saves, and appears on the detail; the normal four tap path is unchanged.
- [ ] Viewer sees no + button, no Edit/Delete.
- [ ] Vitest: default account logic, Save enable rules, refund toggle only for expenses, Undo calls delete, original price validation and live saved text.

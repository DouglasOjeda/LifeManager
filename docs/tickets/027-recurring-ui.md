# 027: Recurring expenses UI

**Depends on:** 025, 026
**Phase:** Budget

## Goal

Manage recurring rules and confirm pending ones with one tap.

## Context

`docs/DESIGN.md` screen "8. Recurring" and the pending card on screen 1.

## Scope

1. **Settings → Recurring** (`/settings/recurring`): list of rules showing name, amount, `Food › Groceries`, account, schedule in words ("Monthly on the 1st", "Yearly on Mar 15", "Monthly on the last day" for 31), mode badge (Auto / Confirm), paused state. Tap to edit in a sheet: name, amount, subcategory (`CategoryPicker`), account, cadence, day (and month for yearly), mode, start date, optional end date. Pause/resume and delete (confirm dialog explains that past expenses stay).
2. **Make recurring from an expense:** on the expense detail (021), a "Make recurring" action opens the rule sheet prefilled from that expense (day from its date, mode Confirm).
3. **Pending card on the month screen:** "2 recurring to confirm ›". Opens a sheet listing each pending item: name, amount, due date, with buttons **Confirm** (one tap), **Edit** (opens amount/date/account then confirm) and **Skip**. Confirming removes the item and updates the month numbers.
4. **Detail screen:** show "Recurring: Rent" linking to the rule.

### Data

`src/modules/budget/recurring/api.ts`: rule hooks, `usePendingRecurring()`, `useConfirmOccurrence`, `useSkipOccurrence`. Confirm/skip invalidate month, year and transaction queries.

## Notes from earlier tickets

- From 012: add the Recurring link to the `links` list at the top of `web/src/app/pages/SettingsPage.tsx`, and the route as another child of `settings` in `web/src/app/routes.tsx`. The account picker can be a `Select` over `useAccounts()`; the subcategory picker is `CategoryPicker`. Delete needs `ConfirmDialog` (`core/ui`).
- From 021: the expense detail (`web/src/modules/budget/transactions/ExpenseDetailPage.tsx`) has no Recurring row yet. When 026 fills `recurring` on the transaction, add a `Row label="Recurring"` with `tx.recurring.name` (only when it is not null), next to "Make recurring". The `Transaction` type in `transactions/api.ts` already has `recurring: { rule_id, name } | null`.
- From 025: the month screen (`web/src/modules/budget/overview/MonthPage.tsx`) already shows "N recurring to confirm" when `pending_recurring_count > 0`, as plain text with no link because there was no page to open. Turn it into the link to the confirm list here (add its path to `budgetPaths` in `overview/month.ts`). Confirming or skipping should invalidate `monthKeys.all` (`["budget","month"]`) so the count and the totals refresh.
- From the 025 review: Back on the expense detail does nothing when the page was reached through a login redirect. `BackLink` with `history` (`web/src/core/ui/BackLink.tsx`) and the delete in `ExpenseDetailPage.tsx` decide "there is an earlier page" with `location.key !== "default"`, but the redirect to `/login` and back to `next` are replace navigations that give the page a new key with nothing behind it, so `navigate(-1)` leaves the app or does nothing. Use React Router's history index instead (`window.history.state?.idx > 0`, which it keeps in history state), or track in-app navigations, and fall back to the drill down path otherwise. Add a test that renders the detail through `/login?next=/budget/expenses/:id` and checks Back lands on the subcategory list. This ticket adds the Recurring row to that page, so it is the natural place.
- From 026, API shapes: `GET /budget/recurring` and `GET /budget/recurring/pending` return `{"items": [...]}`. A rule has `amount_cents` (always positive) with `kind`, `category {id, name, parent_id, parent_name}` and `account {id, name, type}` like a transaction, `cadence`, `day_of_month`, `month_of_year` (null unless yearly), `mode`, `starts_on`, `ends_on`, `paused`, `paused_at`, and `next_due_on` (null when paused or ended). A pending item has `id`, `due_on`, `rule {id, name}` and the rule's current `amount_cents`, `kind`, `category` and `account`, which is what a plain confirm adds. Confirm answers 200 with the created `Transaction`; skip answers 204; both are 409 once the occurrence is no longer pending. The confirm body is optional (`amount_cents`, `occurred_on`, `account_id`). POST, PATCH, pause and resume answer with the rule. PATCH takes `month_of_year: null` and `ends_on: null` to clear them, and switching `cadence` to monthly clears the month by itself.
- From 026, behavior the sheet should explain: creating, editing or resuming a rule generates what is already due at once (up to 24 per rule per run). So an Auto rule with a start date in the past adds those expenses immediately; say so next to the start date (for example "Expenses since Oct 1 will be added now"). Resuming marks the dates missed while paused as skipped rather than adding them; pausing first adds anything already due. Edits only change future entries, and a new day, month or cadence starts in the month (or year, for a yearly rule) after the latest entry, so moving Rent from the 1st to the 15th on Dec 20 makes the next one Jan 15. A yearly rule switched to monthly starts the next January. When an edit changes the schedule, show the new `next_due_on` from the response so it is clear when the next one comes. The rule list does not say whether its subcategory or account was archived since; the rule keeps running with them.
- From 026: the web `TransactionFilters` now has `plan_period`, and the parent screen's "All" list sends `plan_period: "monthly"`, so yearly items stay out of it as they do from the parent's total.

## Out of scope

Push notifications for due items.

## Acceptance criteria

- [ ] Create "Rent $1,500 monthly on the 1st, Auto": it appears in the month automatically.
- [ ] Create "Netflix $15.49 monthly, Confirm": it shows in the pending card; one tap confirms it.
- [ ] Edit then confirm with a different amount works.
- [ ] Viewer sees rules and pending items read only.
- [ ] Vitest: schedule wording, rule form validation (yearly needs a month).

# 024: CSV import UI

**Depends on:** 021, 023
**Phase:** Budget

## Goal

A step by step import flow that works on desktop and on the iPhone (Files app picker): pick account, upload, map columns, review, import, then go categorize.

## Screens (`/budget/import`)

A 4 step wizard with a step indicator. State lives in the URL (`/budget/import/:batchId?step=map`) so refresh does not lose progress.

1. **Upload:** account select (defaults to last used), file input `accept=".csv,text/csv"`. Shows upload errors from the API. If the response has `already_imported`, show a warning "This exact file was imported on Dec 3" with Continue / Cancel.
2. **Map columns:**
   - Table of the first 10 sample rows with column headers.
   - Selects for Date column, Date format (friendly labels with an example parsed from the first row), Amount mode (one column / separate debit and credit), Amount or Debit + Credit columns, Payee column, Memo column (optional), "Flip sign" checkbox with helper text: "Turn this on if purchases show as positive numbers."
   - Prefilled from `suggested_mapping`. A line saying "Using saved settings for Chase Checking" when a profile existed.
   - "Preview" calls `POST /{id}/preview`.
3. **Review:**
   - Summary chips: New 40, Duplicates 3, Possible duplicates 1, Errors 0.
   - List of rows with a checkbox each. New rows checked by default. Duplicates shown greyed and unchecked, not selectable. Possible duplicates unchecked by default with "Looks like: <date> <payee> <amount>" from the matched transaction (fetch it with `useTransaction(match_transaction_id)`). Errors shown in red with the message and line number, not selectable.
   - Sanity line: "Net change: -$1,234.56 across 40 transactions, Dec 1 to Dec 31." This catches a wrong sign quickly: if a checking account import shows a big positive net, the mapping is probably flipped. If more than 80% of rows are positive on a credit card or checking account, show a yellow hint suggesting "Flip sign".
   - "Save these column settings for this account" checkbox, on by default.
   - Import button → commit.
4. **Done:** "Imported 40 transactions into Chase Checking." Buttons: "Categorize them" (goes to transactions list filtered to uncategorized + this account), "Import another", "Undo this import".

### Import history (`/budget/imports`)

List of batches: date, account, filename, status, counts. Committed batches have an Undo button with a confirm dialog that says how many transactions will be deleted and that any categories set on them will be lost.

### Wiring

- `src/modules/budget/imports/api.ts` with hooks for upload (multipart via `FormData`; `apiFetch` must not set JSON content type for `FormData`, fix that in the client), preview, commit, undo, list.
- On commit/undo success invalidate transactions, accounts and imports queries.
- Enable the "Import CSV" buttons added in 021. Add "Import" to the budget module nav.

## Out of scope

Drag and drop upload (nice on desktop, skip for now), editing rows inside the review table.

## Acceptance criteria

- [ ] Import each fixture from 022 end to end in the browser.
- [ ] On iPhone, picking a CSV from the Files app works.
- [ ] Re-importing the same file shows the warning and then all rows as duplicates.
- [ ] Undo from history removes the rows and balances update.
- [ ] Refreshing mid wizard keeps the batch and step.
- [ ] Vitest: mapping form validation (debit/credit mode requires both columns), the "mostly positive" hint logic, row selection defaults.

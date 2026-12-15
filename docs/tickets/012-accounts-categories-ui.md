# 012: Accounts and categories settings UI

**Depends on:** 009, 010, 011
**Phase:** Core

## Goal

Screens to manage financial accounts and categories. After this, Douglas can set up his real accounts with opening balances, which is the first useful thing the app does.

## Context

APIs from 010 and 011. Frontend conventions in ARCHITECTURE.md. Accounts and categories are core, so the code goes in `src/core/accounts` and `src/core/categories`, and the screens live under Settings, but the Budget module also links to them.

## Scope

### Accounts (`/settings/accounts`)

1. `src/core/accounts/api.ts`: `accountKeys`, `useAccounts({includeArchived})`, `useAccount(id)`, `useCreateAccount`, `useUpdateAccount`, `useArchiveAccount`, `useUnarchiveAccount`. Mutations invalidate `accountKeys.all`.
2. List screen: grouped by type (Cash and Checking, Savings, Credit Cards, Other). Each row: name, institution + last4 in small text, `formatCents(current_balance_cents)`. Credit card negative balances shown as "$1,234.56 owed" in a neutral color, not red. Totals row at the bottom: "Net" = sum of all balances. Toggle to show archived.
3. Add/edit as a bottom sheet on mobile, modal on desktop. Fields: name, type (select), institution, last4, opening balance (text input using `parseDollarsToCents`, `inputMode="decimal"`), opening balance date (native date input). For credit cards, add helper text: "Enter what you owe as a positive number." and negate it before sending, so the sign convention stays right without the user thinking about it. Write a unit test for this.
4. Archive with a confirm step.

### Categories (`/settings/categories`)

1. `src/core/categories/api.ts` with the same pattern. Also export `useCategoryOptions(kind?)` that flattens the tree into `{id, label: "Food › Groceries", kind}` for select inputs (leaf categories only). Transactions and budgets will use this.
2. Screen: three sections (Expense, Income, Transfer). Groups as headers, children listed under each. Tap to rename inline. "Add category" under each group, "Add group" per section. Archive with confirm.
3. Reorder: up/down buttons are fine (no drag and drop needed in iteration 1).

### Shared UI

Put reusable pieces in `src/core/ui/`: `Button`, `TextField`, `MoneyField` (wraps parse/format), `Select`, `DateField`, `Sheet` (bottom sheet / modal), `ConfirmDialog`, `EmptyState`, `ErrorBanner`. Keep them simple Tailwind components; no component library.

### Permissions

Hide add/edit/archive controls when `canWrite` is false.

### Nav

Settings page gets links: Accounts, Categories, Profile (name + logout from 009).

## Out of scope

Drag and drop, icons/colors for categories, account detail page with transactions (021).

## Acceptance criteria

- [ ] Can create Checking, Savings and a Credit Card with opening balances; list shows the right totals and credit card shows "owed".
- [ ] Editing and archiving work and the list updates without a refresh.
- [ ] Category tree shows the seeded defaults; can add, rename, reorder and archive.
- [ ] Logged in as a viewer (create one with `lmctl`), no write controls appear.
- [ ] Vitest tests: `MoneyField` parsing, credit card sign flip, `useCategoryOptions` flattening.
- [ ] Usable at 390px.

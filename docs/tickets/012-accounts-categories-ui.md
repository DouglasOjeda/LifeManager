# 012: Accounts and categories settings UI

**Depends on:** 009, 010, 011
**Phase:** Core

## Goal

Settings screens to manage accounts and subcategories, plus the shared form components and the category picker that quick add (021) will reuse.

## Context

`docs/DESIGN.md` screen "9. Settings". APIs from 010 and 011.

## Scope

### Accounts (`/settings/accounts`)

- `src/core/accounts/api.ts`: `accountKeys`, `useAccounts({includeArchived})`, create, update, archive, unarchive hooks. Mutations invalidate `accountKeys.all`.
- List grouped by type. Each row: name, type, `•••• 1234` if last4. Add/edit in a bottom sheet (modal on desktop): name, type, last4. Archive with confirm. Toggle to show archived.

### Categories (`/settings/categories`)

- `src/core/categories/api.ts` with the same pattern.
- `useCategoryOptions({kind, includeArchived})`: flattens the tree into `{id, label: "Food › Groceries", parentId, parentName, kind, planPeriod}` for pickers. Subcategories only.
- Screen: each parent as a section header (tap the name to rename). Under it, its subcategories with a "Yearly" badge where `plan_period = yearly`. "Add subcategory" at the bottom of each section. Tap a subcategory to edit: name, parent (move), "Plan this yearly" switch, archive.
- Reorder with up/down buttons (no drag and drop).
- No delete anywhere. Parents show no archive control.

### Shared UI in `src/core/ui/`

`Button`, `TextField`, `MoneyField` (uses `parseDollarsToCents` and `formatCents`, `inputMode="decimal"`, font size at least 16px so iOS does not zoom), `Select`, `DateField`, `Sheet` (bottom sheet on mobile, modal on desktop), `ConfirmDialog`, `Toast` (with an optional action button, used for Undo in 021), `EmptyState`, `ErrorBanner`. Plain Tailwind, no component library.

### `CategoryPicker` in `src/core/categories/`

Searchable list grouped by parent, subcategories only, filtered by kind, excludes archived. Used by quick add, recurring and plan screens.

### Permissions

Hide add/edit/archive controls when `canWrite` is false.

### Nav

Settings page links: Accounts, Categories, Profile (from 009). Recurring is added in 027.

## Notes from earlier tickets

- From 009: `usePermissions()` is in `web/src/core/auth/usePermissions.ts` and returns `{ canWrite }` (true for owner and editor). The top bar already shows a "Read only" badge for viewers.
- From 009: Settings (`web/src/app/pages/SettingsPage.tsx`) has a Profile card (name, email, household, role, Log out) and a placeholder card. Turn it into the links list: move the Profile card behind the Profile link or keep it at the top, and replace the placeholder with the Accounts and Categories links. `SettingsPage.test.tsx` covers logout; keep it passing.
- From 009: a 401 from any API call (except `/auth/*`) clears the query cache and sends the user to `/login?next=<page>`. Screens do not need their own 401 handling.
- From 009: for screen tests, `web/src/test/renderApp.tsx` renders the real routes with a fresh query cache. Use `stubSession({ loggedIn: true, extra: { "GET /accounts": () => jsonResponse(200, ...) } })` to stub the API; any request without a handler fails the test.

- From 010, accounts API shape: `GET /accounts` returns `{"items":[...]}` with archived accounts left out unless `?include_archived=true`, sorted by `sort_order` then name (case insensitive). Each item is `{"id","name","type","last4","sort_order","archived"}`; `last4` is `null` when unset. `POST /accounts` answers 201 with the account; PATCH, archive and unarchive answer 200 with it.
- From 010: on PATCH, `"last4": null` or `"last4": ""` clears it; a missing field is kept. `sort_order` is any int32, negative allowed, default 0, so drag to reorder can send new numbers for the moved rows.
- From 010: a duplicate active name (case insensitive, trimmed) is a 409 `conflict` on create, rename and unarchive (unarchiving when another active account took the name). Show the message under the name field. Validation 400s carry `fields` for `name`, `type` and `last4`.

- From 011, categories API shape: `GET /categories` returns the tree `{"items":[{"id","slug","name","kind","sort_order","children":[{"id","name","kind","plan_period","sort_order","archived"}]}]}`, parents and children each sorted by `sort_order` then name. Archived subcategories are left out unless `?include_archived=true`. There is no `GET /categories/{id}`; use the tree.
- From 011: `POST /categories` (201), PATCH, archive and unarchive (200) answer with one flat category: `{"id","parent_id","slug","name","kind","plan_period","sort_order","archived"}`. A parent has a `slug` and `null` for `parent_id` and `plan_period`; a subcategory has `null` for `slug`. Invalidate the whole tree query after any write.
- From 011: a new subcategory goes to the end of its parent (the server sets `sort_order` to the highest + 1). Moving it to another parent keeps its `sort_order`. Only parents of the same kind are valid move targets, so the parent picker in the edit form should list just those.
- From 011: errors to show. 409 `conflict` for a duplicate active name under the same parent (case insensitive, trimmed) on create, rename, move and unarchive, and for renaming a parent to another parent's name. 400 with `fields` for `name` (1 to 40 characters), `parent_id` and `plan_period`. Archive or unarchive on a parent is a 400 with no fields, and PATCH on a parent with `parent_id` or `plan_period` is a 400, so the UI should not offer those for parents.
- From 011 review: every 400 about one field now has `fields`, including an unknown field and a wrong type (`{"sort_order":"1"}` gives `fields: {"sort_order": "wrong type"}`), in accounts too. Only a body that is not JSON at all has no `fields`.

## Out of scope

Drag and drop, icons/colors.

## Acceptance criteria

- [ ] Can add Chase Checking, Amex (credit card, last4) and see Cash from the seed.
- [ ] Category screen shows the 11 seeded parents; can rename a parent, add/rename/move/archive subcategories, toggle yearly.
- [ ] No way to delete or archive a parent in the UI.
- [ ] Viewer sees no write controls.
- [ ] Vitest: `MoneyField` parsing, `useCategoryOptions` flattening and filtering, `CategoryPicker` search.
- [ ] Usable at 390px.

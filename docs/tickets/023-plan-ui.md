# 023: Plan editor UI

**Depends on:** 021, 022
**Phase:** Budget

## Goal

A screen to set up the year's plan quickly: one amount per subcategory that applies to every month, with the option to vary by month, yearly items, planned income, and copy from last year.

## Context

`docs/DESIGN.md` screen "6. Plan".

## Scope

Route `/budget/plan/:year` (default current year). Linked from the month screen (025) and Settings.

1. **Header:** year switcher (‹ 2027 ›), totals line: "Planned spending $3,000/mo · Income $4,200/mo", and a red note when spending > income for any month ("Spending is above income in 3 months").
2. **Empty year:** big card "Copy plan from 2026" (if 2026 exists) and "Start from scratch". Copy calls the copy endpoint.
3. **Income section first** (Income parent's subcategories), then each expense parent in order, then a **Yearly items** section.
4. **Subcategory row:** name, `MoneyField` showing the every month amount. Saves on blur with the `every_month` body. A "Vary by month" link expands 12 small fields (Jan to Dec, 3 per row on phone) and saves with the `months` body. When months differ, the collapsed row shows "Varies · avg $420".
5. **Yearly items:** one field per yearly subcategory, saves with `yearly`.
6. **Parent header** shows its live monthly total (sum of the collapsed values).
7. Saving shows a subtle check mark per row; errors show inline and keep the typed value.
8. "Add subcategory" link per parent opens the same sheet as settings (012), so the plan can be built without leaving the screen.
9. Viewer: everything read only.

### Data

`src/modules/budget/plan/api.ts`: `planKeys.year(y)`, `usePlan(y)`, `useSetPlanAmount(y)` (optimistic update with rollback), `useCopyPlan(y)`, `usePlanYears()`. Plan mutations also invalidate the month and year queries.

## Notes from earlier tickets

- From 012: the "Add subcategory" sheet is `SubcategorySheet` in `web/src/core/categories/components/SubcategorySheet.tsx`. Pass `parent`, `subcategory={null}`, `parents` (the tree) and `onClose`. It already has the "Plan this yearly" switch. `MoneyField` takes `cents` and `onChange`, and allows $0 by default, which a plan needs.
- From 022, the API is mounted at `/api/v1/budget/plans` (plural). `PUT /{year}/categories/{id}` returns that one subcategory in the same shape as a GET `categories[]` entry (`months`, `same_every_month`, `yearly_cents`, ...), so the optimistic update can drop the response straight in. A yearly subcategory comes back with 12 zero `months` and its amount in `yearly_cents`; a monthly one has `yearly_cents: null`.
- From 022, `GET /years` returns `{"items": [2026, 2027]}`, oldest first. A year "has a plan" when it has a stored amount that counts for the subcategory's current period; the copy endpoint's 409 uses the same test, so "only show Copy for empty years" can trust `/years` (or all zero totals).
- From 022, `totals.yearly_items_cents` sums only yearly **expense** subcategories. A yearly income subcategory (say a bonus) shows in its own `yearly_cents` and in no total. Decide in this ticket whether the Yearly items section lists income ones too.
- From 022, archived subcategories that still have amounts this year come back with `archived: true`, and PUT still accepts them (so an old amount can be zeroed). Show them read only or with just a clear action, your call.

## Out of scope

Bulk paste, percentages, charts.

## Acceptance criteria

- [ ] Setting up a full plan for 2027 from scratch takes a few minutes on the phone.
- [ ] Vary by month works and collapses back to one field if values are made equal.
- [ ] Copy from previous year works and only shows for empty years.
- [ ] Totals and the over income warning update as you type and save.
- [ ] Vitest: collapsed row display (same vs varies), totals math, optimistic rollback.

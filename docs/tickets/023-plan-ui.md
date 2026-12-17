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

## Out of scope

Bulk paste, percentages, charts.

## Acceptance criteria

- [ ] Setting up a full plan for 2027 from scratch takes a few minutes on the phone.
- [ ] Vary by month works and collapses back to one field if values are made equal.
- [ ] Copy from previous year works and only shows for empty years.
- [ ] Totals and the over income warning update as you type and save.
- [ ] Vitest: collapsed row display (same vs varies), totals math, optimistic rollback.

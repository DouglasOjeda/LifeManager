# 026: Recurring expenses API

**Depends on:** 024
**Phase:** Budget

## Goal

Rules for repeating expenses (rent, subscriptions, insurance). Each period the app either adds the expense automatically or holds it for a one tap confirm.

## Context

`docs/DESIGN.md` screen "8. Recurring" and the Concepts table.

## Data model

Migration `00007_budget_recurring.sql`:

```sql
-- +goose Up
CREATE TYPE recurring_cadence AS ENUM ('monthly', 'yearly');
CREATE TYPE recurring_mode AS ENUM ('auto', 'confirm');
CREATE TYPE occurrence_status AS ENUM ('pending', 'confirmed', 'skipped');

CREATE TABLE recurring_rules (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id  UUID NOT NULL REFERENCES households(id),
  name          TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),  -- becomes the description
  amount_cents  BIGINT NOT NULL CHECK (amount_cents > 0),            -- positive; sign from category kind
  category_id   UUID NOT NULL REFERENCES categories(id),
  account_id    UUID NOT NULL REFERENCES financial_accounts(id),
  cadence       recurring_cadence NOT NULL,
  day_of_month  SMALLINT NOT NULL CHECK (day_of_month BETWEEN 1 AND 31),
  month_of_year SMALLINT CHECK (month_of_year BETWEEN 1 AND 12),     -- required when yearly
  mode          recurring_mode NOT NULL DEFAULT 'confirm',
  starts_on     DATE NOT NULL,
  ends_on       DATE,
  paused_at     TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK ((cadence = 'yearly') = (month_of_year IS NOT NULL))
);

CREATE TABLE recurring_occurrences (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id   UUID NOT NULL REFERENCES households(id),
  rule_id        UUID NOT NULL REFERENCES recurring_rules(id) ON DELETE CASCADE,
  due_on         DATE NOT NULL,
  status         occurrence_status NOT NULL,
  transaction_id UUID REFERENCES transactions(id) ON DELETE SET NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at    TIMESTAMPTZ,
  UNIQUE (rule_id, due_on)
);
CREATE INDEX recurring_occurrences_pending_idx ON recurring_occurrences(household_id, status) WHERE status = 'pending';

ALTER TABLE transactions ADD CONSTRAINT transactions_recurring_occurrence_fk
  FOREIGN KEY (recurring_occurrence_id) REFERENCES recurring_occurrences(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE transactions DROP CONSTRAINT transactions_recurring_occurrence_fk;
DROP TABLE recurring_occurrences;
DROP TABLE recurring_rules;
DROP TYPE occurrence_status;
DROP TYPE recurring_mode;
DROP TYPE recurring_cadence;
```

## Generation

`service.GenerateDue(ctx, householdID, today)`:
1. For each active rule (not paused, `starts_on <= today`, `ends_on` null or `>= due date`), compute every due date from `max(starts_on, last occurrence + 1 day)` through `today`. Day 31 in a 30 day month (or Feb) clamps to the last day of that month.
2. Insert an occurrence for each with `ON CONFLICT (rule_id, due_on) DO NOTHING`, so running it twice (or concurrently) never duplicates.
3. `auto` mode: in the same transaction, create the transaction (`occurred_on = due_on`, description = rule name) and mark the occurrence `confirmed` with its `transaction_id`.
4. `confirm` mode: leave it `pending`.
5. Cap catch up at 24 occurrences per rule per run (protects against a rule with a start date years ago).

Called from: the hourly background job (run for every household), and at the start of the month overview handler (cheap; makes the screen correct even if the job has not run yet). Pure date math lives in `schedule.go` with heavy unit tests.

## Endpoints (`/api/v1/budget/recurring`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| GET | `/` | any | Rules with `next_due_on` computed |
| POST | `/` | write | Create rule. Same category/account validation as 020. |
| PATCH | `/{id}` | write | Any field. Changes apply to future occurrences only. |
| POST | `/{id}/pause` / `/{id}/resume` | write | |
| DELETE | `/{id}` | write | Deletes rule and pending occurrences; created transactions stay (their link becomes null). |
| GET | `/pending` | any | Pending occurrences with rule info, oldest first |
| POST | `/occurrences/{id}/confirm` | write | Optional body `{"amount_cents", "occurred_on", "account_id"}` to adjust. Creates the transaction, marks confirmed. 409 if not pending. |
| POST | `/occurrences/{id}/skip` | write | Marks skipped. |

## Other changes

- Month overview (024): fill `pending_recurring_count` (pending occurrences due on or before the end of that month).
- Transaction detail (020): fill `recurring: {"rule_id","name"}` via the occurrence.

## Notes from earlier tickets

- From 020, composite foreign keys (ARCHITECTURE.md "Data rules"): `recurring_rules.category_id` and `account_id` should be `FOREIGN KEY (household_id, category_id) REFERENCES categories(household_id, id)` and the same against `financial_accounts(household_id, id)` (both have the unique key now), and no `ON DELETE CASCADE` on `household_id`. For `transactions.recurring_occurrence_id`, a composite key needs `UNIQUE (household_id, id)` on `recurring_occurrences` and must use `ON DELETE SET NULL (recurring_occurrence_id)` (Postgres 15+ column list), or a plain `SET NULL` would also try to null `household_id`.
- From 020, transactions code to extend: the column `transactions.recurring_occurrence_id` exists with no FK. `CreateTransaction` does not set it, so add it as a `sqlc.narg` (or a separate insert query) for occurrences. `Transaction.Recurring` (`*RecurringRef{rule_id, name}`) is always `nil` today: add a `LEFT JOIN recurring_occurrences ... LEFT JOIN recurring_rules ...` to both `GetTransaction` and `ListTransactions`, keeping the two column lists identical (the list rows are converted to `GetTransactionRow`). `created_by` is nullable, so entries the app adds itself can leave it NULL.
- From the 020 review, transactions: `transactions.Service.Update` reads the row, checks it, then writes, without a database transaction. Two edits at once could lose one, which is fine for two people. Confirming an occurrence is different: creating the transaction and marking the occurrence `confirmed` must happen in one `pgx.BeginFunc`, or a crash halfway leaves a pending occurrence that already has its expense. If the service needs to work inside a tx, give it a constructor that takes `*store.Queries` built from the tx (`store.New(tx)`), the way `SeedDefaults` does.
- From 024, `pending_recurring_count` is set to 0 in `overview.Service.Month` (`api/internal/modules/budget/overview/service.go`). Fill it with one count query filtered by `household_id` (pending occurrences due on or before the end of the month, or whatever the rule ends up being), run alongside the overview's other queries. `overview` and `recurring` are packages of the same budget module, but keep the count in SQL rather than having `overview` call the recurring service.
- From 020, validation to reuse: `transactions.Service.check` holds the category/account rules (subcategory only, same household, active on create). Rules need the same; consider exporting a small helper rather than copying it.
- From the 025 review: "All Transportation expenses (N)" on the parent screen adds up the monthly subcategories' `count`, but the list it opens (`GET /budget/transactions?parent_id=`) also returns yearly items under that parent, like car insurance. In a month one is paid, the list's total and rows disagree with the parent screen's total and count. Since this ticket touches `overview.Service.Month` anyway (`pending_recurring_count`), fix it in the API: either add `count` to `YearlyItem` so the screen can add it in and label it, or give the transactions list a filter that leaves yearly subcategories out (for example `plan_period=monthly`) and use it for the "All" list in `web/src/modules/budget/overview/ExpenseListPage.tsx` (`ParentExpensesPage`). Pick one so the parent screen, the "All" list and the month total agree, and add a test with a yearly item paid in the month.

## Out of scope

Weekly/biweekly cadence (paychecks every two weeks are a good iteration 2 add), notifications.

## Tests (required)

- Schedule math: monthly on the 31st through Feb (leap and non leap), yearly on Feb 29, start mid month, end date, catch up cap.
- Generating twice creates nothing new. Auto creates confirmed + transaction; confirm creates pending only.
- Confirm with adjusted amount; confirm twice → 409; skip.
- Deleting a rule keeps its transactions.
- Overview pending count; detail shows recurring info.
- Cross household and viewer checks on every endpoint.

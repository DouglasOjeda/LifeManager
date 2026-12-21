-- Recurring rules and their occurrences. Every query filters by
-- household_id, which comes from the session (or, for the background job,
-- from ListHouseholdsWithActiveRules). Joins match on household_id too.

-- name: GetRecurringRule :one
-- The rule with its subcategory, parent and account. ListRecurringRules and
-- GetRecurringRuleForUpdate select the same columns in the same order, so
-- their rows convert to this row type.
SELECT r.id, r.name, r.amount_cents, r.cadence, r.day_of_month, r.month_of_year, r.mode,
       r.starts_on, r.ends_on, r.paused_at, r.schedule_from, r.created_at, r.updated_at,
       c.id AS category_id, c.name AS category_name, c.kind AS category_kind,
       p.id AS parent_id, p.name AS parent_name,
       a.id AS account_id, a.name AS account_name, a.type AS account_type
FROM recurring_rules r
JOIN categories c ON c.household_id = r.household_id AND c.id = r.category_id
JOIN categories p ON p.household_id = c.household_id AND p.id = c.parent_id
JOIN financial_accounts a ON a.household_id = r.household_id AND a.id = r.account_id
WHERE r.id = sqlc.arg(id) AND r.household_id = sqlc.arg(household_id);

-- name: GetRecurringRuleForUpdate :one
-- GetRecurringRule that also locks the rule until the transaction ends, so
-- generating its occurrences runs one at a time with pause, resume, edits
-- and delete.
SELECT r.id, r.name, r.amount_cents, r.cadence, r.day_of_month, r.month_of_year, r.mode,
       r.starts_on, r.ends_on, r.paused_at, r.schedule_from, r.created_at, r.updated_at,
       c.id AS category_id, c.name AS category_name, c.kind AS category_kind,
       p.id AS parent_id, p.name AS parent_name,
       a.id AS account_id, a.name AS account_name, a.type AS account_type
FROM recurring_rules r
JOIN categories c ON c.household_id = r.household_id AND c.id = r.category_id
JOIN categories p ON p.household_id = c.household_id AND p.id = c.parent_id
JOIN financial_accounts a ON a.household_id = r.household_id AND a.id = r.account_id
WHERE r.id = sqlc.arg(id) AND r.household_id = sqlc.arg(household_id)
FOR UPDATE OF r;

-- name: ListRecurringRules :many
SELECT r.id, r.name, r.amount_cents, r.cadence, r.day_of_month, r.month_of_year, r.mode,
       r.starts_on, r.ends_on, r.paused_at, r.schedule_from, r.created_at, r.updated_at,
       c.id AS category_id, c.name AS category_name, c.kind AS category_kind,
       p.id AS parent_id, p.name AS parent_name,
       a.id AS account_id, a.name AS account_name, a.type AS account_type
FROM recurring_rules r
JOIN categories c ON c.household_id = r.household_id AND c.id = r.category_id
JOIN categories p ON p.household_id = c.household_id AND p.id = c.parent_id
JOIN financial_accounts a ON a.household_id = r.household_id AND a.id = r.account_id
WHERE r.household_id = sqlc.arg(household_id)
ORDER BY lower(r.name), r.id;

-- name: CreateRecurringRule :one
INSERT INTO recurring_rules (
  household_id, name, amount_cents, category_id, account_id,
  cadence, day_of_month, month_of_year, mode, starts_on, ends_on
) VALUES (
  sqlc.arg(household_id), sqlc.arg(name), sqlc.arg(amount_cents), sqlc.arg(category_id), sqlc.arg(account_id),
  sqlc.arg(cadence), sqlc.arg(day_of_month), sqlc.narg(month_of_year), sqlc.arg(mode), sqlc.arg(starts_on), sqlc.narg(ends_on)
)
RETURNING id;

-- name: UpdateRecurringRule :execrows
-- The service merges the PATCH with the current rule and sends every field.
UPDATE recurring_rules
SET name          = sqlc.arg(name),
    amount_cents  = sqlc.arg(amount_cents),
    category_id   = sqlc.arg(category_id),
    account_id    = sqlc.arg(account_id),
    cadence       = sqlc.arg(cadence),
    day_of_month  = sqlc.arg(day_of_month),
    month_of_year = sqlc.narg(month_of_year),
    mode          = sqlc.arg(mode),
    starts_on     = sqlc.arg(starts_on),
    ends_on       = sqlc.narg(ends_on),
    schedule_from = sqlc.narg(schedule_from),
    updated_at    = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: SetRecurringRulePaused :execrows
-- Pausing keeps the first pause time when the rule is already paused.
UPDATE recurring_rules
SET paused_at  = CASE WHEN sqlc.arg(paused)::boolean THEN COALESCE(paused_at, now()) END,
    updated_at = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: DeleteRecurringRule :execrows
-- Its occurrences go with it (ON DELETE CASCADE); the transactions they
-- created stay, with recurring_occurrence_id set to NULL.
DELETE FROM recurring_rules
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: ListRuleIDsToGenerate :many
-- Rules that may have occurrences due by today.
SELECT id FROM recurring_rules
WHERE household_id = sqlc.arg(household_id)
  AND paused_at IS NULL
  AND starts_on <= sqlc.arg(today)::date
ORDER BY id;

-- name: ListHouseholdsWithActiveRules :many
-- For the background job only: every household that has a rule not paused.
SELECT DISTINCT household_id FROM recurring_rules
WHERE paused_at IS NULL;

-- name: LastOccurrenceDue :many
-- The latest due date of one rule. :many so a rule with no occurrences
-- gets an empty list rather than an error.
SELECT due_on FROM recurring_occurrences
WHERE household_id = sqlc.arg(household_id) AND rule_id = sqlc.arg(rule_id)
ORDER BY due_on DESC
LIMIT 1;

-- name: LastOccurrenceDueByRule :many
-- The latest due date of every rule in the household that has one.
SELECT DISTINCT ON (rule_id) rule_id, due_on
FROM recurring_occurrences
WHERE household_id = sqlc.arg(household_id)
ORDER BY rule_id, due_on DESC;

-- name: InsertOccurrence :one
-- Returns no row when the rule already has an occurrence on that date, so
-- generating twice, or at the same time, never makes two.
INSERT INTO recurring_occurrences (household_id, rule_id, due_on, status, resolved_at)
VALUES (
  sqlc.arg(household_id), sqlc.arg(rule_id), sqlc.arg(due_on), sqlc.arg(status),
  CASE WHEN sqlc.arg(status)::occurrence_status = 'pending' THEN NULL ELSE now() END
)
ON CONFLICT (rule_id, due_on) DO NOTHING
RETURNING id;

-- name: ResolvePendingOccurrence :one
-- Confirms or skips an occurrence that is still pending. No row means it is
-- not in the household or no longer pending; GetOccurrenceStatus tells
-- which. The row lock makes a second confirm at the same time wait, then
-- find it no longer pending.
UPDATE recurring_occurrences
SET status      = sqlc.arg(status),
    resolved_at = now(),
    updated_at  = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id) AND status = 'pending'
RETURNING rule_id, due_on;

-- name: SetOccurrenceTransaction :execrows
-- Marks an occurrence confirmed with the transaction made for it.
UPDATE recurring_occurrences
SET status         = 'confirmed',
    transaction_id = sqlc.arg(transaction_id),
    resolved_at    = COALESCE(resolved_at, now()),
    updated_at     = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: GetOccurrenceStatus :one
SELECT status FROM recurring_occurrences
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: ListPendingOccurrences :many
-- Oldest first, with what confirming would add (the rule as it is now).
SELECT o.id, o.due_on,
       r.id AS rule_id, r.name AS rule_name, r.amount_cents,
       c.id AS category_id, c.name AS category_name, c.kind AS category_kind,
       p.id AS parent_id, p.name AS parent_name,
       a.id AS account_id, a.name AS account_name, a.type AS account_type
FROM recurring_occurrences o
JOIN recurring_rules r ON r.household_id = o.household_id AND r.id = o.rule_id
JOIN categories c ON c.household_id = r.household_id AND c.id = r.category_id
JOIN categories p ON p.household_id = c.household_id AND p.id = c.parent_id
JOIN financial_accounts a ON a.household_id = r.household_id AND a.id = r.account_id
WHERE o.household_id = sqlc.arg(household_id) AND o.status = 'pending'
ORDER BY o.due_on, lower(r.name), o.id;

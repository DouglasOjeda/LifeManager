-- Every query here filters by household_id, which comes from the session.
-- Joins to categories and accounts match on household_id too, so a row can
-- never pick up another household's names.

-- name: GetTransaction :one
-- The detail shape: the entry with its subcategory, parent and account
-- names, and the recurring rule it came from (NULL when none, or when the
-- rule was deleted). ListTransactions selects the same columns in the same
-- order, so its rows convert to this row type.
SELECT t.id, t.occurred_on, t.amount_cents, t.description, t.notes, t.original_cents, t.created_at,
       c.id AS category_id, c.name AS category_name, c.kind AS category_kind,
       p.id AS parent_id, p.name AS parent_name,
       a.id AS account_id, a.name AS account_name, a.type AS account_type,
       r.id AS recurring_rule_id, r.name AS recurring_rule_name
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
JOIN categories p ON p.household_id = c.household_id AND p.id = c.parent_id
JOIN financial_accounts a ON a.household_id = t.household_id AND a.id = t.account_id
LEFT JOIN recurring_occurrences o ON o.household_id = t.household_id AND o.id = t.recurring_occurrence_id
LEFT JOIN recurring_rules r ON r.household_id = o.household_id AND r.id = o.rule_id
WHERE t.id = sqlc.arg(id) AND t.household_id = sqlc.arg(household_id);

-- name: ListTransactions :many
-- Newest first. Every filter is optional (NULL skips it). The cursor is the
-- last row of the previous page; the row comparison works because all
-- three sort keys go the same direction. The service asks for one row more
-- than the page size to know whether there is another page.
SELECT t.id, t.occurred_on, t.amount_cents, t.description, t.notes, t.original_cents, t.created_at,
       c.id AS category_id, c.name AS category_name, c.kind AS category_kind,
       p.id AS parent_id, p.name AS parent_name,
       a.id AS account_id, a.name AS account_name, a.type AS account_type,
       r.id AS recurring_rule_id, r.name AS recurring_rule_name
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
JOIN categories p ON p.household_id = c.household_id AND p.id = c.parent_id
JOIN financial_accounts a ON a.household_id = t.household_id AND a.id = t.account_id
LEFT JOIN recurring_occurrences o ON o.household_id = t.household_id AND o.id = t.recurring_occurrence_id
LEFT JOIN recurring_rules r ON r.household_id = o.household_id AND r.id = o.rule_id
WHERE t.household_id = sqlc.arg(household_id)
  AND (sqlc.narg(from_date)::date IS NULL OR t.occurred_on >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL OR t.occurred_on <= sqlc.narg(to_date)::date)
  AND (sqlc.narg(category_id)::uuid IS NULL OR t.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(parent_id)::uuid IS NULL OR c.parent_id = sqlc.narg(parent_id)::uuid)
  AND (sqlc.narg(account_id)::uuid IS NULL OR t.account_id = sqlc.narg(account_id)::uuid)
  AND (sqlc.narg(kind)::category_kind IS NULL OR c.kind = sqlc.narg(kind)::category_kind)
  AND (sqlc.narg(plan_period)::plan_period IS NULL OR c.plan_period = sqlc.narg(plan_period)::plan_period)
  AND (NOT sqlc.arg(discounted_only)::boolean OR t.original_cents IS NOT NULL)
  AND (sqlc.narg(cursor_occurred_on)::date IS NULL
       OR (t.occurred_on, t.created_at, t.id)
          < (sqlc.narg(cursor_occurred_on)::date, sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY t.occurred_on DESC, t.created_at DESC, t.id DESC
LIMIT sqlc.arg(row_limit);

-- name: SumTransactions :one
-- Totals for the same filters as ListTransactions, without the cursor.
-- total_display_cents counts expenses as positive spending, with refunds
-- taking away from it, and income as positive income. It only means
-- something when the filter is one kind (a category or parent filter
-- always is). total_discount_cents adds up original minus paid; only non
-- refund expenses have an original price, and their amount is negative.
SELECT COALESCE(SUM(CASE WHEN c.kind = 'expense' THEN -t.amount_cents ELSE t.amount_cents END), 0)::bigint AS total_display_cents,
       COALESCE(SUM(t.original_cents + t.amount_cents) FILTER (WHERE t.original_cents IS NOT NULL), 0)::bigint AS total_discount_cents
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
WHERE t.household_id = sqlc.arg(household_id)
  AND (sqlc.narg(from_date)::date IS NULL OR t.occurred_on >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL OR t.occurred_on <= sqlc.narg(to_date)::date)
  AND (sqlc.narg(category_id)::uuid IS NULL OR t.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(parent_id)::uuid IS NULL OR c.parent_id = sqlc.narg(parent_id)::uuid)
  AND (sqlc.narg(account_id)::uuid IS NULL OR t.account_id = sqlc.narg(account_id)::uuid)
  AND (sqlc.narg(kind)::category_kind IS NULL OR c.kind = sqlc.narg(kind)::category_kind)
  AND (sqlc.narg(plan_period)::plan_period IS NULL OR c.plan_period = sqlc.narg(plan_period)::plan_period)
  AND (NOT sqlc.arg(discounted_only)::boolean OR t.original_cents IS NOT NULL);

-- name: CreateTransaction :one
-- recurring_occurrence_id is set only for entries a recurring rule adds;
-- created_by is NULL when the app adds one itself (an auto rule).
INSERT INTO transactions (
  household_id, occurred_on, amount_cents, category_id, account_id,
  description, notes, original_cents, created_by, recurring_occurrence_id
) VALUES (
  sqlc.arg(household_id), sqlc.arg(occurred_on), sqlc.arg(amount_cents), sqlc.arg(category_id), sqlc.arg(account_id),
  sqlc.arg(description), sqlc.arg(notes), sqlc.narg(original_cents), sqlc.arg(created_by), sqlc.narg(recurring_occurrence_id)
)
RETURNING id;

-- name: UpdateTransaction :execrows
-- The service merges the PATCH with the current row and sends every field.
UPDATE transactions
SET occurred_on    = sqlc.arg(occurred_on),
    amount_cents   = sqlc.arg(amount_cents),
    category_id    = sqlc.arg(category_id),
    account_id     = sqlc.arg(account_id),
    description    = sqlc.arg(description),
    notes          = sqlc.arg(notes),
    original_cents = sqlc.narg(original_cents),
    updated_at     = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: DeleteTransaction :execrows
DELETE FROM transactions
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: TopCategories :many
-- Quick add chips: the active subcategories of one kind used most between
-- since and today, ties broken by the most recently entered.
SELECT t.category_id
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
WHERE t.household_id = sqlc.arg(household_id)
  AND c.kind = sqlc.arg(kind)
  AND c.archived_at IS NULL
  AND t.occurred_on BETWEEN sqlc.arg(since)::date AND sqlc.arg(today)::date
GROUP BY t.category_id
ORDER BY count(*) DESC, max(t.created_at) DESC, t.category_id
LIMIT sqlc.arg(row_limit);

-- name: FirstSubcategoryByParentSlug :many
-- The first active subcategory (by display order) under each of the given
-- parents. Quick add uses these when there is not enough history.
SELECT DISTINCT ON (p.slug) p.slug::text AS parent_slug, c.id
FROM categories c
JOIN categories p ON p.household_id = c.household_id AND p.id = c.parent_id
WHERE c.household_id = sqlc.arg(household_id)
  AND p.slug = ANY(sqlc.arg(slugs)::text[])
  AND c.archived_at IS NULL
ORDER BY p.slug, c.sort_order, lower(c.name), c.id;

-- name: LastAccountByCategory :many
-- For each active subcategory of one kind, the account of its latest entry,
-- counting only accounts that are still active (an archived one cannot be
-- picked in quick add).
SELECT DISTINCT ON (t.category_id) t.category_id, t.account_id
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
JOIN financial_accounts a ON a.household_id = t.household_id AND a.id = t.account_id
WHERE t.household_id = sqlc.arg(household_id)
  AND c.kind = sqlc.arg(kind)
  AND c.archived_at IS NULL
  AND a.archived_at IS NULL
ORDER BY t.category_id, t.occurred_on DESC, t.created_at DESC, t.id DESC;

-- name: LastAccount :many
-- The active account of the latest entry of one kind. :many so an empty
-- household gets an empty list rather than an error.
SELECT t.account_id
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
JOIN financial_accounts a ON a.household_id = t.household_id AND a.id = t.account_id
WHERE t.household_id = sqlc.arg(household_id)
  AND c.kind = sqlc.arg(kind)
  AND a.archived_at IS NULL
ORDER BY t.occurred_on DESC, t.created_at DESC, t.id DESC
LIMIT 1;

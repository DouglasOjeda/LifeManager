-- Aggregates for the month (and later year) overview. Every query here
-- filters by household_id, which comes from the session. The sums use the
-- same expressions as SumTransactions in transactions.sql, so the month
-- screen and the expense list totals always agree.

-- name: CategoryActuals :many
-- One row per subcategory with entries from from_date to to_date. Expense
-- actuals count spending as positive, with refunds taking away from it (it
-- can go below zero); income actuals are the income. discount_cents adds up
-- original minus paid; only non refund expenses have an original price,
-- and their amount is negative.
SELECT t.category_id,
       SUM(CASE WHEN c.kind = 'expense' THEN -t.amount_cents ELSE t.amount_cents END)::bigint AS actual_cents,
       count(*) AS entry_count,
       COALESCE(SUM(t.original_cents + t.amount_cents) FILTER (WHERE t.original_cents IS NOT NULL), 0)::bigint AS discount_cents,
       count(*) FILTER (WHERE t.original_cents IS NOT NULL) AS discount_count
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
WHERE t.household_id = sqlc.arg(household_id)
  AND t.occurred_on BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
GROUP BY t.category_id;

-- name: CategoryMonthActuals :many
-- The year view's sibling of CategoryActuals: one row per subcategory and
-- month with entries from year_start to year_end, month 1 to 12 (a row
-- means entries that month). The sums are the same expressions, so every
-- month matches the month screen.
SELECT t.category_id,
       EXTRACT(MONTH FROM t.occurred_on)::int AS month,
       SUM(CASE WHEN c.kind = 'expense' THEN -t.amount_cents ELSE t.amount_cents END)::bigint AS actual_cents,
       COALESCE(SUM(t.original_cents + t.amount_cents) FILTER (WHERE t.original_cents IS NOT NULL), 0)::bigint AS discount_cents
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
WHERE t.household_id = sqlc.arg(household_id)
  AND t.occurred_on BETWEEN sqlc.arg(year_start)::date AND sqlc.arg(year_end)::date
GROUP BY t.category_id, EXTRACT(MONTH FROM t.occurred_on);

-- name: YearlyItemActuals :many
-- One row per yearly expense subcategory with entries from year_start to
-- year_end (a row means activity this year). year_to_date_cents counts only
-- entries up to through_date.
SELECT t.category_id,
       COALESCE(SUM(-t.amount_cents) FILTER (WHERE t.occurred_on <= sqlc.arg(through_date)::date), 0)::bigint AS year_to_date_cents
FROM transactions t
JOIN categories c ON c.household_id = t.household_id AND c.id = t.category_id
WHERE t.household_id = sqlc.arg(household_id)
  AND c.kind = 'expense'
  AND c.plan_period = 'yearly'
  AND t.occurred_on BETWEEN sqlc.arg(year_start)::date AND sqlc.arg(year_end)::date
GROUP BY t.category_id;

-- name: CountPendingOccurrences :one
-- Recurring occurrences waiting for a confirm that are due on or before
-- through (the month's last day).
SELECT count(*) FROM recurring_occurrences
WHERE household_id = sqlc.arg(household_id)
  AND status = 'pending'
  AND due_on <= sqlc.arg(through)::date;

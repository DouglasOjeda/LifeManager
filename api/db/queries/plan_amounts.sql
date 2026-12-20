-- Every query here filters by household_id, which comes from the session.
--
-- A row "counts" when its shape matches the subcategory's current
-- plan_period: month 1 to 12 for monthly, month NULL for yearly. Rows of
-- the other shape are left from a period switch and are ignored.

-- name: ListPlanAmounts :many
-- Every row of the year, of either shape. The service keeps the ones that
-- count, since it already has each subcategory's plan_period.
SELECT category_id, month, planned_cents
FROM plan_amounts
WHERE household_id = sqlc.arg(household_id) AND year = sqlc.arg(year);

-- name: DeletePlanAmountsForCategory :exec
-- Both shapes, so a PUT also clears rows left from a period switch.
DELETE FROM plan_amounts
WHERE household_id = sqlc.arg(household_id)
  AND year = sqlc.arg(year)
  AND category_id = sqlc.arg(category_id);

-- name: InsertPlanAmount :exec
INSERT INTO plan_amounts (household_id, year, category_id, month, planned_cents)
VALUES (sqlc.arg(household_id), sqlc.arg(year), sqlc.arg(category_id), sqlc.narg(month), sqlc.arg(planned_cents));

-- name: ListPlanYears :many
-- Years with at least one row that counts, oldest first.
SELECT DISTINCT p.year
FROM plan_amounts p
JOIN categories c ON c.household_id = p.household_id AND c.id = p.category_id
WHERE p.household_id = sqlc.arg(household_id)
  AND (p.month IS NULL) = (c.plan_period = 'yearly')
ORDER BY p.year;

-- name: PlanYearHasAmounts :one
-- Whether the year has a row that counts: the same test as ListPlanYears,
-- so the copy conflict agrees with the year picker.
SELECT EXISTS (
  SELECT 1
  FROM plan_amounts p
  JOIN categories c ON c.household_id = p.household_id AND c.id = p.category_id
  WHERE p.household_id = sqlc.arg(household_id)
    AND p.year = sqlc.arg(year)
    AND (p.month IS NULL) = (c.plan_period = 'yearly')
);

-- name: DeletePlanYear :exec
DELETE FROM plan_amounts
WHERE household_id = sqlc.arg(household_id) AND year = sqlc.arg(year);

-- name: CopyPlanYear :execrows
-- Copies the rows of from_year that count into to_year, skipping archived
-- subcategories. The target must have no clashing rows (the service empties
-- or checks it first, in the same transaction).
INSERT INTO plan_amounts (household_id, year, category_id, month, planned_cents)
SELECT p.household_id, sqlc.arg(to_year), p.category_id, p.month, p.planned_cents
FROM plan_amounts p
JOIN categories c ON c.household_id = p.household_id AND c.id = p.category_id
WHERE p.household_id = sqlc.arg(household_id)
  AND p.year = sqlc.arg(from_year)
  AND c.archived_at IS NULL
  AND (p.month IS NULL) = (c.plan_period = 'yearly');

-- Every query here filters by household_id, which comes from the session.

-- name: ListFinancialAccounts :many
SELECT * FROM financial_accounts
WHERE household_id = sqlc.arg(household_id)
  AND (sqlc.arg(include_archived)::boolean OR archived_at IS NULL)
ORDER BY sort_order, lower(name), id;

-- name: GetFinancialAccount :one
SELECT * FROM financial_accounts
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: CreateFinancialAccount :one
INSERT INTO financial_accounts (household_id, name, type, last4)
VALUES (sqlc.arg(household_id), sqlc.arg(name), sqlc.arg(type), sqlc.narg(last4))
RETURNING *;

-- name: UpdateFinancialAccount :one
-- A NULL argument keeps the current value. last4 cannot be cleared through
-- COALESCE, so clear_last4 does that.
UPDATE financial_accounts
SET name       = COALESCE(sqlc.narg(name), name),
    type       = COALESCE(sqlc.narg(type), type),
    last4      = CASE WHEN sqlc.arg(clear_last4)::boolean THEN NULL
                      ELSE COALESCE(sqlc.narg(last4), last4) END,
    sort_order = COALESCE(sqlc.narg(sort_order), sort_order),
    updated_at = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id)
RETURNING *;

-- name: ArchiveFinancialAccount :one
-- Archiving an archived account keeps its first archived_at.
UPDATE financial_accounts
SET archived_at = COALESCE(archived_at, now()),
    updated_at  = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id)
RETURNING *;

-- name: UnarchiveFinancialAccount :one
UPDATE financial_accounts
SET archived_at = NULL,
    updated_at  = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id)
RETURNING *;

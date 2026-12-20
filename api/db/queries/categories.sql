-- Every query here filters by household_id, which comes from the session.

-- name: ListCategories :many
-- Parents first, then subcategories grouped by parent, each in display
-- order. The service builds the tree from this one flat list. Parents are
-- never archived, so include_archived only affects subcategories.
SELECT * FROM categories
WHERE household_id = sqlc.arg(household_id)
  AND (sqlc.arg(include_archived)::boolean OR archived_at IS NULL)
ORDER BY parent_id NULLS FIRST, sort_order, lower(name), id;

-- name: GetCategory :one
SELECT * FROM categories
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id);

-- name: GetCategoryForUpdate :one
-- GetCategory that also locks the row until the transaction ends, so writes
-- that depend on the category (a plan PUT) run one at a time and see its
-- current plan_period.
SELECT * FROM categories
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id)
FOR UPDATE;

-- name: LockSubcategories :exec
-- Locks every subcategory of the household until the transaction ends. A
-- plan copy takes it first, so it waits for saves (GetCategoryForUpdate)
-- and other copies, and they wait for it. Rows lock in id order, so two
-- copies cannot deadlock.
SELECT id FROM categories
WHERE household_id = sqlc.arg(household_id) AND parent_id IS NOT NULL
ORDER BY id
FOR UPDATE;

-- name: CountParentCategories :one
SELECT count(*) FROM categories
WHERE household_id = sqlc.arg(household_id) AND parent_id IS NULL;

-- name: CreateParentCategory :one
-- Only SeedDefaults calls this. The API never creates a parent.
INSERT INTO categories (household_id, slug, name, kind, sort_order)
VALUES (sqlc.arg(household_id), sqlc.arg(slug)::text, sqlc.arg(name), sqlc.arg(kind), sqlc.arg(sort_order))
RETURNING *;

-- name: CreateSubcategory :one
-- A new subcategory goes after its parent's other subcategories (archived
-- ones included, so unarchiving one does not make two share a place).
INSERT INTO categories (household_id, parent_id, name, kind, plan_period, sort_order)
VALUES (
  sqlc.arg(household_id), sqlc.arg(parent_id)::uuid, sqlc.arg(name), sqlc.arg(kind), sqlc.arg(plan_period),
  (SELECT LEAST(COALESCE(max(c.sort_order), -1)::bigint + 1, 2147483647)::int
   FROM categories c
   WHERE c.household_id = sqlc.arg(household_id) AND c.parent_id = sqlc.arg(parent_id)::uuid)
)
RETURNING *;

-- name: UpdateCategory :one
-- A NULL argument keeps the current value. The service decides which
-- fields a parent or a subcategory may change.
UPDATE categories
SET name        = COALESCE(sqlc.narg(name), name),
    parent_id   = COALESCE(sqlc.narg(parent_id), parent_id),
    plan_period = COALESCE(sqlc.narg(plan_period), plan_period),
    sort_order  = COALESCE(sqlc.narg(sort_order), sort_order),
    updated_at  = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id)
RETURNING *;

-- name: ArchiveSubcategory :one
-- Subcategories only: a parent never matches. Archiving an archived
-- subcategory keeps its first archived_at.
UPDATE categories
SET archived_at = COALESCE(archived_at, now()),
    updated_at  = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id) AND parent_id IS NOT NULL
RETURNING *;

-- name: UnarchiveSubcategory :one
UPDATE categories
SET archived_at = NULL,
    updated_at  = now()
WHERE id = sqlc.arg(id) AND household_id = sqlc.arg(household_id) AND parent_id IS NOT NULL
RETURNING *;

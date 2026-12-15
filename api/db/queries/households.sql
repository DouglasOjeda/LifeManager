-- name: CreateHousehold :one
INSERT INTO households (name)
VALUES ($1)
RETURNING *;

-- name: AddHouseholdMember :one
INSERT INTO household_members (household_id, user_id, role)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetMembership :one
-- Read on every request so a role change takes effect right away.
SELECT role FROM household_members
WHERE user_id = $1 AND household_id = $2;

-- name: ListMembershipsForUser :many
-- Oldest first. In iteration 1 the session uses the first row.
SELECT hm.household_id, h.name AS household_name, hm.role, hm.created_at
FROM household_members hm
JOIN households h ON h.id = hm.household_id
WHERE hm.user_id = $1
ORDER BY hm.created_at, hm.household_id;

-- name: ListHouseholdMembers :many
SELECT hm.user_id, u.email, u.display_name, hm.role, u.disabled_at, hm.created_at
FROM household_members hm
JOIN users u ON u.id = hm.user_id
WHERE hm.household_id = $1
ORDER BY hm.created_at, hm.user_id;

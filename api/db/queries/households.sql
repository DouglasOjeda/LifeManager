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

-- name: GetHousehold :one
SELECT * FROM households
WHERE id = $1;

-- name: LockHouseholdOwners :many
-- Locks every owner row of the household until the transaction ends, so two
-- concurrent demotions cannot both see a second owner and leave none.
-- Postgres does not allow FOR UPDATE with count(*), so callers count rows.
SELECT user_id FROM household_members
WHERE household_id = $1 AND role = 'owner'
FOR UPDATE;

-- name: UpdateMemberRole :execrows
UPDATE household_members
SET role = $3
WHERE household_id = $1 AND user_id = $2;

-- name: ListAllUsersWithMemberships :many
-- Admin only (lmctl list-users): every user across every household. A user
-- with no membership still shows, with NULL household columns.
SELECT
  u.id AS user_id,
  u.email,
  u.display_name,
  u.disabled_at,
  h.id AS household_id,
  h.name AS household_name,
  hm.role
FROM users u
LEFT JOIN household_members hm ON hm.user_id = u.id
LEFT JOIN households h ON h.id = hm.household_id
ORDER BY h.name NULLS LAST, h.id, u.email;

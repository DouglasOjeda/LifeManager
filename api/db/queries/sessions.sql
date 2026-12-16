-- name: CreateSession :one
INSERT INTO sessions (token_hash, user_id, household_id, expires_at, user_agent, ip)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetSessionByTokenHash :one
-- token_hash is sha256 of the cookie token; the raw token is never stored.
-- Expired sessions and disabled users never come back from this query, so
-- callers cannot forget to check either.
SELECT
  s.id,
  s.user_id,
  s.household_id,
  s.expires_at,
  s.last_seen_at,
  s.created_at,
  u.email,
  u.display_name,
  h.name AS household_name
FROM sessions s
JOIN users u ON u.id = s.user_id
JOIN households h ON h.id = s.household_id
WHERE s.token_hash = $1
  AND s.expires_at > now()
  AND u.disabled_at IS NULL;

-- name: TouchSession :exec
UPDATE sessions
SET last_seen_at = $2, expires_at = $3
WHERE id = $1;

-- name: DeleteSession :exec
DELETE FROM sessions
WHERE id = $1;

-- name: DeleteSessionsForUser :exec
DELETE FROM sessions
WHERE user_id = $1;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions
WHERE expires_at <= now();

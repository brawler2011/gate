-- name: CreateSession :exec
INSERT INTO sessions (id, user_id, expires_at, created_at)
VALUES (@id::uuid, @user_id::uuid, @expires_at::timestamptz, NOW());

-- name: GetSession :one
SELECT sqlc.embed(s), sqlc.embed(u)
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.id = @id::uuid;

-- name: DeleteSession :exec
DELETE FROM sessions
WHERE id = @id::uuid
RETURNING pg_notify('gate_access', 'session:' || id);

-- name: UpdateSessionExpiry :exec
UPDATE sessions
SET expires_at = @expires_at::timestamptz
WHERE id = @id::uuid;

-- name: CleanupExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at < NOW()
   OR created_at < @hard_limit_cutoff::timestamptz;

-- name: DeleteSessionsByUserId :exec
DELETE FROM sessions
WHERE user_id = @user_id::uuid
RETURNING pg_notify('gate_access', 'session:' || id);


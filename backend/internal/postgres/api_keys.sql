-- name: CreateAPIKey :one
INSERT INTO api_keys (
        id,
        user_id,
        organization_id,
        created_by_user_id,
        name,
        prefix,
        key_hash,
        scopes,
        expires_at
    )
VALUES (
        @id::uuid,
        @user_id::uuid,
        sqlc.narg('organization_id')::uuid,
        sqlc.narg('created_by_user_id')::uuid,
        @name,
        @prefix,
        @key_hash,
        @scopes::text[],
        @expires_at::timestamptz
    )
RETURNING *;

-- name: GetAPIKeyByHash :one
SELECT sqlc.embed(k), sqlc.embed(u)
FROM api_keys k
JOIN users u ON u.id = k.user_id
WHERE k.key_hash = @key_hash
LIMIT 1;

-- name: GetAPIKeyByIDWithUser :one
SELECT sqlc.embed(k), sqlc.embed(u)
FROM api_keys k
JOIN users u ON u.id = k.user_id
WHERE k.id = @id::uuid
LIMIT 1;

-- name: GetAPIKeyByID :one
SELECT *
FROM api_keys
WHERE id = @id::uuid
LIMIT 1;

-- name: TouchAPIKeyLastUsed :exec
UPDATE api_keys
SET last_used_at = NOW()
WHERE id = @id::uuid
  AND (last_used_at IS NULL OR last_used_at < NOW() - INTERVAL '5 minutes');

-- name: ListPersonalAPIKeys :many
SELECT k.*, u.username AS created_by_username
FROM api_keys k
LEFT JOIN users u ON u.id = k.created_by_user_id
WHERE k.user_id = @user_id::uuid
  AND k.organization_id IS NULL
ORDER BY k.created_at DESC, k.id DESC;

-- name: ListOrganizationAPIKeys :many
SELECT k.*, u.username AS created_by_username
FROM api_keys k
LEFT JOIN users u ON u.id = k.created_by_user_id
WHERE k.organization_id = @organization_id::uuid
ORDER BY k.created_at DESC, k.id DESC;

-- name: CountActivePersonalAPIKeys :one
SELECT COUNT(*)::int4
FROM api_keys
WHERE user_id = @user_id::uuid
  AND organization_id IS NULL
  AND revoked_at IS NULL
  AND expires_at > NOW();

-- name: CountActiveOrganizationAPIKeys :one
SELECT COUNT(*)::int4
FROM api_keys
WHERE organization_id = @organization_id::uuid
  AND revoked_at IS NULL
  AND expires_at > NOW();

-- name: RevokeAPIKey :exec
UPDATE api_keys
SET revoked_at = NOW()
WHERE id = @id::uuid
  AND revoked_at IS NULL
RETURNING pg_notify('gate_access', 'api_key:' || id);

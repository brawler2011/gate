-- name: CreateUser :exec
INSERT INTO users (
        kind, must_change_password, managed_by_organization_id,
        id,
        username,
        role,
        password_hash,
        email,
        avatar_url,
        expires_at,
        is_email_verified
    )
VALUES (
        @kind, @must_change_password, @managed_by_organization_id,
        @id::uuid,
        @username,
        @role,
        @password_hash,
        @email,
        @avatar_url,
        @expires_at,
        @is_email_verified
    );

-- name: CreateUsersBatch :exec
INSERT INTO users (
        kind, must_change_password, managed_by_organization_id,
        id, username, role, password_hash, expires_at, is_email_verified
    )
SELECT
        @kind::user_kind, @must_change_password::boolean, sqlc.narg('managed_by_organization_id')::uuid,
        i.id, u.username, @role::user_role, p.password_hash, sqlc.narg('expires_at')::timestamptz, false
FROM unnest(sqlc.arg('ids')::uuid[]) WITH ORDINALITY AS i(id, idx)
JOIN unnest(sqlc.arg('usernames')::text[]) WITH ORDINALITY AS u(username, idx) USING (idx)
JOIN unnest(sqlc.arg('password_hashes')::text[]) WITH ORDINALITY AS p(password_hash, idx) USING (idx);

-- name: GetUserById :one
SELECT *
FROM users
WHERE id = @id::uuid
LIMIT 1;

-- name: GetUserByUsernameOrEmail :one
SELECT *
FROM users
WHERE (LOWER(username) = LOWER(@identifier) OR (email IS NOT NULL AND LOWER(email) = LOWER(@identifier)))
LIMIT 1;

-- name: GetUserByUsername :one
SELECT *
FROM users
WHERE LOWER(username) = LOWER(@username)
LIMIT 1;

-- name: ListUsers :many
SELECT kind, must_change_password, managed_by_organization_id, id, username, role, email, avatar_url, expires_at, is_email_verified, claimed_by_user_id, claimed_at, created_at, updated_at
FROM users
WHERE (
        LOWER(username) LIKE '%' || LOWER(@search::text) || '%'
        OR LOWER(@search::text) <% LOWER(username)
    )
    AND (
        sqlc.arg('role')::text = ''
        OR role::text = sqlc.arg('role')
    )
ORDER BY word_similarity(LOWER(@search::text), LOWER(username)) DESC,
    created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountUsers :one
SELECT COUNT(*)::int4
FROM users
WHERE (
        LOWER(username) LIKE '%' || LOWER(@search::text) || '%'
        OR LOWER(@search::text) <% LOWER(username)
    )
    AND (
        sqlc.arg('role')::text = ''
        OR role::text = sqlc.arg('role')
    );

-- name: ListUsersNoSearch :many
SELECT kind, must_change_password, managed_by_organization_id, id, username, role, email, avatar_url, expires_at, is_email_verified, claimed_by_user_id, claimed_at, created_at, updated_at
FROM users
WHERE (
        sqlc.arg('role')::text = ''
        OR role::text = sqlc.arg('role')
    )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountUsersNoSearch :one
SELECT COUNT(*)::int4
FROM users
WHERE (
        sqlc.arg('role')::text = ''
        OR role::text = sqlc.arg('role')
    );

-- name: UpdateUser :exec
UPDATE users
SET username = COALESCE(sqlc.narg(username), username),
    role = COALESCE(sqlc.narg(role), role),
    email = COALESCE(sqlc.narg(email), email),
    expires_at = COALESCE(sqlc.narg(expires_at), expires_at),
    is_email_verified = COALESCE(sqlc.narg(is_email_verified), is_email_verified)
WHERE id = @id::uuid
RETURNING pg_notify('gate_access', 'user:' || id),
          CASE WHEN sqlc.narg(username)::text IS NOT NULL THEN pg_notify('gate_access', 'scoreboard_data:all') END;

-- name: SetUserAvatar :exec
UPDATE users
SET avatar_url = sqlc.narg(avatar_url)
WHERE id = @id::uuid
RETURNING pg_notify('gate_access', 'user:' || id);

-- name: SetUserEmailVerified :exec
UPDATE users
SET is_email_verified = @is_email_verified::boolean
WHERE id = @id::uuid;

-- name: CompleteUserSetup :exec
UPDATE users SET password_hash = @password_hash, must_change_password = false
WHERE id = @id::uuid
RETURNING pg_notify('gate_access', 'user:' || id);

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = @password_hash
WHERE id = @id::uuid;

-- name: UpdateUserEmail :exec
UPDATE users
SET email = @email,
    is_email_verified = @is_email_verified::boolean
WHERE id = @id::uuid;

-- name: ClaimTemporaryUser :execrows
UPDATE users
SET claimed_by_user_id = @claimed_by_user_id::uuid,
    claimed_at = @claimed_at::timestamptz
WHERE id = @id::uuid
  AND claimed_by_user_id IS NULL
  AND kind = 'managed';

-- name: ListClaimedAccountsByUserId :many
SELECT *
FROM users
WHERE claimed_by_user_id = @claimed_by_user_id::uuid
ORDER BY claimed_at DESC;

-- name: ListExistingUsernamesByPrefix :many
SELECT username
FROM users
WHERE username ILIKE @prefix::text || '%';




-- name: LockUser :one
SELECT id FROM users WHERE id = @id::uuid FOR UPDATE;

-- name: GetUserProfileByUsername :one
SELECT kind, must_change_password, managed_by_organization_id, id, username, role, email, avatar_url, expires_at, is_email_verified, claimed_by_user_id, claimed_at, created_at, updated_at
FROM users WHERE LOWER(username)=LOWER(@username) LIMIT 1;

-- name: GetUserProfileByID :one
SELECT kind, must_change_password, managed_by_organization_id, id, username, role, email, avatar_url, expires_at, is_email_verified, claimed_by_user_id, claimed_at, created_at, updated_at
FROM users WHERE id = $1;


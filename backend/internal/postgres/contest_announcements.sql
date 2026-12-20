-- name: CreateContestAnnouncement :one
INSERT INTO contest_announcements (
    id,
    contest_id,
    problem_id,
    author_id,
    author_key_id,
    title,
    body,
    created_at,
    updated_at
) VALUES (
    $1,
    $2,
    $3,
    sqlc.narg('author_id'),
    sqlc.narg('author_key_id'),
    $4,
    $5,
    NOW(),
    NOW()
) RETURNING *;

-- name: GetContestAnnouncementByID :one
SELECT 
    ca.*,
    COALESCE(u.username, 'API')::text AS author_username,
    p.title AS problem_title,
    cp.ordinal AS problem_ordinal
FROM contest_announcements ca
LEFT JOIN users u ON ca.author_id = u.id
LEFT JOIN problem_catalog p ON ca.problem_id = p.id
LEFT JOIN contest_problems cp ON cp.contest_id = ca.contest_id AND cp.problem_id = ca.problem_id
WHERE ca.id = $1;

-- name: ListContestAnnouncements :many
SELECT 
    ca.*,
    COALESCE(u.username, 'API')::text AS author_username,
    p.title AS problem_title,
    cp.ordinal AS problem_ordinal
FROM contest_announcements ca
LEFT JOIN users u ON ca.author_id = u.id
LEFT JOIN problem_catalog p ON ca.problem_id = p.id
LEFT JOIN contest_problems cp ON cp.contest_id = ca.contest_id AND cp.problem_id = ca.problem_id
WHERE ca.contest_id = $1
ORDER BY ca.created_at DESC, ca.id DESC
LIMIT $2 OFFSET $3;

-- name: CountContestAnnouncements :one
SELECT COUNT(*) FROM contest_announcements
WHERE contest_id = $1;

-- name: DeleteContestAnnouncement :exec
DELETE FROM contest_announcements
WHERE id = $1 AND contest_id = $2;

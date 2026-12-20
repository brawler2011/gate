
-- name: CreateNotification :one
INSERT INTO notifications (
    id,
    user_id,
    type,
    title,
    body,
    link,
    data,
    is_read,
    created_at
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    NOW()
) RETURNING *;

-- name: ListNotificationsByUserID :many
SELECT n.*, CASE n.type
  WHEN 'org_join_request' THEN EXISTS (SELECT FROM organization_join_requests r WHERE r.id = (n.data->>'request_id')::uuid AND r.status = 'pending')
  WHEN 'contest_join_request' THEN EXISTS (SELECT FROM contest_join_requests r WHERE r.id = (n.data->>'request_id')::uuid AND r.status = 'pending')
  WHEN 'org_invitation' THEN EXISTS (SELECT FROM invitations i WHERE i.id = (n.data->>'invitation_id')::uuid AND i.user_id = n.user_id)
  WHEN 'contest_invitation' THEN EXISTS (SELECT FROM invitations i WHERE i.id = (n.data->>'invitation_id')::uuid AND i.user_id = n.user_id)
  ELSE true END::boolean AS actionable,
  CASE WHEN n.type = 'org_join_request' AND n.data->>'applicant_username' = ''
    THEN COALESCE((SELECT username FROM users u WHERE u.id = (n.data->>'applicant_id')::uuid), '')
    ELSE '' END::text AS missing_username
FROM notifications n
WHERE n.user_id = $1
  AND (sqlc.narg('unread_only')::boolean IS NOT TRUE OR is_read = FALSE)
ORDER BY n.created_at DESC, n.id DESC
LIMIT $2 OFFSET $3;

-- name: CountNotificationsByUserID :one
SELECT COUNT(*) FROM notifications
WHERE user_id = $1
  AND (sqlc.narg('unread_only')::boolean IS NOT TRUE OR is_read = FALSE);

-- name: GetUnreadNotificationsCount :one
SELECT COUNT(*) FROM notifications
WHERE user_id = $1 AND is_read = FALSE;

-- name: GetNotificationByID :one
SELECT * FROM notifications
WHERE id = $1 AND user_id = $2;

-- name: MarkNotificationAsRead :exec
UPDATE notifications
SET is_read = TRUE
WHERE id = $1 AND user_id = $2;

-- name: MarkAllNotificationsAsRead :exec
UPDATE notifications
SET is_read = TRUE
WHERE user_id = $1 AND is_read = FALSE;

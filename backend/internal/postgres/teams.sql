
-- name: CreateTeam :one
INSERT INTO teams (id, organization_id, name, slug, description)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetTeamByID :one
SELECT * FROM teams WHERE id = $1;

-- name: GetTeamBySlug :one
SELECT * FROM teams WHERE organization_id = $1 AND slug = $2;



-- name: UpdateTeam :exec
UPDATE teams
SET name = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    archived = COALESCE(sqlc.narg('archived'), archived)
WHERE id = $1;

-- name: DeleteTeam :exec
DELETE FROM teams WHERE id = $1
RETURNING pg_notify('gate_access', 'all');


-- name: AddTeamMember :exec
INSERT INTO team_members (team_id, user_id, role)
VALUES ($1, $2, $3)
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: AddTeamMembersBatch :exec
INSERT INTO team_members (team_id, user_id, role)
SELECT sqlc.arg('team_id')::uuid, u.user_id, sqlc.arg('role')::team_role
FROM unnest(sqlc.arg('user_ids')::uuid[]) AS u(user_id)
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: GetTeamMember :one
SELECT * FROM team_members
WHERE team_id = $1 AND user_id = $2;

-- name: ListTeamMembers :many
SELECT tm.team_id, tm.user_id, tm.role, tm.created_at, om.display_name,
       u.username, u.email, u.kind, u.managed_by_organization_id
FROM team_members tm
JOIN users u ON tm.user_id = u.id
JOIN teams t ON t.id = tm.team_id
LEFT JOIN organization_members om ON om.organization_id = t.organization_id AND om.user_id = tm.user_id
WHERE tm.team_id = $1
ORDER BY tm.created_at, tm.user_id
LIMIT sqlc.arg('page_size')::int OFFSET sqlc.arg('page_offset')::bigint;

-- name: UpdateTeamMemberRole :exec
UPDATE team_members
SET role = $3
WHERE team_id = $1 AND user_id = $2
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: RemoveTeamMember :exec
DELETE FROM team_members
WHERE team_id = $1 AND user_id = $2
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: GetUserTeamsByOrganization :many
SELECT t.* FROM teams t
INNER JOIN team_members tm ON t.id = tm.team_id
WHERE tm.user_id = $1 AND t.organization_id = $2
ORDER BY t.created_at DESC;




-- name: CountTeamMembers :one
SELECT COUNT(*)
FROM team_members
WHERE team_id = $1;

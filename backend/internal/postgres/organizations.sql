
-- name: CreateOrganization :one
INSERT INTO organizations (id, login, name, description, avatar_url, join_policy)
VALUES ($1, $2, $3, $4, $5, sqlc.arg(join_policy)::join_policy)
RETURNING *;

-- name: GetOrganizationByID :one
SELECT * FROM organizations WHERE id = $1;

-- name: GetOrganizationByLogin :one
SELECT * FROM organizations WHERE LOWER(login) = LOWER($1);

-- name: ListOrganizations :many
SELECT * FROM organizations
WHERE ($1::text = '' OR name ILIKE '%' || $1 || '%')
  AND (sqlc.narg('org_id')::uuid IS NULL OR id = sqlc.narg('org_id'))
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CountOrganizations :one
SELECT COUNT(*) FROM organizations
WHERE ($1::text = '' OR name ILIKE '%' || $1 || '%')
  AND (sqlc.narg('org_id')::uuid IS NULL OR id = sqlc.narg('org_id'));

-- name: UpdateOrganization :exec
UPDATE organizations
SET login = COALESCE(sqlc.narg('login'), login),
    name = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    avatar_url = COALESCE(sqlc.narg('avatar_url'), avatar_url),
    join_policy = COALESCE(sqlc.narg('join_policy'), join_policy),
    time_zone = COALESCE(sqlc.narg('time_zone'), time_zone)
WHERE id = $1;

-- name: DeleteOrganization :exec
DELETE FROM organizations WHERE id = $1
RETURNING pg_notify('gate_access', 'all');


-- name: UpdateMemberDisplayName :execrows
UPDATE organization_members SET display_name = $3
WHERE organization_id = $1 AND user_id = $2
RETURNING pg_notify('gate_access', 'scoreboard_data:all');

-- name: AddOrganizationMember :exec
INSERT INTO organization_members (organization_id, user_id, role, display_name)
VALUES ($1, $2, $3, $4)
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: AddOrganizationMembersBatch :exec
INSERT INTO organization_members (organization_id, user_id, role, display_name)
SELECT sqlc.arg('organization_id')::uuid, u.user_id, sqlc.arg('role')::organization_role, NULLIF(d.display_name, '')
FROM unnest(sqlc.arg('user_ids')::uuid[]) WITH ORDINALITY AS u(user_id, idx)
JOIN unnest(sqlc.arg('display_names')::text[]) WITH ORDINALITY AS d(display_name, idx) USING (idx)
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: GetOrganizationMember :one
SELECT * FROM organization_members
WHERE organization_id = $1 AND user_id = $2;

-- name: ListOrganizationMembers :many
SELECT om.organization_id, om.user_id, om.role, om.created_at, om.display_name,
       u.username, u.email, u.kind, u.managed_by_organization_id
FROM organization_members om
JOIN users u ON om.user_id = u.id
WHERE om.organization_id = $1
ORDER BY om.created_at;

-- name: ListOrganizationAdminUserIDs :many
SELECT om.user_id
FROM organization_members om
WHERE om.organization_id = $1 AND om.role IN ('owner', 'admin')
ORDER BY om.created_at, om.user_id;

-- name: UpdateOrganizationMemberRole :exec
UPDATE organization_members
SET role = $3
WHERE organization_id = $1 AND user_id = $2
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: RemoveOrganizationMember :exec
DELETE FROM organization_members
WHERE organization_id = $1 AND user_id = $2
RETURNING pg_notify('gate_access', 'user:' || user_id),
          CASE WHEN display_name IS NOT NULL THEN pg_notify('gate_access', 'scoreboard_data:all') END;

-- name: RemoveTeamMembersByOrgAndUser :exec
DELETE FROM team_members
WHERE user_id = $2
  AND team_id IN (SELECT id FROM teams WHERE organization_id = $1)
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: RemoveContestMembersByOrgAndUser :exec
DELETE FROM contest_members
WHERE user_id = $2
  AND contest_id IN (SELECT id FROM contests WHERE organization_id = $1)
RETURNING pg_notify('gate_access', 'user:' || user_id);

-- name: RemoveProblemMembersByOrgAndUser :exec
DELETE FROM problem_members
WHERE user_id = $2
  AND problem_id IN (SELECT id FROM problems WHERE organization_id = $1);

-- name: GetUserOrganizations :many
SELECT o.* FROM organizations o
INNER JOIN organization_members om ON o.id = om.organization_id
WHERE om.user_id = $1
ORDER BY o.created_at DESC;

-- name: GetLatestUserOrganizationID :one
SELECT om.organization_id
FROM organization_members om
WHERE om.user_id = $1
ORDER BY om.created_at DESC
LIMIT 1;

-- name: GetSpecificUserOrganizationID :one
SELECT om.organization_id
FROM organization_members om
WHERE om.user_id = $1 AND om.organization_id = $2
LIMIT 1;



-- name: LockOrganizationMember :one
SELECT user_id FROM organization_members WHERE organization_id = $1 AND user_id = $2 FOR UPDATE;

-- name: ListOrganizationMembersPage :many
SELECT om.organization_id, om.user_id, om.role, om.created_at, om.display_name,
       u.username, u.email, u.kind, u.managed_by_organization_id
FROM organization_members om
JOIN users u ON om.user_id = u.id
WHERE om.organization_id = $1
ORDER BY om.created_at, om.user_id
LIMIT sqlc.arg('page_size')::int OFFSET sqlc.arg('page_offset')::bigint;

-- name: CountOrganizationMembers :one
SELECT COUNT(*)
FROM organization_members
WHERE organization_id = $1;

-- name: ListOrganizationProblemShares :many
SELECT o.id, o.login, o.name, s.created_at
FROM organization_problem_shares s
JOIN organizations o ON o.id = s.target_org_id
WHERE s.owner_org_id = $1
ORDER BY s.created_at DESC, o.login;

-- name: AddOrganizationProblemShare :exec
INSERT INTO organization_problem_shares (owner_org_id, target_org_id)
VALUES ($1, $2)
ON CONFLICT (owner_org_id, target_org_id) DO NOTHING
RETURNING pg_notify('gate_access', 'all');

-- name: RemoveOrganizationProblemShare :execrows
DELETE FROM organization_problem_shares
WHERE owner_org_id = $1 AND target_org_id = $2
RETURNING pg_notify('gate_access', 'all');

-- name: CreateContestFolder :one
INSERT INTO contest_folders (id, organization_id, parent_id, title)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetContestFolderByID :one
SELECT * FROM contest_folders WHERE id = $1;

-- name: ListContestFoldersByOrganization :many
SELECT f.* FROM contest_folders f
WHERE f.organization_id = sqlc.arg('organization_id')::uuid
  AND (
    sqlc.arg('all')::boolean
    OR EXISTS (
      SELECT 1
      FROM contests c
      LEFT JOIN contest_folders cf ON cf.id = c.folder_id
      LEFT JOIN contest_access a ON a.contest_id = c.id AND a.user_id = sqlc.arg('viewer_id')::uuid
      WHERE c.organization_id = f.organization_id
        AND (c.folder_id = f.id OR cf.parent_id = f.id)
        AND (c.visibility = 'public' OR a.role IS NOT NULL)
    )
  )
ORDER BY f.archived ASC, f.created_at ASC, f.id ASC;

-- name: ListContestFolderTeamsByOrganization :many
SELECT ft.folder_id, ft.team_id, ft.role, t.name AS team_name, t.slug AS team_slug, t.archived AS team_archived
FROM contest_folder_teams ft
JOIN teams t ON t.id = ft.team_id
WHERE ft.organization_id = $1
ORDER BY ft.created_at ASC, t.name ASC;

-- name: UpdateContestFolder :exec
UPDATE contest_folders
SET title = COALESCE(sqlc.narg('title'), title),
    archived = COALESCE(sqlc.narg('archived'), archived)
WHERE id = $1;

-- name: ArchiveChildContestFolders :exec
UPDATE contest_folders
SET archived = $2
WHERE parent_id = $1;

-- name: ArchiveContestFolderTeams :exec
UPDATE teams
SET archived = $2
WHERE id IN (
    SELECT ft.team_id
    FROM contest_folder_teams ft
    JOIN contest_folders f ON f.id = ft.folder_id
    WHERE f.id = $1 OR f.parent_id = $1
);

-- name: DeleteContestFolder :exec
DELETE FROM contest_folders WHERE id = $1
RETURNING pg_notify('gate_access', 'all');

-- name: AddContestFolderTeam :exec
INSERT INTO contest_folder_teams (folder_id, team_id, organization_id, role)
VALUES ($1, $2, $3, $4)
ON CONFLICT (folder_id, team_id) DO UPDATE SET role = EXCLUDED.role
RETURNING pg_notify('gate_access', 'all');

-- name: RemoveContestFolderTeam :execrows
DELETE FROM contest_folder_teams
WHERE folder_id = $1 AND team_id = $2
RETURNING pg_notify('gate_access', 'all');

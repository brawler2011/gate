-- name: ScopeProblems :many
SELECT sqlc.embed(p), o.login AS org_login, count(*) OVER () AS total_items
FROM problem_catalog p JOIN organizations o ON o.id = p.organization_id
  LEFT JOIN problem_access a ON a.problem_id = p.id AND a.user_id = sqlc.arg('viewer_id')::uuid
  WHERE (p.visibility = 'public' OR a.role IS NOT NULL OR sqlc.arg('all')::boolean)
    AND (
      sqlc.narg('organization_id')::uuid IS NULL
      OR p.organization_id = sqlc.narg('organization_id')::uuid
      OR (
        sqlc.arg('include_shared')::boolean
        AND EXISTS (
          SELECT 1 FROM organization_problem_shares s
          WHERE s.owner_org_id = p.organization_id
            AND s.target_org_id = sqlc.narg('organization_id')::uuid
        )
      )
    )
    AND (sqlc.arg('search')::text = '' OR p.title ILIKE '%' || sqlc.arg('search')::text || '%')
    AND (sqlc.arg('visibility')::text = '' OR p.visibility::text = sqlc.arg('visibility')::text)
    AND (sqlc.narg('owner_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM problem_members own WHERE own.problem_id = p.id AND own.user_id = sqlc.narg('owner_id')::uuid AND own.role = 'owner'))
    AND (sqlc.narg('is_template')::boolean IS NULL OR p.is_template = sqlc.narg('is_template')::boolean)
ORDER BY CASE WHEN sqlc.arg('descending')::boolean THEN p.created_at END DESC,
    CASE WHEN NOT sqlc.arg('descending')::boolean THEN p.created_at END ASC,
    CASE WHEN sqlc.arg('descending')::boolean THEN p.id END DESC,
    CASE WHEN NOT sqlc.arg('descending')::boolean THEN p.id END ASC
  LIMIT sqlc.arg('page_size')::int OFFSET sqlc.arg('page_offset')::bigint;

-- name: ScopeContests :many
SELECT sqlc.embed(c), o.login AS org_login, count(*) OVER () AS total_items
FROM contests c JOIN organizations o ON o.id = c.organization_id
  LEFT JOIN contest_access a ON a.contest_id = c.id AND a.user_id = sqlc.arg('viewer_id')::uuid
  WHERE (c.visibility = 'public' OR a.role IS NOT NULL OR sqlc.arg('all')::boolean)
    AND (sqlc.narg('organization_id')::uuid IS NULL OR c.organization_id = sqlc.narg('organization_id')::uuid)
    AND (sqlc.arg('search')::text = '' OR c.title ILIKE '%' || sqlc.arg('search')::text || '%')
    AND (sqlc.arg('visibility')::text = '' OR c.visibility::text = sqlc.arg('visibility')::text)
    AND (sqlc.narg('team_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM contest_teams link WHERE link.contest_id = c.id AND link.team_id = sqlc.narg('team_id')::uuid))
    AND (
      sqlc.narg('folder_id')::uuid IS NULL
      OR c.folder_id = sqlc.narg('folder_id')::uuid
      OR EXISTS (
        SELECT 1 FROM contest_folders f
        WHERE f.id = c.folder_id AND f.parent_id = sqlc.narg('folder_id')::uuid
      )
    )
ORDER BY CASE WHEN sqlc.arg('sort_by')::text IN ('', 'created_at') AND sqlc.arg('sort_order')::text = 'asc' THEN c.created_at END ASC,
    CASE WHEN sqlc.arg('sort_by')::text IN ('', 'created_at') AND sqlc.arg('sort_order')::text <> 'asc' THEN c.created_at END DESC,
    CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_order')::text = 'asc' THEN c.updated_at END ASC,
    CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_order')::text <> 'asc' THEN c.updated_at END DESC,
    CASE WHEN sqlc.arg('sort_by')::text = 'title' AND sqlc.arg('sort_order')::text = 'asc' THEN c.title END ASC,
    CASE WHEN sqlc.arg('sort_by')::text = 'title' AND sqlc.arg('sort_order')::text <> 'asc' THEN c.title END DESC, c.id DESC
  LIMIT sqlc.arg('page_size')::int OFFSET sqlc.arg('page_offset')::bigint;

-- name: ScopeTeams :many
SELECT sqlc.embed(t), count(*) OVER () AS total_items
FROM teams t
  WHERE (sqlc.narg('organization_id')::uuid IS NULL OR t.organization_id = sqlc.narg('organization_id')::uuid)
    AND (sqlc.arg('search')::text = '' OR t.name ILIKE '%' || sqlc.arg('search')::text || '%')
    AND (sqlc.narg('archived')::boolean IS NULL OR t.archived = sqlc.narg('archived')::boolean)
ORDER BY t.created_at DESC, t.id DESC
  LIMIT sqlc.arg('page_size')::int OFFSET sqlc.arg('page_offset')::bigint;

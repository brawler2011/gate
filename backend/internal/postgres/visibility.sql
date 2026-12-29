-- name: ScopeProblems :many
WITH hits AS MATERIALIZED (
 SELECT problem_id, pdb.score(problem_id)::real AS score
 FROM problem_drafts
 WHERE sqlc.arg(search)::text <> '' AND (
   title &&& sqlc.arg(search)::text::pdb.boost(6)
   OR search_titles &&& sqlc.arg(search)::text::pdb.boost(6)
   OR search_body &&& sqlc.arg(search)::text::pdb.boost(2)
   OR problem_id @@@ partial_statement_query(sqlc.arg(search)::text))
)
SELECT p.id, p.organization_id, p.visibility, p.is_template, p.forked_from_id, p.created_at,
 d.updated_at, d.title, d.time_limit_ms, d.memory_limit_mb,
 o.login AS org_login, count(*) OVER () AS total_items,
 CASE WHEN (a.role IS NOT NULL OR sqlc.arg('all')::boolean) THEN
 jsonb_build_object('tags',d.content->'tags','difficulty',d.content->'difficulty','origin',d.content->'origin')
 ELSE '{}'::jsonb END::jsonb AS metadata
FROM problems p
  JOIN problem_drafts d ON d.problem_id = p.id
  JOIN organizations o ON o.id = p.organization_id
  LEFT JOIN hits h ON h.problem_id = p.id
  LEFT JOIN problem_access a ON a.problem_id = p.id AND a.user_id = sqlc.arg('viewer_id')::uuid
  WHERE (p.visibility = 'public' OR a.role IS NOT NULL OR sqlc.arg('all')::boolean)
    AND (sqlc.arg(search)::text = '' OR strpos(lower(d.title),lower(sqlc.arg(search))) > 0
      OR d.title % sqlc.arg(search)
      OR ((a.role IS NOT NULL OR sqlc.arg('all')::boolean)
        AND (h.problem_id IS NOT NULL OR d.search_tags && sqlc.arg(query_tags)::text[])))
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
    AND (NOT sqlc.arg(filter_metadata)::boolean OR (
      (a.role IS NOT NULL OR sqlc.arg('all')::boolean)
      AND (CASE WHEN sqlc.arg(any_tag)::boolean THEN d.search_tags && sqlc.arg(tags)::text[]
           ELSE d.search_tags @> sqlc.arg(tags)::text[] END)
      AND NOT d.search_tags && sqlc.arg(exclude_tags)::text[]
      AND (NOT sqlc.arg(missing_tags)::boolean OR cardinality(d.search_tags)=0)
      AND (NOT sqlc.arg(missing_difficulty)::boolean OR d.content->>'difficulty' IS NULL)
      AND (sqlc.arg(min_rating)::int=0 OR (d.content->>'difficulty')::int >= sqlc.arg(min_rating))
      AND (sqlc.arg(max_rating)::int=0 OR (d.content->>'difficulty')::int <= sqlc.arg(max_rating))))
    AND (NOT sqlc.arg(ready_only)::boolean OR EXISTS (SELECT 1 FROM problem_packages pp WHERE pp.problem_id=p.id))
    AND NOT EXISTS (SELECT 1 FROM contest_problems cp WHERE cp.problem_id=p.id AND cp.contest_id=ANY(sqlc.arg(excluded)::uuid[]))
    AND (sqlc.arg('visibility')::text = '' OR p.visibility::text = sqlc.arg('visibility')::text)
    AND (sqlc.narg('owner_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM problem_members own WHERE own.problem_id = p.id AND own.user_id = sqlc.narg('owner_id')::uuid AND own.role = 'owner'))
    AND (sqlc.narg('is_template')::boolean IS NULL OR p.is_template = sqlc.narg('is_template')::boolean)
ORDER BY (sqlc.arg(search)::text <> '' AND (
      lower(d.title)=lower(sqlc.arg(search)) OR
      ((a.role IS NOT NULL OR sqlc.arg('all')::boolean)
       AND lower(concat_ws(' ', d.content->'origin'->>'name', d.content->'origin'->>'id'))=lower(sqlc.arg(search)))
    )) DESC,
    -- A near-complete title can contain an incidental algorithm name.
    CASE WHEN NOT sqlc.arg(exact_tag)::boolean AND sqlc.arg(search)::text <> '' AND d.title % sqlc.arg(search)
      AND similarity(d.title, sqlc.arg(search)) >= 0.6
      THEN similarity(d.title, sqlc.arg(search)) ELSE 0 END DESC,
    CASE WHEN cardinality(sqlc.arg(query_tags)::text[]) > 0 AND (a.role IS NOT NULL OR sqlc.arg('all')::boolean) THEN
      (SELECT count(*) FROM unnest(sqlc.arg(query_tags)::text[]) AS tag(id) WHERE tag.id=ANY(d.search_tags)) ELSE 0 END DESC,
    CASE WHEN cardinality(sqlc.arg(query_tags)::text[]) > 0 AND (a.role IS NOT NULL OR sqlc.arg('all')::boolean) THEN
      (SELECT count(*) FROM unnest(sqlc.arg(query_tags)::text[]) AS tag(id) WHERE (d.content->'tags') ? tag.id) ELSE 0 END DESC,
    (strpos(lower(d.title),lower(sqlc.arg(search)))>0) DESC,
    CASE WHEN sqlc.arg(search)::text <> '' AND d.title % sqlc.arg(search)
      THEN similarity(d.title, sqlc.arg(search)) ELSE 0 END DESC,
    CASE WHEN (a.role IS NOT NULL OR sqlc.arg('all')::boolean) THEN coalesce(h.score,0) ELSE 0 END DESC,
    CASE WHEN sqlc.arg('descending')::boolean THEN p.created_at END DESC,
    CASE WHEN NOT sqlc.arg('descending')::boolean THEN p.created_at END ASC,
    CASE WHEN sqlc.arg('descending')::boolean THEN p.id END DESC,
    CASE WHEN NOT sqlc.arg('descending')::boolean THEN p.id END ASC
  LIMIT sqlc.arg('page_size')::int OFFSET sqlc.arg('page_offset')::bigint;

-- name: ScopeProblemsSemantic :many
WITH nearest AS (
  SELECT e.problem_id, (e.embedding <=> sqlc.arg(query_vector)::text::vector) AS distance
  FROM problem_embeddings e
  JOIN problems p ON p.id = e.problem_id
  JOIN problem_drafts d ON d.problem_id = p.id
  WHERE e.embedding IS NOT NULL
    AND (sqlc.arg('all')::boolean OR EXISTS (
      SELECT 1 FROM problem_access a
      WHERE a.problem_id = p.id AND a.user_id = sqlc.arg('viewer_id')::uuid
    ))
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
    AND (NOT sqlc.arg(filter_metadata)::boolean OR (
      (CASE WHEN sqlc.arg(any_tag)::boolean THEN d.search_tags && sqlc.arg(tags)::text[]
           ELSE d.search_tags @> sqlc.arg(tags)::text[] END)
      AND NOT d.search_tags && sqlc.arg(exclude_tags)::text[]
      AND (NOT sqlc.arg(missing_tags)::boolean OR cardinality(d.search_tags)=0)
      AND (NOT sqlc.arg(missing_difficulty)::boolean OR d.content->>'difficulty' IS NULL)
      AND (sqlc.arg(min_rating)::int=0 OR (d.content->>'difficulty')::int >= sqlc.arg(min_rating))
      AND (sqlc.arg(max_rating)::int=0 OR (d.content->>'difficulty')::int <= sqlc.arg(max_rating))))
    AND (NOT sqlc.arg(ready_only)::boolean OR EXISTS (SELECT 1 FROM problem_packages pp WHERE pp.problem_id=p.id))
    AND NOT EXISTS (SELECT 1 FROM contest_problems cp WHERE cp.problem_id=p.id AND cp.contest_id=ANY(sqlc.arg(excluded)::uuid[]))
    AND (sqlc.arg('visibility')::text = '' OR p.visibility::text = sqlc.arg('visibility')::text)
    AND (sqlc.narg('owner_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM problem_members own WHERE own.problem_id = p.id AND own.user_id = sqlc.narg('owner_id')::uuid AND own.role = 'owner'))
    AND (sqlc.narg('is_template')::boolean IS NULL OR p.is_template = sqlc.narg('is_template')::boolean)
  ORDER BY e.embedding <=> sqlc.arg(query_vector)::text::vector
  LIMIT 50
)
SELECT p.id, p.organization_id, p.visibility, p.is_template, p.forked_from_id, p.created_at,
  d.updated_at, d.title, d.time_limit_ms, d.memory_limit_mb,
  o.login AS org_login, count(*) OVER () AS total_items,
  jsonb_build_object('tags',d.content->'tags','difficulty',d.content->'difficulty','origin',d.content->'origin')::jsonb AS metadata
FROM nearest n
JOIN problems p ON p.id = n.problem_id
JOIN problem_drafts d ON d.problem_id = p.id
JOIN organizations o ON o.id = p.organization_id
ORDER BY n.distance ASC, p.id ASC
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

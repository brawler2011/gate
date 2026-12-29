-- name: ListBookletInputs :many
-- A row per contest and statement language of its problems, with the stored booklet; null filters match every contest.
WITH contest_pkgs AS (
  SELECT cp.contest_id, cp.ordinal, cp.problem_id, cp.package_id,
    pp.title, pp.time_limit_ms, pp.memory_limit_mb, pp.input_file, pp.output_file, pp.statements
  FROM contest_problems cp
  JOIN problem_packages pp ON pp.id = cp.package_id
  JOIN contests c ON c.id = cp.contest_id
  WHERE cp.status <> 'hidden'
    AND (sqlc.narg(contest_id)::uuid IS NULL OR c.id = sqlc.narg(contest_id)::uuid)
    AND (sqlc.narg(organization_id)::uuid IS NULL OR c.organization_id = sqlc.narg(organization_id)::uuid)
),
problems_by_contest AS (
  SELECT contest_id,
    jsonb_agg(jsonb_build_object('ordinal', ordinal, 'problem_id', problem_id, 'package_id', package_id,
      'title', title, 'time_limit_ms', time_limit_ms, 'memory_limit_mb', memory_limit_mb,
      'input_file', input_file, 'output_file', output_file) ORDER BY ordinal) AS problems
  FROM contest_pkgs
  GROUP BY contest_id
),
languages_by_contest AS (
  SELECT DISTINCT contest_id, (s->>'language')::text AS language
  FROM contest_pkgs
  CROSS JOIN LATERAL jsonb_array_elements(statements) s
)
SELECT c.id AS contest_id, c.organization_id, l.language, c.title, c.place, o.name AS organization_name, o.time_zone, c.start_time,
  ps.problems::jsonb AS problems,
  b.key AS stored_key, b.state AS stored_state, b.diagnostic AS stored_diagnostic, b.updated_at AS stored_updated_at, so.key AS object_key
FROM languages_by_contest l
JOIN problems_by_contest ps ON ps.contest_id = l.contest_id
JOIN contests c ON c.id = l.contest_id
JOIN organizations o ON o.id = c.organization_id
LEFT JOIN contest_booklets b ON b.contest_id = c.id AND b.language = l.language
LEFT JOIN stored_objects so ON so.id = b.object_id
ORDER BY c.id, l.language;

-- name: QueueBooklet :execrows
INSERT INTO contest_booklets (contest_id, organization_id, language, key)
VALUES (sqlc.arg(contest_id)::uuid, sqlc.arg(organization_id)::uuid, sqlc.arg(language)::text, sqlc.arg(key)::text)
ON CONFLICT (contest_id, language) DO UPDATE
SET key = EXCLUDED.key, state = 'queued', attempt = 0, lease_token = NULL, lease_deadline = NULL, object_id = NULL, diagnostic = NULL, updated_at = clock_timestamp()
WHERE contest_booklets.key <> EXCLUDED.key;

-- name: DeleteOtherBooklets :exec
DELETE FROM contest_booklets b
USING contests c
WHERE c.id = b.contest_id
  AND (sqlc.narg(contest_id)::uuid IS NULL OR c.id = sqlc.narg(contest_id)::uuid)
  AND (sqlc.narg(organization_id)::uuid IS NULL OR c.organization_id = sqlc.narg(organization_id)::uuid)
  AND NOT EXISTS (
    SELECT 1
    FROM unnest(COALESCE(sqlc.arg(keep_contest_ids)::uuid[], '{}')) WITH ORDINALITY AS kc(contest_id, idx)
    JOIN unnest(COALESCE(sqlc.arg(keep_languages)::text[], '{}')) WITH ORDINALITY AS kl(language, idx) USING (idx)
    WHERE kc.contest_id = b.contest_id AND kl.language = b.language
  );

-- name: ClaimBooklet :one
UPDATE contest_booklets b
SET state = 'running', attempt = b.attempt + 1, lease_token = sqlc.arg(lease_token)::uuid,
    lease_deadline = clock_timestamp() + make_interval(secs => sqlc.arg(lease_seconds)::float8), updated_at = clock_timestamp()
WHERE (b.contest_id, b.language) = (
  SELECT q.contest_id, q.language FROM contest_booklets q
  WHERE q.state = 'queued' OR (q.state = 'running' AND q.lease_deadline < clock_timestamp())
  ORDER BY q.updated_at
  LIMIT 1
  FOR UPDATE SKIP LOCKED
)
RETURNING b.contest_id, b.organization_id, b.language, b.key, b.attempt;

-- name: CompleteBooklet :execrows
UPDATE contest_booklets
SET state = 'succeeded', object_id = sqlc.arg(object_id)::uuid, lease_token = NULL, lease_deadline = NULL, updated_at = clock_timestamp()
WHERE contest_id = sqlc.arg(contest_id)::uuid AND language = sqlc.arg(language)::text AND key = sqlc.arg(key)::text
  AND state = 'running' AND lease_token = sqlc.arg(lease_token)::uuid;

-- name: FailBooklet :execrows
UPDATE contest_booklets
SET state = 'failed', diagnostic = sqlc.arg(diagnostic)::text, lease_token = NULL, lease_deadline = NULL, updated_at = clock_timestamp()
WHERE contest_id = sqlc.arg(contest_id)::uuid AND language = sqlc.arg(language)::text AND key = sqlc.arg(key)::text
  AND state = 'running' AND lease_token = sqlc.arg(lease_token)::uuid;

-- name: RequeueBooklet :execrows
UPDATE contest_booklets
SET state = 'queued', lease_token = NULL, lease_deadline = NULL, updated_at = clock_timestamp()
WHERE contest_id = sqlc.arg(contest_id)::uuid AND language = sqlc.arg(language)::text AND key = sqlc.arg(key)::text
  AND state = 'running' AND lease_token = sqlc.arg(lease_token)::uuid;

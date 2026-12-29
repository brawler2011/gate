-- name: FindDuplicateSubmission :one
SELECT id FROM submissions
WHERE contest_id = @contest_id::uuid AND owner_id = @owner_id::uuid
  AND problem_id = @problem_id::uuid AND language = @language
  AND content_hash = @content_hash;

-- name: FindSubmissionByIdempotencyKey :one
SELECT id FROM submissions
WHERE contest_id = @contest_id::uuid AND idempotency_key = @idempotency_key;

-- name: CreateSubmission :one
WITH inserted AS (
  INSERT INTO submissions (
      contest_id,
      package_id,
      problem_id,
      owner_id,
      kind,
      source,
      content_hash,
      language,
      penalty,
      state,
      ban_reason,
      outputs,
      revision,
      created_at,
      idempotency_key
    )
  VALUES (
      @contest_id::uuid,
      (SELECT cp.package_id FROM contest_problems cp WHERE cp.contest_id = @contest_id::uuid AND cp.problem_id = @problem_id::uuid),
      @problem_id::uuid,
      @owner_id::uuid,
      @kind::submission_kind,
      @source,
      @content_hash,
      @language,
      @penalty,
      COALESCE(sqlc.narg('state')::integer, 1),
      sqlc.narg('ban_reason'),
      sqlc.narg('outputs'),
      1,
      COALESCE(sqlc.narg('created_at')::timestamptz, now()),
      sqlc.narg('idempotency_key')
    )
  RETURNING id, contest_id
),
notify AS (
  SELECT count(pg_notify('gate_access', 'scoreboard_data:' || contest_id))
  FROM inserted WHERE contest_id IS NOT NULL
)
SELECT i.id FROM inserted i CROSS JOIN notify;

-- name: GetSubmission :one
SELECT s.id,
  s.owner_id,
  s.kind,
  u.username,
  s.source,
  s.state,
  s.score,
  s.penalty,
  COALESCE((s.test_details->>'time_stat')::integer, 0)::integer AS time_stat,
  COALESCE((s.test_details->>'memory_stat')::integer, 0)::integer AS memory_stat,
  s.language,
  COALESCE((s.test_details->>'failed_test')::integer, 0)::integer AS failed_test,
  s.test_details,
  s.ban_reason,
  s.problem_id,
  pp.title AS problem_title,
  cp.ordinal AS problem_ordinal,
  s.contest_id,
  c.title AS contest_title,
  c.login AS contest_login,
  c.visibility AS contest_visibility,
  COALESCE(oc.login, op.login, '')::text AS organization_login,
  s.updated_at,
  s.revision,
  s.created_at,
  s.pretests,
  s.outputs
FROM submissions s
  LEFT JOIN users u ON s.owner_id = u.id
  LEFT JOIN problems p ON s.problem_id = p.id
  LEFT JOIN problem_packages pp ON pp.id=s.package_id
  LEFT JOIN organizations op ON p.organization_id = op.id
  LEFT JOIN contest_problems cp ON p.id = cp.problem_id
  AND cp.contest_id = s.contest_id
  LEFT JOIN contests c ON s.contest_id = c.id
  LEFT JOIN organizations oc ON c.organization_id = oc.id
WHERE s.id = @id::uuid;

-- name: UpdateSubmission :one
WITH previous AS (
  SELECT id, state FROM submissions WHERE id = @id::uuid FOR UPDATE
),
updated AS (
  UPDATE submissions s
  SET state = @state, score = @score, test_details = @test_details, subtask_scores = @subtask_scores, pretests = @pretests,
      updated_at = NOW(), revision = s.revision + 1
  FROM previous WHERE s.id = previous.id
  RETURNING s.id, s.contest_id, previous.state AS previous_state, s.revision
),
notify AS (
  SELECT count(pg_notify('gate_access', 'scoreboard_data:' || contest_id))
  FROM updated WHERE contest_id IS NOT NULL
)
SELECT u.id, u.previous_state, u.revision FROM updated u CROSS JOIN notify;

-- name: BlockSubmission :exec
UPDATE submissions
SET state = 300, score = 0, subtask_scores = NULL, ban_reason = @ban_reason,
    updated_at = NOW(), revision = revision + 1
WHERE id = @id::uuid
RETURNING CASE WHEN contest_id IS NOT NULL THEN pg_notify('gate_access', 'scoreboard_data:' || contest_id) END;

-- name: BlockUserProblemSubmissions :many
WITH previous AS (
  SELECT id, state FROM submissions
  WHERE contest_id = @contest_id::uuid AND owner_id = @owner_id::uuid AND problem_id = @problem_id::uuid
  ORDER BY id FOR UPDATE
),
updated AS (
  UPDATE submissions s
  SET state = 300, score = 0, subtask_scores = NULL, ban_reason = @ban_reason,
      updated_at = NOW(), revision = s.revision + 1
  FROM previous WHERE s.id = previous.id
  RETURNING s.id, s.contest_id, previous.state AS previous_state, s.revision
),
notify AS (
  SELECT count(pg_notify('gate_access', 'scoreboard_data:' || contest_id))
  FROM (SELECT DISTINCT contest_id FROM updated WHERE contest_id IS NOT NULL) c
)
SELECT u.id, u.previous_state, u.revision FROM updated u CROSS JOIN notify;

-- name: ListSubmissionsDesc :many
SELECT s.id,
  s.owner_id,
  s.kind,
  u.username,
  s.state,
  s.score,
  s.penalty,
  COALESCE((s.test_details->>'time_stat')::integer, 0)::integer AS time_stat,
  COALESCE((s.test_details->>'memory_stat')::integer, 0)::integer AS memory_stat,
  s.language,
  COALESCE((s.test_details->>'failed_test')::integer, 0)::integer AS failed_test,
  COALESCE((
    SELECT g->>'feedback'
    FROM jsonb_array_elements(s.test_details->'tests') t
      JOIN jsonb_array_elements(s.test_details->'groups') g ON g->>'name' = COALESCE(t->>'group', '')
    WHERE (t->>'test_index')::integer = (s.test_details->>'failed_test')::integer
    LIMIT 1
  ), '')::text AS failed_test_feedback,
  s.ban_reason,
  s.problem_id,
  pp.title AS problem_title,
  cp.ordinal AS problem_ordinal,
  s.contest_id,
  c.title AS contest_title,
  c.login AS contest_login,
  COALESCE(oc.login, op.login, '')::text AS organization_login,
  s.updated_at,
  s.revision,
  s.created_at,
  s.pretests
FROM submissions s
  LEFT JOIN users u ON s.owner_id = u.id
  LEFT JOIN problems p ON s.problem_id = p.id
  LEFT JOIN problem_packages pp ON pp.id=s.package_id
  LEFT JOIN organizations op ON p.organization_id = op.id
  LEFT JOIN contest_problems cp ON p.id = cp.problem_id
  AND cp.contest_id = s.contest_id
  LEFT JOIN contests c ON s.contest_id = c.id
  LEFT JOIN organizations oc ON c.organization_id = oc.id
WHERE (
    sqlc.narg('contest_id')::uuid IS NULL
    OR s.contest_id = sqlc.narg('contest_id')::uuid
  )
  AND (
    sqlc.narg('owner_id')::uuid IS NULL
    OR s.owner_id = sqlc.narg('owner_id')::uuid
  )
  AND (
    sqlc.narg('problem_id')::uuid IS NULL
    OR s.problem_id = sqlc.narg('problem_id')::uuid
  )
  AND (
    sqlc.narg('language')::text IS NULL
    OR s.language = sqlc.narg('language')::text
  )
  AND (
    sqlc.narg('state')::integer IS NULL
    OR s.state = sqlc.narg('state')::integer
  )
ORDER BY s.created_at DESC, s.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: ListSubmissionsAsc :many
SELECT s.id,
  s.owner_id,
  s.kind,
  u.username,
  s.state,
  s.score,
  s.penalty,
  COALESCE((s.test_details->>'time_stat')::integer, 0)::integer AS time_stat,
  COALESCE((s.test_details->>'memory_stat')::integer, 0)::integer AS memory_stat,
  s.language,
  COALESCE((s.test_details->>'failed_test')::integer, 0)::integer AS failed_test,
  COALESCE((
    SELECT g->>'feedback'
    FROM jsonb_array_elements(s.test_details->'tests') t
      JOIN jsonb_array_elements(s.test_details->'groups') g ON g->>'name' = COALESCE(t->>'group', '')
    WHERE (t->>'test_index')::integer = (s.test_details->>'failed_test')::integer
    LIMIT 1
  ), '')::text AS failed_test_feedback,
  s.ban_reason,
  s.problem_id,
  pp.title AS problem_title,
  cp.ordinal AS problem_ordinal,
  s.contest_id,
  c.title AS contest_title,
  c.login AS contest_login,
  COALESCE(oc.login, op.login, '')::text AS organization_login,
  s.updated_at,
  s.revision,
  s.created_at,
  s.pretests
FROM submissions s
  LEFT JOIN users u ON s.owner_id = u.id
  LEFT JOIN problems p ON s.problem_id = p.id
  LEFT JOIN problem_packages pp ON pp.id=s.package_id
  LEFT JOIN organizations op ON p.organization_id = op.id
  LEFT JOIN contest_problems cp ON p.id = cp.problem_id
  AND cp.contest_id = s.contest_id
  LEFT JOIN contests c ON s.contest_id = c.id
  LEFT JOIN organizations oc ON c.organization_id = oc.id
WHERE (
    sqlc.narg('contest_id')::uuid IS NULL
    OR s.contest_id = sqlc.narg('contest_id')::uuid
  )
  AND (
    sqlc.narg('owner_id')::uuid IS NULL
    OR s.owner_id = sqlc.narg('owner_id')::uuid
  )
  AND (
    sqlc.narg('problem_id')::uuid IS NULL
    OR s.problem_id = sqlc.narg('problem_id')::uuid
  )
  AND (
    sqlc.narg('language')::text IS NULL
    OR s.language = sqlc.narg('language')::text
  )
  AND (
    sqlc.narg('state')::integer IS NULL
    OR s.state = sqlc.narg('state')::integer
  )
ORDER BY s.created_at ASC, s.id ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountSubmissions :one
SELECT COUNT(*)
FROM submissions s
WHERE (
    sqlc.narg('contest_id')::uuid IS NULL
    OR s.contest_id = sqlc.narg('contest_id')::uuid
  )
  AND (
    sqlc.narg('owner_id')::uuid IS NULL
    OR s.owner_id = sqlc.narg('owner_id')::uuid
  )
  AND (
    sqlc.narg('problem_id')::uuid IS NULL
    OR s.problem_id = sqlc.narg('problem_id')::uuid
  )
  AND (
    sqlc.narg('language')::text IS NULL
    OR s.language = sqlc.narg('language')::text
  )
  AND (
    sqlc.narg('state')::integer IS NULL
    OR s.state = sqlc.narg('state')::integer
  );

-- name: ResetFinishedPretests :many
-- FOR UPDATE rechecks the conditions after a concurrent block or tick commits.
WITH candidates AS (
  SELECT s.id, s.state FROM submissions s JOIN contests c ON c.id = s.contest_id
  WHERE s.pretests AND s.state <> 300 AND c.end_time <= now()
  ORDER BY s.id FOR UPDATE OF s
),
updated AS (
  UPDATE submissions s
  SET state = 1, score = 0, test_details = NULL, subtask_scores = NULL,
      ban_reason = NULL, updated_at = NOW(), revision = s.revision + 1
  FROM candidates WHERE s.id = candidates.id
  RETURNING s.id, s.contest_id, candidates.state AS previous_state, s.revision
),
notify AS (
  SELECT count(pg_notify('gate_access', 'scoreboard:' || contest_id))
  FROM (SELECT DISTINCT contest_id FROM updated WHERE contest_id IS NOT NULL) c
)
SELECT u.id, u.previous_state, u.revision FROM updated u CROSS JOIN notify;

-- name: LockSubmission :one
SELECT id, revision, state FROM submissions WHERE id = @id::uuid FOR UPDATE;

-- name: ResetSubmissionsState :many
WITH previous AS (
  SELECT id, state FROM submissions
  WHERE contest_id = @contest_id::uuid
    AND (sqlc.narg('problem_id')::uuid IS NULL OR problem_id = sqlc.narg('problem_id')::uuid)
    AND (sqlc.narg('submission_id')::uuid IS NULL OR id = sqlc.narg('submission_id')::uuid)
    AND (sqlc.narg('owner_id')::uuid IS NULL OR owner_id = sqlc.narg('owner_id')::uuid)
  ORDER BY id FOR UPDATE
),
updated AS (
  UPDATE submissions s
  SET state = 1, score = 0, test_details = NULL, subtask_scores = NULL,
      ban_reason = NULL, updated_at = NOW(), revision = s.revision + 1
  FROM previous WHERE s.id = previous.id
  RETURNING s.id, s.contest_id, previous.state AS previous_state, s.revision
),
notify AS (
  SELECT count(pg_notify('gate_access', 'scoreboard:' || contest_id))
  FROM (SELECT DISTINCT contest_id FROM updated WHERE contest_id IS NOT NULL) c
)
SELECT u.id, u.previous_state, u.revision FROM updated u CROSS JOIN notify;

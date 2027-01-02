-- name: GetIntegritySettings :one
SELECT * FROM contest_integrity_settings WHERE contest_id = $1;

-- name: UpdateIntegritySettings :exec
INSERT INTO contest_integrity_settings (contest_id, contest_format, priority_min_score, priority_min_solved)
VALUES ($1, $2, $3, $4)
ON CONFLICT (contest_id) DO UPDATE SET contest_format = EXCLUDED.contest_format,
  priority_min_score = EXCLUDED.priority_min_score, priority_min_solved = EXCLUDED.priority_min_solved, updated_at = now();

-- name: ListIntegrityReferences :many
SELECT * FROM contest_reference_solutions WHERE contest_id = $1 ORDER BY created_at DESC, id;

-- name: CreateIntegrityReference :one
INSERT INTO contest_reference_solutions (id, contest_id, problem_id, label, source_kind, language, code, created_by)
SELECT @id::uuid, cp.contest_id, cp.problem_id, @label, @source_kind, @language, @code, sqlc.narg(created_by)::uuid
FROM contest_problems cp WHERE cp.contest_id = @contest_id AND cp.problem_id = @problem_id
RETURNING *;

-- name: DeleteIntegrityReference :one
DELETE FROM contest_reference_solutions WHERE contest_id = $1 AND id = $2 RETURNING id;

-- name: StartIntegrityRun :one
INSERT INTO contest_integrity_runs (id, contest_id, contest_format, priority_min_score, priority_min_solved, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListIntegrityRuns :many
SELECT id, contest_id, status, contest_format, priority_min_score, priority_min_solved,
       summary_json, error_message, created_by, created_at, started_at, finished_at
FROM contest_integrity_runs WHERE contest_id = $1 ORDER BY created_at DESC, id;

-- name: GetIntegrityRun :one
SELECT * FROM contest_integrity_runs WHERE contest_id = $1 AND id = $2;

-- name: ClaimIntegrityRun :one
UPDATE contest_integrity_runs r
SET status = 'running', started_at = now(), lease_until = now() + make_interval(secs => @lease_seconds::float8)
WHERE r.id = (
  SELECT q.id FROM contest_integrity_runs q
  WHERE q.status = 'queued' OR (q.status = 'running' AND q.lease_until <= now())
  ORDER BY q.created_at, q.id LIMIT 1 FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: FinishIntegrityRun :execrows
UPDATE contest_integrity_runs
SET status = @status, summary_json = @summary_json, report_json = @report_json,
    error_message = @error_message, finished_at = now(), lease_until = NULL
WHERE id = @id AND status = 'running' AND lease_until = @lease_until;

-- name: ListIntegritySubmissions :many
SELECT id, owner_id, problem_id, language, state, score, created_at, source,
       COALESCE(test_details->>'compiler_output', '')::text AS compiler_output
FROM submissions
WHERE contest_id = @contest_id::uuid AND owner_id IS NOT NULL AND problem_id IS NOT NULL
  AND (sqlc.narg(user_ids)::uuid[] IS NULL OR owner_id = ANY(sqlc.narg(user_ids)::uuid[]))
ORDER BY created_at, id;

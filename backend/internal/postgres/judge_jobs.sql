-- name: ScheduleJudgeJob :one
WITH s AS (
  UPDATE submissions s SET pretests = s.kind = 'contest' AND EXISTS (
    SELECT 1 FROM contests c WHERE c.id = s.contest_id AND c.pretests AND now() < c.end_time)
  WHERE s.id = sqlc.arg(submission_id)::uuid
  RETURNING s.id, s.revision, s.package_id
)
INSERT INTO judge_jobs(id,submission_id,revision,package_id,package_hash)
SELECT sqlc.arg(id)::uuid,s.id,s.revision,p.id,p.package_hash
FROM s JOIN problem_packages p ON p.id=s.package_id
RETURNING *;

-- name: ScheduleJudgeJobs :many
WITH pairs AS (
  SELECT id, submission_id
  FROM unnest(sqlc.arg(ids)::uuid[]) WITH ORDINALITY AS j(id, idx)
  JOIN unnest(sqlc.arg(submission_ids)::uuid[]) WITH ORDINALITY AS s(submission_id, idx) USING (idx)
),
updated AS (
  UPDATE submissions s SET pretests = s.kind = 'contest' AND EXISTS (
    SELECT 1 FROM contests c WHERE c.id = s.contest_id AND c.pretests AND now() < c.end_time)
  FROM pairs p
  WHERE s.id = p.submission_id
  RETURNING p.id AS job_id, s.id AS submission_id, s.revision, s.package_id
),
inserted AS (
  INSERT INTO judge_jobs(id, submission_id, revision, package_id, package_hash)
  SELECT u.job_id, u.submission_id, u.revision, pkg.id, pkg.package_hash
  FROM updated u JOIN problem_packages pkg ON pkg.id = u.package_id
  RETURNING *
),
wake AS (
  SELECT pg_notify('judge_jobs', '')
  WHERE EXISTS (SELECT 1 FROM inserted)
)
SELECT i.* FROM inserted i LEFT JOIN wake ON TRUE;

-- name: ClaimNextJudgeJob :one
UPDATE judge_jobs j
SET state='processing',attempt=j.attempt+1,lease_token=sqlc.arg(lease_token)::uuid,
    deadline_at=now()+interval '30 seconds'
WHERE j.id=(
    SELECT c.id FROM judge_jobs c JOIN submissions s ON s.id=c.submission_id
    WHERE c.state='pending' AND c.available_at<=now() AND c.revision=s.revision AND s.state<>300
    ORDER BY c.created_at
    LIMIT 1
    FOR UPDATE OF c SKIP LOCKED
)
RETURNING j.*;

-- name: RenewJudgeJob :execrows
UPDATE judge_jobs j SET deadline_at=now()+interval '30 seconds'
FROM submissions s
WHERE j.id=sqlc.arg(id)::uuid AND j.lease_token=sqlc.arg(lease_token)::uuid
  AND j.state='processing' AND j.deadline_at>now()
  AND s.id=j.submission_id AND s.revision=j.revision AND s.state<>300;

-- A released job waits so one that keeps failing cannot hold the head of the queue.
-- name: ReleaseJudgeJob :execrows
UPDATE judge_jobs SET state='pending',lease_token=NULL,deadline_at=NULL,available_at=now()+interval '5 seconds'
WHERE id=sqlc.arg(id)::uuid AND lease_token=sqlc.arg(lease_token)::uuid AND state='processing' AND deadline_at>now();

-- name: CompleteJudgeJob :execrows
DELETE FROM judge_jobs j
USING submissions s
WHERE j.id=sqlc.arg(id)::uuid AND j.lease_token=sqlc.arg(lease_token)::uuid
  AND j.submission_id=sqlc.arg(submission_id)::uuid AND j.revision=sqlc.arg(revision)::bigint
  AND j.state='processing' AND j.deadline_at>clock_timestamp()
  AND s.id=j.submission_id AND s.revision=j.revision AND s.state<>300;

-- name: PickStalledJudgeJobs :many
SELECT j.id, j.submission_id, j.revision, j.attempt
FROM judge_jobs j
WHERE j.state = 'processing' AND j.deadline_at < clock_timestamp()
ORDER BY j.deadline_at
LIMIT sqlc.arg(limit_count)::int;

-- name: DeleteStalledJudgeJob :execrows
DELETE FROM judge_jobs
WHERE id = sqlc.arg(id)::uuid AND revision = sqlc.arg(revision)::bigint
  AND state = 'processing' AND deadline_at < clock_timestamp();

-- name: RequeueStalledJudgeJob :execrows
UPDATE judge_jobs
SET state = 'pending', lease_token = NULL, deadline_at = NULL
WHERE id = sqlc.arg(id)::uuid AND revision = sqlc.arg(revision)::bigint
  AND state = 'processing' AND deadline_at < clock_timestamp();

-- name: DeleteObsoleteJudgeJobs :execrows
WITH pending AS MATERIALIZED (
  SELECT id, submission_id, revision FROM judge_jobs WHERE state = 'pending'
)
DELETE FROM judge_jobs j
USING pending p
WHERE j.id = p.id
  AND j.state = 'pending'
  AND NOT EXISTS (
    SELECT 1 FROM submissions s
    WHERE s.id = p.submission_id AND s.revision = p.revision AND s.state <> 300
  );

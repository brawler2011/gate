-- name: UpsertWorkerHeartbeat :exec
INSERT INTO workers (id, hostname, mode, ready, reasons, judge_image_digest, concurrency, started_at, last_seen_at)
VALUES (
    sqlc.arg(id)::uuid,
    sqlc.arg(hostname)::text,
    sqlc.arg(mode)::text,
    sqlc.arg(ready)::boolean,
    sqlc.arg(reasons)::text[],
    sqlc.arg(judge_image_digest)::text,
    sqlc.arg(concurrency)::int,
    now(),
    now()
)
ON CONFLICT (id) DO UPDATE SET
    ready = EXCLUDED.ready,
    reasons = EXCLUDED.reasons,
    last_seen_at = now();

-- name: DeleteWorkerHeartbeat :exec
DELETE FROM workers
WHERE id = sqlc.arg(id)::uuid;

-- name: PruneStaleWorkers :exec
DELETE FROM workers
WHERE last_seen_at < now() - interval '1 hour';

-- name: ListActiveWorkers :many
SELECT id, hostname, mode, ready, reasons, judge_image_digest, concurrency, started_at, last_seen_at
FROM workers
WHERE last_seen_at >= now() - make_interval(secs => sqlc.arg(stale_after_seconds)::double precision)
ORDER BY started_at, id;

-- name: HasReadyWorker :one
SELECT EXISTS (
    SELECT 1
    FROM workers
    WHERE ready
      AND last_seen_at >= now() - make_interval(secs => sqlc.arg(stale_after_seconds)::double precision)
)::boolean AS ready;

-- name: GetQueueStatus :one
SELECT
    (SELECT count(*)::bigint FROM judge_jobs WHERE state = 'pending') AS judge_pending,
    (SELECT count(*)::bigint FROM judge_jobs WHERE state = 'processing') AS judge_running,
    COALESCE((SELECT GREATEST(0, EXTRACT(EPOCH FROM (now() - min(created_at)))) FROM judge_jobs WHERE state = 'pending'), -1)::double precision AS judge_oldest_pending_seconds,
    (SELECT count(*)::bigint FROM problem_builds WHERE state = 'queued') AS build_pending,
    (SELECT count(*)::bigint FROM problem_builds WHERE state = 'running') AS build_running,
    COALESCE((SELECT GREATEST(0, EXTRACT(EPOCH FROM (now() - min(created_at)))) FROM problem_builds WHERE state = 'queued'), -1)::double precision AS build_oldest_pending_seconds;

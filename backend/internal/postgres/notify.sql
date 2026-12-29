-- name: NotifyEvents :exec
SELECT pg_notify('gate_events', sqlc.arg(payload)::text);

-- name: NotifyEventsBatch :exec
SELECT pg_notify('gate_events', payload)
FROM unnest(sqlc.arg(payloads)::text[]) AS payload;

-- name: ListenEvents :exec
LISTEN gate_events;

-- name: WakeJudgeWorkers :exec
SELECT pg_notify('judge_jobs', '');

-- name: ListenJudgeJobs :exec
LISTEN judge_jobs;

-- name: WakeBookletWorkers :exec
SELECT pg_notify('contest_booklets', '');

-- name: ListenBooklets :exec
LISTEN contest_booklets;

-- name: ListenAccess :exec
LISTEN gate_access;

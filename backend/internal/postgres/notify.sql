-- name: NotifyEvents :exec
SELECT pg_notify('gate_events', sqlc.arg(payload)::text);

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

-- name: ObserverAccess :many
WITH watched AS (
  SELECT unnest(sqlc.arg(sessions)::uuid[])::uuid AS session_id,
         unnest(sqlc.arg(viewers)::uuid[])::uuid AS viewer_id,
         unnest(sqlc.arg(contests)::uuid[])::uuid AS contest_id
)
SELECT w.session_id, w.viewer_id, w.contest_id, s.expires_at AS session_expires_at,
       s.created_at AS session_created_at, u.expires_at AS account_expires_at,
       coalesce(u.role::text, '')::text AS user_role, c.updated_at AS contest_updated_at,
       coalesce((SELECT a.role::text FROM contest_access a
                 WHERE a.contest_id = c.id AND a.user_id = w.viewer_id), '')::text AS contest_role,
       r.started_at AS run_start, r.finished_at AS run_finished, r.ends_at AS run_end
FROM watched w
LEFT JOIN sessions s ON s.id = w.session_id AND s.user_id = w.viewer_id
LEFT JOIN users u ON u.id = s.user_id
LEFT JOIN contests c ON c.id = w.contest_id
LEFT JOIN contest_virtual_runs r ON r.contest_id = c.id AND r.user_id = w.viewer_id;

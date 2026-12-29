
-- name: CreateContest :one
INSERT INTO contests (id, organization_id, folder_id, visibility, title, login, description, start_time, end_time)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (organization_id, lower(login)) DO NOTHING
RETURNING id;

-- name: GetContestByID :one
SELECT sqlc.embed(c), o.login as org_login
FROM contests c
JOIN organizations o ON c.organization_id = o.id
WHERE c.id = $1;

-- name: GetContestByLogin :one
SELECT sqlc.embed(c), o.login as org_login
FROM contests c
JOIN organizations o ON c.organization_id = o.id
WHERE c.organization_id = $1 AND LOWER(c.login) = LOWER($2);

-- name: GetContestByOrgLoginAndContestLogin :one
SELECT sqlc.embed(c), o.login as org_login
FROM contests c
JOIN organizations o ON c.organization_id = o.id
WHERE LOWER(o.login) = LOWER($1) AND LOWER(c.login) = LOWER($2);

-- name: GetContestIDByOrgLoginAndContestLogin :one
SELECT c.id
FROM contests c
JOIN organizations o ON c.organization_id = o.id
WHERE LOWER(o.login) = LOWER($1) AND LOWER(c.login) = LOWER($2);





-- name: UpdateContest :exec
UPDATE contests
SET login = COALESCE(sqlc.narg('login'), login),
    title = COALESCE(sqlc.narg('title'), title),
    place = COALESCE(sqlc.narg('place'), place),
    description = COALESCE(sqlc.narg('description'), description),
    visibility = COALESCE(sqlc.narg('visibility'), visibility),
    join_policy = COALESCE(sqlc.narg('join_policy'), join_policy),
    scoreboard_during = COALESCE(sqlc.narg('scoreboard_during'), scoreboard_during),
    scoreboard_after = COALESCE(sqlc.narg('scoreboard_after'), scoreboard_after),
    submissions_during = COALESCE(sqlc.narg('submissions_during'), submissions_during),
    submissions_after = COALESCE(sqlc.narg('submissions_after'), submissions_after),
    sources_during = COALESCE(sqlc.narg('sources_during'), sources_during),
    sources_after = COALESCE(sqlc.narg('sources_after'), sources_after),
    reports_during = COALESCE(sqlc.narg('reports_during'), reports_during),
    reports_after = COALESCE(sqlc.narg('reports_after'), reports_after),
    tutorials_during = COALESCE(sqlc.narg('tutorials_during'), tutorials_during),
    tutorials_after = COALESCE(sqlc.narg('tutorials_after'), tutorials_after),
    pdfs = COALESCE(sqlc.narg('pdfs'), pdfs),
    feedback_during = COALESCE(sqlc.narg('feedback_during'), feedback_during),
    feedback_after = COALESCE(sqlc.narg('feedback_after'), feedback_after),
    freeze_status = COALESCE(sqlc.narg('freeze_status'), freeze_status),
    freeze_duration_minutes = CASE WHEN sqlc.arg('freeze_duration_set')::boolean THEN sqlc.narg('freeze_duration_minutes')::integer ELSE freeze_duration_minutes END,
    freeze_hides_attempts = COALESCE(sqlc.narg('freeze_hides_attempts'), freeze_hides_attempts),
    unfreeze_time = CASE WHEN sqlc.arg('unfreeze_time_set')::boolean THEN sqlc.narg('unfreeze_time')::timestamptz ELSE unfreeze_time END,
    hide_statements = COALESCE(sqlc.narg('hide_statements'), hide_statements),
    allow_clarifications = COALESCE(sqlc.narg('allow_clarifications'), allow_clarifications),
    enable_drafts = COALESCE(sqlc.narg('enable_drafts'), enable_drafts),
    enable_upsolving = COALESCE(sqlc.narg('enable_upsolving'), enable_upsolving),
    allow_virtual = COALESCE(sqlc.narg('allow_virtual'), allow_virtual),
    pretests = COALESCE(sqlc.narg('pretests'), pretests),
    score_policy = COALESCE(sqlc.narg('score_policy'), score_policy),
    try_limit = COALESCE(sqlc.narg('try_limit'), try_limit),
    ignore_ce = COALESCE(sqlc.narg('ignore_ce'), ignore_ce),
    show_last_accepted = COALESCE(sqlc.narg('show_last_accepted'), show_last_accepted),
    penalty = CASE
      WHEN sqlc.arg('penalty_set')::boolean THEN sqlc.narg('penalty')::integer
      WHEN sqlc.narg('ranking')::text <> ranking THEN NULL
      ELSE penalty END,
    ranking = COALESCE(sqlc.narg('ranking'), ranking),
    tie_break = COALESCE(sqlc.narg('tie_break'), tie_break),
    languages = COALESCE(sqlc.narg('languages')::text[], languages),
    folder_id = CASE WHEN sqlc.arg('folder_id_set')::boolean THEN sqlc.narg('folder_id')::uuid ELSE folder_id END,
    start_time = CASE WHEN sqlc.arg('start_time_set')::boolean THEN sqlc.narg('start_time')::timestamptz ELSE start_time END,
    end_time = CASE WHEN sqlc.arg('end_time_set')::boolean THEN sqlc.narg('end_time')::timestamptz ELSE end_time END
WHERE id = $1
RETURNING pg_notify('gate_access', CASE WHEN sqlc.narg('visibility')::contest_visibility IS NOT NULL
 OR sqlc.narg('join_policy')::join_policy IS NOT NULL OR sqlc.narg('enable_upsolving')::boolean IS NOT NULL
 OR sqlc.arg('folder_id_set')::boolean
 THEN 'contest:' ELSE 'phase:' END || id);

-- name: DeleteContest :exec
DELETE FROM contests WHERE id = $1
RETURNING pg_notify('gate_access', 'contest:' || id);


-- name: AddContestMember :exec
INSERT INTO contest_members (contest_id, user_id, role)
VALUES ($1, $2, $3)
RETURNING pg_notify('gate_access', 'user:' || user_id),
          pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: ListContestOwners :many
SELECT user_id FROM contest_members WHERE contest_id = $1 AND role = 'owner' ORDER BY user_id;

-- name: GetContestMember :one
SELECT cm.*, u.username
FROM contest_members cm
JOIN users u ON u.id = cm.user_id
WHERE cm.contest_id = $1 AND cm.user_id = $2;

-- name: ListContestMembers :many
SELECT cm.*, u.username, u.email, om.display_name
FROM contest_members cm
JOIN users u ON cm.user_id = u.id
JOIN contests c ON c.id = cm.contest_id
LEFT JOIN organization_members om ON om.organization_id = c.organization_id AND om.user_id = cm.user_id
WHERE cm.contest_id = sqlc.arg('contest_id')::uuid
ORDER BY cm.created_at, cm.user_id
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountContestMembers :one
SELECT COUNT(*) FROM contest_members WHERE contest_id = $1;

-- name: UpdateContestMemberRole :exec
UPDATE contest_members
SET role = $3
WHERE contest_id = $1 AND user_id = $2
RETURNING pg_notify('gate_access', 'user:' || user_id),
          pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: RemoveContestMember :exec
DELETE FROM contest_members
WHERE contest_id = $1 AND user_id = $2
RETURNING pg_notify('gate_access', 'user:' || user_id),
          pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: ListUserContestMemberships :many
SELECT contest_id, role
FROM contest_members
WHERE user_id = $1;

-- name: AddContestMemberIfNotExists :exec
INSERT INTO contest_members (contest_id, user_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (contest_id, user_id) DO NOTHING
RETURNING pg_notify('gate_access', 'user:' || user_id),
          pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: AddContestMembersIfNotExists :exec
INSERT INTO contest_members (contest_id, user_id, role)
SELECT c.contest_id, sqlc.arg('user_id')::uuid, sqlc.arg('role')::contest_role
FROM unnest(sqlc.arg('contest_ids')::uuid[]) AS c(contest_id)
ON CONFLICT (contest_id, user_id) DO NOTHING
RETURNING pg_notify('gate_access', 'user:' || user_id),
          pg_notify('gate_access', 'scoreboard_data:' || contest_id);



-- name: AddContestProblem :exec
INSERT INTO contest_problems (contest_id, problem_id, package_id, ordinal)
VALUES ($1, $2, $3, (SELECT COALESCE(MAX(ordinal), 0) + 1 FROM contest_problems WHERE contest_id = $1))
ON CONFLICT (contest_id, problem_id) DO UPDATE SET package_id = EXCLUDED.package_id
RETURNING pg_notify('gate_access', 'scoreboard:' || contest_id);

-- name: GetContestProblem :one
SELECT cp.*, pp.title, pp.type, pp.grading, COALESCE(pp.max_score, cp.points)::numeric AS max_score, pp.time_limit_ms, pp.memory_limit_mb, pp.input_file, pp.output_file, pp.languages, (pp.files_object_id IS NOT NULL)::boolean AS files, pp.created_at AS problem_updated_at
FROM contest_problems cp
JOIN problem_packages pp ON cp.package_id = pp.id
WHERE cp.contest_id = $1 AND cp.problem_id = $2;

-- name: ListContestProblems :many
SELECT cp.*, pp.title, pp.type, pp.grading, COALESCE(pp.max_score, cp.points)::numeric AS max_score, pp.time_limit_ms, pp.memory_limit_mb, pp.input_file, pp.output_file, pp.languages, (pp.files_object_id IS NOT NULL)::boolean AS files, pp.created_at AS problem_updated_at
FROM contest_problems cp
JOIN problem_packages pp ON cp.package_id = pp.id
WHERE cp.contest_id = $1
ORDER BY cp.ordinal;

-- name: ReorderContestProblems :exec
WITH updated AS (
  UPDATE contest_problems AS cp
  SET ordinal = o.ordinal
  FROM unnest(sqlc.arg(problem_ids)::uuid[]) WITH ORDINALITY AS p(problem_id, idx)
  JOIN unnest(sqlc.arg(ordinals)::int[]) WITH ORDINALITY AS o(ordinal, idx) USING (idx)
  WHERE cp.contest_id = sqlc.arg(contest_id)::uuid AND cp.problem_id = p.problem_id
  RETURNING cp.contest_id
)
SELECT pg_notify('gate_access', 'scoreboard:' || contest_id)
FROM (SELECT DISTINCT contest_id FROM updated) u;

-- name: UpdateContestProblemPackage :exec
UPDATE contest_problems
SET package_id = $3
WHERE contest_id = $1 AND problem_id = $2
RETURNING pg_notify('gate_access', 'scoreboard:' || contest_id);

-- name: UpdateContestProblemSettings :execrows
UPDATE contest_problems
SET points = COALESCE(sqlc.narg('points')::numeric, points),
    bonus = COALESCE(sqlc.narg('bonus')::numeric, bonus),
    status = COALESCE(sqlc.narg('status')::contest_problem_status, status)
WHERE contest_id = $1 AND problem_id = $2
RETURNING pg_notify('gate_access', CASE WHEN sqlc.narg('status')::contest_problem_status IS NOT NULL THEN 'contest:' ELSE 'scoreboard:' END || contest_id);

-- name: RemoveContestProblem :exec
DELETE FROM contest_problems
WHERE contest_id = $1 AND problem_id = $2
RETURNING pg_notify('gate_access', 'scoreboard:' || contest_id);




-- name: ListContestParticipants :many
SELECT cm.user_id, u.username, om.display_name
FROM contest_members cm
JOIN users u ON cm.user_id = u.id
JOIN contests c ON c.id = cm.contest_id
LEFT JOIN organization_members om ON om.organization_id = c.organization_id AND om.user_id = cm.user_id
WHERE cm.contest_id = $1 AND cm.role = 'participant';

-- name: GetScoreboardSubmissions :many
SELECT s.owner_id, s.problem_id, s.package_id, s.pretests, s.state, s.score, s.created_at,
       CASE WHEN sqlc.arg('include_subtasks')::boolean THEN s.subtask_scores END::bigint[] AS subtask_scores
FROM submissions s
WHERE s.contest_id = sqlc.arg('contest_id')::uuid AND s.kind = sqlc.arg('kind')
  AND s.owner_id IS NOT NULL AND s.problem_id IS NOT NULL
  AND (sqlc.narg('owner_id')::uuid IS NULL OR s.owner_id = sqlc.narg('owner_id')::uuid)
ORDER BY s.owner_id, s.problem_id, s.created_at, s.id;

-- name: CreateContestUserProblemBlock :exec
INSERT INTO contest_user_problem_blocks (contest_id, user_id, problem_id, reason, created_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (contest_id, user_id, problem_id)
DO UPDATE SET
    reason = EXCLUDED.reason,
    created_by = EXCLUDED.created_by,
    created_at = NOW();

-- name: DeleteContestUserProblemBlock :exec
DELETE FROM contest_user_problem_blocks
WHERE contest_id = $1 AND user_id = $2 AND problem_id = $3;

-- name: GetContestUserProblemBlock :one
SELECT contest_id, user_id, problem_id, reason, created_by, created_at
FROM contest_user_problem_blocks
WHERE contest_id = $1 AND user_id = $2 AND problem_id = $3;

-- name: ListContestUserProblemBlocks :many
SELECT contest_id, user_id, problem_id, reason, created_by, created_at
FROM contest_user_problem_blocks
WHERE contest_id = $1 AND (sqlc.narg('user_id')::uuid IS NULL OR user_id = sqlc.narg('user_id')::uuid);

-- name: CreateVirtualRun :exec
INSERT INTO contest_virtual_runs (contest_id, user_id, started_at, ends_at) VALUES ($1, $2, $3, $4)
RETURNING pg_notify('gate_access', 'user:' || user_id),
          pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: FinishVirtualRun :exec
UPDATE contest_virtual_runs SET finished_at = sqlc.arg('finished_at')::timestamptz
WHERE contest_id = $1 AND user_id = $2 AND finished_at IS NULL AND ends_at > sqlc.arg('finished_at')::timestamptz
RETURNING pg_notify('gate_access', 'user:' || user_id),
          pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: ListVirtualRuns :many
SELECT r.user_id, u.username, om.display_name, r.started_at, r.ends_at, r.finished_at
FROM contest_virtual_runs r JOIN users u ON u.id = r.user_id
JOIN contests c ON c.id = r.contest_id
LEFT JOIN organization_members om ON om.organization_id = c.organization_id AND om.user_id = r.user_id
WHERE r.contest_id = $1
  AND (sqlc.narg('user_id')::uuid IS NULL OR r.user_id = sqlc.narg('user_id')::uuid);

-- name: CountAttempts :one
SELECT count(*) FROM submissions
WHERE contest_id = $1 AND owner_id = $2 AND problem_id = $3 AND kind = $4
  AND state <> sqlc.arg('internal_error')::integer
  AND (NOT sqlc.arg('ignore_ce')::boolean OR state <> sqlc.arg('ce')::integer);

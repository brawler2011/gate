
-- name: ListDirectProblemAccess :many
SELECT r.id, r.title, COALESCE(m.role::text, CASE WHEN t.team_id IS NOT NULL THEN 'viewer' END, '')::text AS direct_role
FROM problem_catalog r
LEFT JOIN problem_members m ON NOT sqlc.arg(is_team)::boolean AND m.problem_id = r.id AND m.user_id = sqlc.arg(target_id)::uuid
LEFT JOIN problem_teams t ON sqlc.arg(is_team)::boolean AND t.problem_id = r.id AND t.team_id = sqlc.arg(target_id)::uuid
WHERE r.organization_id = sqlc.arg(org_id)::uuid AND strpos(lower(r.title), lower(sqlc.arg(search)::text)) > 0
ORDER BY (m.user_id IS NULL AND t.team_id IS NULL), r.title, r.id
LIMIT 51 OFFSET sqlc.arg(skip_rows)::bigint;

-- name: GrantProblemUserAccess :execrows
INSERT INTO problem_members (problem_id, user_id, role)
SELECT r.id, $2, 'viewer' FROM problems r WHERE r.id = $1 AND r.organization_id = $3
ON CONFLICT DO NOTHING;

-- name: RevokeProblemUserAccess :execrows
DELETE FROM problem_members g USING problems r
WHERE g.problem_id = $1 AND g.user_id = $2 AND r.id = g.problem_id AND r.organization_id = $3 AND g.role = 'viewer';

-- name: GrantProblemTeamAccess :execrows
INSERT INTO problem_teams (problem_id, team_id, organization_id)
SELECT r.id, $2, r.organization_id FROM problems r WHERE r.id = $1 AND r.organization_id = $3
ON CONFLICT DO NOTHING;

-- name: RevokeProblemTeamAccess :execrows
DELETE FROM problem_teams g USING problems r
WHERE g.problem_id = $1 AND g.team_id = $2 AND r.id = g.problem_id AND r.organization_id = $3;

-- name: ListDirectContestAccess :many
SELECT r.id, r.title, r.login, r.visibility, r.start_time, r.end_time, COALESCE(m.role::text, t.role::text, '')::text AS direct_role
FROM contests r
LEFT JOIN contest_members m ON NOT sqlc.arg(is_team)::boolean AND m.contest_id = r.id AND m.user_id = sqlc.arg(target_id)::uuid
LEFT JOIN contest_teams t ON sqlc.arg(is_team)::boolean AND t.contest_id = r.id AND t.team_id = sqlc.arg(target_id)::uuid
WHERE r.organization_id = sqlc.arg(org_id)::uuid AND strpos(lower(r.title), lower(sqlc.arg(search)::text)) > 0
ORDER BY (m.user_id IS NULL AND t.team_id IS NULL), r.title, r.id
LIMIT 51 OFFSET sqlc.arg(skip_rows)::bigint;

-- name: GrantContestUserAccess :execrows
INSERT INTO contest_members (contest_id, user_id, role)
SELECT r.id, $2, 'participant' FROM contests r WHERE r.id = $1 AND r.organization_id = $3
ON CONFLICT DO NOTHING
RETURNING pg_notify('gate_access', 'user:' || user_id), pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: RevokeContestUserAccess :execrows
DELETE FROM contest_members g USING contests r
WHERE g.contest_id = $1 AND g.user_id = $2 AND r.id = g.contest_id AND r.organization_id = $3 AND g.role = 'participant'
RETURNING pg_notify('gate_access', 'user:' || user_id), pg_notify('gate_access', 'scoreboard_data:' || contest_id);

-- name: GrantContestTeamAccess :execrows
INSERT INTO contest_teams (contest_id, team_id, organization_id, role)
SELECT r.id, $2, r.organization_id, 'participant' FROM contests r WHERE r.id = $1 AND r.organization_id = $3
ON CONFLICT DO NOTHING
RETURNING pg_notify('gate_access', 'contest:' || contest_id);

-- name: RevokeContestTeamAccess :execrows
DELETE FROM contest_teams g USING contests r
WHERE g.contest_id = $1 AND g.team_id = $2 AND r.id = g.contest_id AND r.organization_id = $3
  AND (g.role = 'participant' OR (sqlc.arg(include_moderator)::boolean AND g.role = 'moderator'))
RETURNING pg_notify('gate_access', 'contest:' || contest_id);

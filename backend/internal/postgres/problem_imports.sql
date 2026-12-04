-- name: CreateProblemImport :exec
INSERT INTO problem_imports (id, organization_id, user_id, archive_name, stages, lease_until)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: UpdateProblemImport :exec
UPDATE problem_imports
SET status = $2, stages = $3, error = $4, problem_ids = $5, lease_until = $6,
    finished_at = CASE WHEN $2 = 'running' THEN NULL ELSE now() END
WHERE id = $1 AND status = 'running';

-- name: GetProblemImport :one
SELECT i.*, (i.status = 'running' AND i.lease_until < now())::boolean AS interrupted
FROM problem_imports i
WHERE i.id = $1;

-- name: ListImportedProblems :many
SELECT d.problem_id, d.title
FROM unnest(sqlc.arg(ids)::uuid[]) WITH ORDINALITY AS i(id, position)
JOIN problem_drafts d ON d.problem_id = i.id
ORDER BY i.position;

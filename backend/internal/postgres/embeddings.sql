-- name: PendingEmbedding :one
SELECT e.problem_id, e.generation, d.title, left(d.search_body, 4096)::text AS body
FROM problem_embeddings e JOIN problem_drafts d ON d.problem_id=e.problem_id
WHERE e.embedding IS NULL ORDER BY e.generation LIMIT 1;

-- name: StoreEmbedding :exec
UPDATE problem_embeddings SET embedding=sqlc.arg(value)::text::vector
WHERE problem_id=sqlc.arg(problem_id) AND generation=sqlc.arg(generation) AND embedding IS NULL;

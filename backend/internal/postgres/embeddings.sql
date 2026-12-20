-- name: PendingEmbedding :one
WITH candidate AS (
    SELECT problem_id FROM problem_embeddings
    WHERE embedding IS NULL AND available_at <= now()
    ORDER BY available_at, generation LIMIT 1 FOR UPDATE SKIP LOCKED
), claimed AS (
    -- Longer than the encoder timeout. A crashed worker leaves a retryable job.
    UPDATE problem_embeddings e SET available_at = now() + interval '30 seconds', generation = uuidv7()
    FROM candidate c WHERE e.problem_id = c.problem_id
    RETURNING e.problem_id, e.generation
)
SELECT c.problem_id, c.generation, d.title, left(d.search_body, 4096)::text AS body
FROM claimed c JOIN problem_drafts d ON d.problem_id=c.problem_id;

-- name: StoreEmbedding :exec
UPDATE problem_embeddings SET embedding=sqlc.arg(value)::text::vector
WHERE problem_id=sqlc.arg(problem_id) AND generation=sqlc.arg(generation) AND embedding IS NULL;

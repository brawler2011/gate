-- +goose Up
-- Indexes for object/package GC, submission listing, problem search, builds, users, and folders.
CREATE INDEX problem_drafts_object_ids_idx ON problem_drafts USING gin (object_ids);
CREATE INDEX problem_builds_input_objects_idx ON problem_builds USING gin ((snapshot -> 'input_objects') jsonb_path_ops);
CREATE INDEX problem_builds_problem_created_idx ON problem_builds (problem_id, created_at DESC, id DESC);
CREATE INDEX submissions_package_id_idx ON submissions (package_id) WHERE package_id IS NOT NULL;
CREATE INDEX judge_jobs_package_id_idx ON judge_jobs (package_id) WHERE package_id IS NOT NULL;
CREATE INDEX submissions_contest_created_idx ON submissions (contest_id, created_at DESC, id DESC) WHERE contest_id IS NOT NULL;
CREATE INDEX submissions_owner_created_idx ON submissions (owner_id, created_at DESC, id DESC) WHERE owner_id IS NOT NULL;
CREATE INDEX problem_drafts_search_tags_idx ON problem_drafts USING gin (search_tags);
CREATE INDEX problem_embeddings_hnsw_idx ON problem_embeddings USING hnsw (embedding vector_cosine_ops) WHERE embedding IS NOT NULL;
CREATE INDEX users_email_lower_idx ON users (lower((email)::text)) WHERE email IS NOT NULL;
CREATE INDEX users_created_at_idx ON users (created_at DESC, id DESC);
CREATE INDEX contest_folders_parent_id_idx ON contest_folders (parent_id) WHERE parent_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS contest_folders_parent_id_idx;
DROP INDEX IF EXISTS users_created_at_idx;
DROP INDEX IF EXISTS users_email_lower_idx;
DROP INDEX IF EXISTS problem_embeddings_hnsw_idx;
DROP INDEX IF EXISTS problem_drafts_search_tags_idx;
DROP INDEX IF EXISTS submissions_owner_created_idx;
DROP INDEX IF EXISTS submissions_contest_created_idx;
DROP INDEX IF EXISTS judge_jobs_package_id_idx;
DROP INDEX IF EXISTS submissions_package_id_idx;
DROP INDEX IF EXISTS problem_builds_problem_created_idx;
DROP INDEX IF EXISTS problem_builds_input_objects_idx;
DROP INDEX IF EXISTS problem_drafts_object_ids_idx;

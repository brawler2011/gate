-- +goose Up
-- Indexes for object/package GC, submission listing, problem search, builds, users, sessions, and folders.
CREATE INDEX problem_drafts_object_ids_idx ON problem_drafts USING gin (object_ids);
CREATE INDEX problem_builds_input_objects_idx ON problem_builds USING gin ((snapshot -> 'input_objects') jsonb_path_ops);
CREATE INDEX problem_builds_problem_created_idx ON problem_builds (problem_id, created_at DESC, id DESC);
CREATE INDEX submissions_package_id_idx ON submissions (package_id) WHERE package_id IS NOT NULL;
CREATE INDEX judge_jobs_package_id_idx ON judge_jobs (package_id) WHERE package_id IS NOT NULL;
CREATE INDEX submissions_contest_created_idx ON submissions (contest_id, created_at DESC, id DESC) WHERE contest_id IS NOT NULL;
CREATE INDEX submissions_owner_created_idx ON submissions (owner_id, created_at DESC, id DESC) WHERE owner_id IS NOT NULL;
CREATE INDEX problem_drafts_search_tags_idx ON problem_drafts USING gin (search_tags);
CREATE INDEX problem_embeddings_hnsw_idx ON problem_embeddings USING hnsw (embedding vector_cosine_ops) WHERE embedding IS NOT NULL;
CREATE UNIQUE INDEX users_email_lower_idx ON users (lower((email)::text)) WHERE email IS NOT NULL;
CREATE INDEX users_created_at_idx ON users (created_at DESC, id DESC);
CREATE INDEX contest_folders_parent_id_idx ON contest_folders (parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

-- Drop dead, duplicate, or low-selectivity indexes and tighten partial indexes.
DROP INDEX IF EXISTS submissions_scoreboard_state_idx;
DROP INDEX IF EXISTS submissions_owner_id_idx;
DROP INDEX IF EXISTS submissions_state_idx;
DROP INDEX IF EXISTS contest_user_problem_blocks_contest_idx;
DROP INDEX IF EXISTS users_expires_at_idx;
DROP INDEX IF EXISTS users_email_idx;
DROP INDEX IF EXISTS problems_visibility_idx;
DROP INDEX IF EXISTS contests_visibility_idx;

DROP INDEX IF EXISTS users_claimed_by_user_id_idx;
CREATE INDEX users_claimed_by_user_id_idx ON users (claimed_by_user_id) WHERE claimed_by_user_id IS NOT NULL;

DROP INDEX IF EXISTS notifications_user_unread_idx;
CREATE INDEX notifications_user_unread_idx ON notifications (user_id, created_at DESC) WHERE is_read = false;

-- +goose Down
DROP INDEX IF EXISTS notifications_user_unread_idx;
CREATE INDEX notifications_user_unread_idx ON notifications USING btree (user_id, is_read, created_at DESC);

DROP INDEX IF EXISTS users_claimed_by_user_id_idx;
CREATE INDEX users_claimed_by_user_id_idx ON users USING btree (claimed_by_user_id);

CREATE INDEX contests_visibility_idx ON contests USING btree (visibility);
CREATE INDEX problems_visibility_idx ON problems USING btree (visibility);
CREATE UNIQUE INDEX users_email_idx ON users USING btree (email) WHERE (email IS NOT NULL);
CREATE INDEX users_expires_at_idx ON users USING btree (expires_at);
CREATE INDEX contest_user_problem_blocks_contest_idx ON contest_user_problem_blocks USING btree (contest_id);
CREATE INDEX submissions_state_idx ON submissions USING btree (state);
CREATE INDEX submissions_owner_id_idx ON submissions USING btree (owner_id);
CREATE INDEX submissions_scoreboard_state_idx ON submissions USING btree (contest_id, owner_id, state, created_at) WHERE ((contest_id IS NOT NULL) AND (owner_id IS NOT NULL));

DROP INDEX IF EXISTS sessions_expires_at_idx;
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

-- +goose Up
CREATE TABLE contest_integrity_settings (
    contest_id uuid PRIMARY KEY REFERENCES contests(id) ON DELETE CASCADE,
    contest_format text NOT NULL DEFAULT 'onsite' CHECK (contest_format IN ('onsite', 'online')),
    priority_min_score double precision NOT NULL DEFAULT 0 CHECK (priority_min_score >= 0),
    priority_min_solved integer NOT NULL DEFAULT 1 CHECK (priority_min_solved >= 0),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE contest_reference_solutions (
    id uuid PRIMARY KEY,
    contest_id uuid NOT NULL REFERENCES contests(id) ON DELETE CASCADE,
    problem_id uuid NOT NULL REFERENCES problems(id) ON DELETE CASCADE,
    label text NOT NULL,
    source_kind text NOT NULL DEFAULT 'ai' CHECK (source_kind IN ('ai', 'author', 'template')),
    language text NOT NULL,
    code text NOT NULL,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX contest_reference_solutions_contest_idx ON contest_reference_solutions (contest_id, created_at DESC);

CREATE TABLE contest_integrity_runs (
    id uuid PRIMARY KEY,
    contest_id uuid NOT NULL REFERENCES contests(id) ON DELETE CASCADE,
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'completed', 'failed')),
    contest_format text NOT NULL DEFAULT 'onsite' CHECK (contest_format IN ('onsite', 'online')),
    priority_min_score double precision NOT NULL DEFAULT 0,
    priority_min_solved integer NOT NULL DEFAULT 1,
    summary_json jsonb NOT NULL DEFAULT '{}'::jsonb,
    report_json jsonb,
    error_message text,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    finished_at timestamptz,
    lease_until timestamptz
);
CREATE INDEX contest_integrity_runs_contest_idx ON contest_integrity_runs (contest_id, created_at DESC);
CREATE INDEX contest_integrity_runs_claim_idx ON contest_integrity_runs (status, lease_until)
    WHERE status IN ('queued', 'running');

-- +goose Down
DROP TABLE contest_integrity_runs;
DROP TABLE contest_reference_solutions;
DROP TABLE contest_integrity_settings;

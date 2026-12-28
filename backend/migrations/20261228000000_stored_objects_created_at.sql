-- +goose Up
ALTER TABLE stored_objects
    ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE stored_objects
    DROP COLUMN created_at;

-- +goose Up
DROP TABLE IF EXISTS schema_hash;

-- +goose Down
-- Legacy reset-policy table; intentionally not recreated.

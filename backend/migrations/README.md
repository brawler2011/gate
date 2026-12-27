# Migrations

Gate uses incremental, non-destructive [Goose](https://pressly.github.io/goose/) migrations.

## Adding a migration

1. Never edit a migration that has already been applied to production (`20261112000000_init.sql` or any later file).
2. Add a new timestamped SQL file in this directory: `YYYYMMDDHHMMSS_<description>.sql` with `-- +goose Up` (and `-- +goose Down` when reversible).
3. Keep migrations backward-compatible with the currently running release whenever possible so deploys and rollbacks stay safe.
4. Run `task gen` so `sqlc` regenerates queries against the updated schema.

`backend -migrate` (used by `deploy.yml` and local `task be:migrate`) applies only pending migrations and preserves all PostgreSQL and S3 data.

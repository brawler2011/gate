# Backend tasks

- [x] Migrate from `github.com/google/uuid` to Go 1.27's standard `uuid` package.
  Update the nullable and non-nullable UUID overrides in `sqlc.yaml` and remove
  `format/stdlib_uuid` from the disabled features in `ogen.yaml` together so
  generated API and database types stay compatible. Regenerate with `task gen`,
  migrate callers, and verify PostgreSQL NULL handling and JSON round trips.
  Run `go mod tidy`, `task check`, and `task be:test:integration`.

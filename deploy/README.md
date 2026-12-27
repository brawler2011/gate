# Deployment

Gate runs on Docker Compose.

## Layout

- `local/`: Docker Compose file, backend config, and `.env.example` for `task infra:up` and `task dev`.
- `prod/`: Docker Compose file, Caddyfile, and backend config deployed to `/opt/gate` on the server.
- `strict-judging.md`: host setup for repeatable judging on dedicated bare-metal cores.

## Server

Prepare a server once:

1. Install Docker Engine with the Compose plugin.
2. Create the deploy user (for example `deployer`) and add it to the `docker` group; grant `/opt/gate` ownership to it.
3. Point DNS for `<DOMAIN>`, `metrics.<DOMAIN>`, and `logs.<DOMAIN>` (from the `DOMAIN` environment variable) to the server and allow ports 22, 80, and 443 (Caddy terminates TLS with Let's Encrypt).

On each release, GitHub Actions uploads `prod/compose.yaml`, `prod/config.yaml`, `prod/Caddyfile`, `prod/backup.sh`, `prod/restore.sh`, and `.env` to `/opt/gate`, pulls the promoted `ghcr.io` images (public, no registry login needed), runs `backend -migrate`, and applies `docker compose up -d --remove-orphans`.

See [migrations](../backend/migrations/README.md) before changing the schema. If migration fails, `docker compose up` does not run. To roll back, run Deploy Production with an earlier commit SHA.

## Problem search

Both stacks use ParadeDB with pgvector. Text and tag searches work as soon as the draft is saved. Similarity recommendations require a signed-in reader and indexed drafts. On first start the encoder downloads the pinned EmbeddingGemma files from Hugging Face and verifies their hashes before using the persistent `encoder-weights` volume.

The API starts independently. While the encoder is unavailable, recommendation requests fall back to text search and return `semantic: false`. Indexing resumes automatically. After changing the model or input format, stop the old workers and run the following against the Gate database to invalidate existing vectors and queue a rebuild.

```sql
UPDATE problem_embeddings SET embedding = NULL, generation = uuidv7(), available_at = now();
```

## Disk space

PostgreSQL, SeaweedFS, and container images share the host filesystem. SeaweedFS stops volume writes when free space drops below `-volume.minFreeSpace=5GiB` in `prod/compose.yaml`. Disk checks are periodic, so leave headroom for uploads and image pulls.

## GitHub secrets and variables

| Name | Kind | Value |
|---|---|---|
| `SSH_HOST`, `SSH_USER`, `SSH_KEY` | repository secrets | SSH access as the deploy user |
| `SSH_KNOWN_HOSTS` | `prod` variable | the server's host key as `gate-server <type> <key>` |
| `DOMAIN` | `prod` variable | primary domain for Gate (also serves `metrics.<DOMAIN>` and `logs.<DOMAIN>`) |
| `EMAIL_FROM` | `prod` variable | optional; defaults to `Gate <no-reply@mail.<DOMAIN>>` |
| `VALKEY_PASSWORD` | `prod` secret | random string shared by Valkey and API instances |
| `POSTGRES_PASSWORD` | `prod` secret | random string; the deploy workflow URI-escapes it into `POSTGRES_DSN` |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | `prod` secrets | random strings shared by SeaweedFS and the backend |
| `RESEND_API_KEY` | `prod` secret | Resend API key for email |
| `OPS_BASIC_AUTH_HASH` | `prod` secret | bcrypt hash for `admin` on `logs.<DOMAIN>` (`docker run --rm caddy:2-alpine caddy hash-password`) |
| `BESZEL_AGENT_KEY` | `prod` secret | optional; public key copied from `metrics.<DOMAIN>` after adding the local system |

## Backups and restore

The `backup` service runs daily at 03:00 UTC and writes timestamped snapshots to `/opt/gate/backups/<timestamp>/` containing `postgres.dump`, `seaweedfs.tar.gz`, and `SHA256SUMS`. It skips if free disk space is below 6 GiB (above SeaweedFS's 5 GiB threshold) and keeps 7 days of snapshots (minimum 2).

```sh
# Trigger an immediate backup on the server
cd /opt/gate && docker compose exec backup /usr/local/bin/backup.sh --once

# Restore both PostgreSQL and SeaweedFS from a snapshot
cd /opt/gate && ./restore.sh /opt/gate/backups/<timestamp> --yes
```

## Observability

- **Metrics & alerts (`https://metrics.<DOMAIN>`)**: Beszel hub + local agent communicating over a shared Unix socket (`/beszel_socket/beszel.sock`). On first visit, create the admin account, add a system with Host `/beszel_socket/beszel.sock`, and save the generated public key into `BESZEL_AGENT_KEY`. Configure disk, memory, CPU, and downtime alerts in the Beszel UI.
- **Container logs (`https://logs.<DOMAIN>`)**: Dozzle behind Caddy basic auth (`admin` / `OPS_BASIC_AUTH_HASH`). Reads Docker container logs directly without extra disk storage and parses `slog` JSON entries.
- **External uptime**: point an off-host probe (for example UptimeRobot or Better Stack) at `https://<DOMAIN>/health` and `https://<DOMAIN>/ready` so outages are reported even if the VPS itself is unreachable.

## Scaling to dedicated judge hosts

Workers pull jobs from PostgreSQL and objects from SeaweedFS and do not accept incoming traffic. When adding dedicated bare-metal judge hosts:

1. Connect the core server and judge hosts over a private network (for example WireGuard or Tailscale).
2. On the core server, switch `backend` to `-mode=api`, drop `go-judge`, and bind `postgres` (`5432`) and `seaweedfs` (`8333`) to the private network IP only.
3. On each judge host, run `backend -mode=worker` alongside `go-judge` (see [strict-judging.md](strict-judging.md)) pointing at the core server's private PostgreSQL and S3 addresses.

## Local development

```sh
cp deploy/local/.env.example deploy/local/.env
task infra:up                   # PostgreSQL, Valkey, SeaweedFS, go-judge, typeset on 127.0.0.1
task be:migrate
task dev
```

`task infra:up` uses the `go-judge` and `typeset` images directly from the local Docker daemon (pulling or building them first) and mounts `backend/data/problem-work` into `go-judge`. `task infra:down` stops the containers and keeps volumes; pass `task infra:down -- -v` to wipe data.

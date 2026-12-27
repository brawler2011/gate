# Gate Shadow-Testing Gateway

Standalone Go service (`gateway/go.mod`) that receives **reverse-proxy mirrored HTTP traffic** (e.g. Nginx `mirror`) from the legacy PHP Gate (`xelez/gate`) — with **zero modifications to the legacy PHP code** — buffers submissions in SQLite across downtime, resolves sessions/problems/participants automatically, delivers to the new Gate idempotently, and reconciles verdicts & scoreboards via Telegram.

## How it works

1. **Reverse-proxy mirroring** ([nginx/mirror.conf.example](nginx/mirror.conf.example)): Nginx mirrors `POST` traffic asynchronously (`mirror /__gate_mirror; mirror_request_body on;`) to `POST /mirror$request_uri` with `Cookie`, `X-Request-ID`, and `X-Mirror-Secret` (200 ms connect / 500 ms read timeout — students are never affected).
2. **HTTP ingress (`POST /mirror/...`)**: ignores non-submit requests with `204`, extracts `problem_id`, `_compiler`, `src`, `Cookie`, persists the event to SQLite (deduplicated by `X-Request-ID`), and immediately responds `204 No Content`.
3. **Session & entity resolution (worker)**:
   - Uses the mirrored `Cookie` (`PHPSESSID`) to do a read-only `GET /tester/?page=submit` (and `/login/profile/` for user ID/login/display name) against the legacy Gate, cached in SQLite `session_cache` (raw `Cookie` immediately wiped from the event row):
     - Expired session / closed contest → marked `ignored`.
     - Valid session → extracts `old_user_id` / login / display name, active `contest_id`, and `<option value="...">A. Problem Title</option>` for every problem.
   - **Problems** are matched safely via `GET /contests/{contest_id}/scoreboard?unfrozen=true`: exact `title` match first (immune to reordered letters); if `title` conflicts with the problem at that letter, gateway refuses to guess and alerts Telegram; falls back to letter only when `title` is absent.
   - **Participants** are matched via `GET /contests/{contest_id}/members` and `/contests/{contest_id}/teams` → `/teams/{team_id}/members` by `username` or `display_name` and cached in SQLite.
   - **Delivery** calls `POST /contests/{contest_id}/submissions` (`ImportContestSubmission`, organization API key with `submissions:import`) with `Idempotency-Key: <X-Request-ID>`, preserving the exact original `created_at`.
   - Transient `5xx`/network errors retry with exponential backoff; `needs_mapping` auto-retries every `mapping_retry_interval` (30s) with one deduplicated Telegram alert.
4. **Reconciler**: logs into the legacy Gate using a dedicated technical account (`old_gate.login` + `password` with automatic re-login), fetches all paginated solution pages (`pageid=1..N`) and the HTML monitor (`monitor.acm` / `monitor.kirov`), and compares total counts, per-`(user, problem)` verdict multisets, and scoreboards against the new Gate.
5. **Telegram Bot commands** (restricted to `chat_id`):
   - `/status` — queue counts and recent errors
   - `/replay` — retry `failed` and `needs_mapping` events immediately
   - `/map problem <old_contest>/<old_problem> <new_uuid>` — manual problem override
   - `/map user <old_user_id> <new_uuid>` — manual user override

## Running with Docker

```sh
cd gateway
cp config.example.yaml config.yaml
# Set sqlite_path: "/data/gateway.db" in config.yaml, plus old_gate / gate / mappings.contests.
docker compose up -d --build
```

## Running locally & staging

```sh
cd gateway
cp config.example.yaml config.yaml
# Set old_gate (base_url, login, password), gate (base_url, organization API key with
# contests:read, submissions:read, submissions:import, organizations:read), and mappings.contests.
go run ./cmd/gateway -config config.yaml
```

For a full local staging stack with real `xelez/gate` + MariaDB + Nginx `mirror`:

```sh
git clone --depth 1 https://github.com/xelez/gate.git test/staging/xelez-gate
docker compose -f test/staging/docker-compose.yml up -d --build
go run ./test/seed
go run ./cmd/gateway -config test/staging/config.yaml
```

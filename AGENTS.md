# Project instructions

Gate is a single-owner project with no users yet. Optimize for small, correct
changes delivered quickly; skip ceremony that does not catch real problems.

## Scope

- Do what the task asks plus the supporting changes it needs. No unrelated
  cleanup, refactors, or features.
- Decide routine implementation details yourself. Ask only when a choice
  changes behavior or scope the owner would notice.
- Breaking changes are fine unless the task explicitly asks for backward
  compatibility.

## Layout

- `backend/` — Go API, workers, SQL migrations (`backend/migrations/`), and tests.
- `frontend/` — React + TypeScript SPA.
- `contracts/` — OpenAPI specs; source of truth for generated API code.
- `judge/` and `typeset/` — sandbox runtime configs and language definitions.
- `deploy/` — local `.env` templates and production deployment setup.

## Conventions

- Run commands from the repository root with `task` and `bun`; `task --list`
  shows what exists. Install dependencies with `bun install --frozen-lockfile`.
- Backend logging: `slog`.
- Permissions: keep all authorization logic (including `OrganizationKey` policies and list scoping) in `backend/internal/access`; gate frontend actions on `*.permissions.*` from the contract rather than role-string comparisons.
- Backend lint rules (`.golangci.yml`):
  - Wrap errors returned from stdlib/external packages (`fmt.Errorf("...: %w", err)`) for `wrapcheck`.
  - In tests, use `require.*` (not `assert.*`) for error/precondition checks (`testifylint`), and call `t.Parallel()` in subtests when the parent test calls `t.Parallel()` (`tparallel`).
  - Respect architecture boundaries (`depguard`): domain packages (`backend/internal/<domain>`) must not import `contracts`, `transport`, `postgres`, `sqlc`, or `pgx`; `transport` must not import `postgres`, `sqlc`, or `pgx`; use generated `sqlc` queries instead of raw SQL (`forbidigo`).
- Frontend: React Router for routing, TanStack Query for server state, Mantine
  for UI. Call the backend through `api` (TanStack Query hooks/options) and
  `http` (imperative requests, with `unwrap` / `unwrapLoader`) from `@/lib/api`;
  browsers use same-origin `/api` and `/ws`.
- Frontend lint & test rules (`eslint.config.mjs`, `bunfig.toml`):
  - Use arrow functions only (`const Foo = (...): JSX.Element => ...`); no `function` declarations or expressions, and no `React.FC`.
  - No spaces inside object or import braces (`{a, b}`, not `{ a, b }`), always use `{}` on `if`/`else`/`for` (`curly`), and never nest ternaries (`no-nested-ternary`).
  - Use `import type` for type-only imports, explicit return types on exported functions/components, and group imports (`builtin`, `external`, `internal`, `parent`/`sibling`, `index`, `type`) alphabetically with blank lines between groups.
  - `bunfig.toml` preloads `frontend/tests/setup-dom.ts` automatically, so single-file `bun test frontend/tests/<file>.test.tsx` works out of the box.
- Database migrations use incremental Goose SQL files in `backend/migrations/`
  (`YYYYMMDDHHMMSS_<description>.sql`). Never edit applied migrations in place;
  add a new non-destructive migration instead (see `backend/migrations/README.md`).
- No env var overrides or fallback values in code. Local settings go in
  `deploy/local/.env`; list new variables in `deploy/local/.env.example`.
- Generated code: edit the source and run the generator (`task gen` or the
  specific `*:gen` task). Never edit or commit generated files.

## Comments

- A comment says only what the code cannot: a non-obvious reason, a
  constraint, a trap. One line is the default.
- Do not restate the code, narrate history, or record measurements; those go
  in the commit message or PR.
- Explain a thing in one place: no copies across config files, between a field
  and its users, or between code and READMEs.

## Tests

A test must be able to fail for a reason someone would care about. Write one when:

- fixing a bug — reproduce it first, so the test fails without the fix;
- adding logic with real branching: parsing, scoring, permissions, state
  transitions, concurrency, protocol/format handling.

Do not write tests that:

- restate the implementation, or assert constants, config, generated code, or
  types the compiler already checks;
- mostly verify mocks or that a function was called;
- render a component just to check that markup exists;
- duplicate an existing test with different literals.

Prefer one test through a real boundary (HTTP handler, DB, judge) over several
unit tests of internals. Removing a test that checks nothing is welcome. A change
without new tests is normal when nothing above applies.

## Checks

- While working, run only what covers the change: the affected Go package
  (`go test ./backend/<pkg>/...`), the affected frontend test file, or
  `bun run typecheck`. Do not run the full suite after every edit.
- Once, before finishing a task or pushing: `task check`.
- Integration tests (`task be:test:integration`) are slow; run them locally only
  when the change touches judging, queues, storage, or SQL they exercise.
  Otherwise let CI run them.
- After small follow-up fixes, rerun only the checks the fix touches.
- Docs, comments, and CI/deploy config changes need no local test run.

## Task Execution & Delegation

- **Spec before coding.** For non-trivial tasks (e.g., from a task `.md` file),
  briefly align on an unambiguous spec before editing: goal, affected areas,
  invariants / out-of-scope boundaries, and the verification command. Keep
  planning light — avoid reading large parts of the repo before delegating.
- **Delegating to Codex.** When a coordinator (e.g. Antigravity/Neon) delegates
  implementation to Codex, pass a self-contained spec plus exact check commands,
  and let the worker do the deep codebase reading, edits, and test runs. Use
  isolated worktrees (`isolation: "worktree"`) when running independent tasks in
  parallel. Ask the worker to reply concisely: changed files, checks run, and
  any deviations or open risks.
- **Model & effort policy (Codex).** Default model: `gpt-6.3-astra`. Unless the
  owner specifies otherwise, pick `reasoningEffort` by task complexity:
  - `low` / `medium`: small fixes, boilerplate, mechanical edits, targeted
    research.
  - `medium` (default) / `high`: standard features and bug fixes with a clear
    spec.
  - `high` / `xhigh`: tricky bugs, concurrency, judging/queue logic, or
    non-obvious refactors (`max` / `ultra` only when stuck).
- **Lightweight verification.** After a worker finishes, verify the diff and
  check results against the spec. Fix small issues directly instead of spawning
  extra delegation rounds. Skip separate review passes unless asked.

## Git & GitHub

- **Branches and commits.** Never commit directly to `main`; work on a
  descriptive branch (e.g. `<type>/<slug>` or the active worktree branch).
  Commit subjects and PR titles follow Conventional Commits, at most 65
  characters, no trailing period (enforced by CI).
- **No unasked ceremony.** Do not create GitHub issues, PRs, formal reviews, or
  merges unless the owner asks.
- **PRs (when asked).** Create with `gh pr create --body-file <path>`. Explain
  only what the diff does not: why, trade-offs, breaking changes, and any
  checks that failed or were skipped.
- **Merge (when asked).** Merge only with green CI on the current head:
  `gh pr merge --squash --delete-branch --match-head-commit <head-sha>`.

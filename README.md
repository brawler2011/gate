# Gate

![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-3178C6?logo=typescript&logoColor=white)
![React](https://img.shields.io/badge/React-20232A?logo=react&logoColor=61DAFB)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-4169E1?logo=postgresql&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-2496ED?logo=docker&logoColor=white)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)

## Dependencies

Install [mise](https://mise.jdx.dev) and [Docker](https://docs.docker.com/get-docker/) (with Docker Compose), then from the repository root:

```sh
mise install                    # Go, Bun, Task and the other tools pinned in mise.toml
bun install --frozen-lockfile
task gen                        # Generate Go and TypeScript for editors and direct Go/Bun commands
```

Generated files are ignored by Git. Run `task gen` again after changing contracts,
SQL, or generator settings. Development and check tasks generate them automatically.

## Problem CLI

After `task gen`, run `go install ./cmd/gate` from this checkout. The Go client
is generated locally, so installing from a module version with `@latest` requires
a release that includes the client.

```sh
gate auth login --url https://gate.example.com   # Prompts for a gate_ API key
gate problem pull "$problem_id" sum              # Set problem_id to an existing UUID
cd sum
gate problem validate --json
gate problem preview --lang en --output ../sum.html
gate problem push
gate problem build
```

To start locally, run `gate problem init sum`. From that directory,
`gate problem push --problem-id <problem-id>` replaces an existing draft and
records the link in `.gate.yaml`. Later pushes check the saved revision.
Save local edits before running `gate problem pull` in a linked directory.
It replaces the local problem files. Use `gate problem push --force` only
when you intend to overwrite the latest server draft.

Preview uses local statement text with the server's samples and assets. Use
`--format pdf --output ../sum.pdf` for PDF. Builds use the pushed draft and
wait for completion by default. Pass `--watch=false` to print the build ID
and exit.

## Running locally

```sh
cp deploy/local/.env.example deploy/local/.env
task infra:up                   # PostgreSQL, Valkey, SeaweedFS, go-judge, typeset via Docker Compose
task be:migrate
task dev                        # backend on :8080, frontend on http://localhost:3000
```

See [deploy/README.md](deploy/README.md) for production deployment and strict-judging host setup.

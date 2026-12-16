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

## Running locally

```sh
cp deploy/local/.env.example deploy/local/.env
task infra:up                   # PostgreSQL, Valkey, SeaweedFS, go-judge, typeset via Docker Compose
task be:migrate
task dev                        # backend on :8080, frontend on http://localhost:3000
```

See [deploy/README.md](deploy/README.md) for production deployment and strict-judging host setup.

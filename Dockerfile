FROM ghcr.io/jdx/mise:2026.10.25-debian AS toolchain
WORKDIR /workspace
COPY mise.toml ./
RUN mise trust && mise install go bun task sqlc go:github.com/ogen-go/ogen/cmd/ogen go:golang.org/x/tools/cmd/goimports

FROM toolchain AS codegen
COPY package.json bun.lock ./
RUN mise exec go bun -- bun install --frozen-lockfile
COPY Taskfile.yml ogen.yaml sqlc.yaml go.mod go.sum ./
COPY contracts/ ./contracts/
COPY tools/generate-observer.ts ./tools/
COPY backend/migrations/ ./backend/migrations/
COPY backend/internal/postgres/*.sql ./backend/internal/postgres/
RUN mise exec task -- task gen

FROM codegen AS frontend
COPY index.html vite.config.ts tsconfig.json postcss.config.cjs ./
COPY frontend/ ./frontend/
RUN mise exec go bun -- bun run build

FROM toolchain AS builder
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/go/pkg/mod/ mise exec go bun -- go mod download
COPY backend/ ./backend/
COPY contracts/ ./contracts/
COPY docs/ ./docs/
COPY --from=codegen /workspace/backend/contracts/ ./backend/contracts/
COPY --from=codegen /workspace/backend/internal/postgres/sqlc/ ./backend/internal/postgres/sqlc/
RUN --mount=type=cache,target=/root/go/pkg/mod/ \
    --mount=type=cache,target=/root/.cache/go-build/ \
    mise exec go bun -- env CGO_ENABLED=0 go build -o /bin/backend ./backend

FROM scratch AS runner
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /bin/backend /bin/backend
COPY --from=frontend /workspace/dist /dist
WORKDIR /
ENTRYPOINT ["/bin/backend"]

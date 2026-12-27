FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 gateway \
    && mkdir -p /data /etc/gateway \
    && chown -R gateway:gateway /data

COPY --from=builder /out/gateway /usr/local/bin/gateway

USER gateway
EXPOSE 8095
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8095/health >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/gateway"]
CMD ["-config", "/etc/gateway/config.yaml"]

# syntax=docker/dockerfile:1
FROM golang:alpine AS builder

WORKDIR /src
ENV GOTOOLCHAIN=auto
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/livestock-monitor ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 appuser \
 && mkdir -p /app /data/audit \
 && chown -R appuser:appuser /app /data

WORKDIR /app
COPY --from=builder /out/livestock-monitor /app/livestock-monitor
COPY web /app/web
COPY api /app/api

USER appuser
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- "http://localhost:${PORT:-8080}/api/v1/healthz" >/dev/null || exit 1

ENTRYPOINT ["/app/livestock-monitor"]

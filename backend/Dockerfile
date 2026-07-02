# syntax=docker/dockerfile:1

# ---- Build stage ----
FROM golang:1.25-alpine AS builder

WORKDIR /src

# Cache dependencies first.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build a static binary; inject build metadata via ldflags.
ARG VERSION=0.1.0
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w \
      -X github.com/smartmeter/backend/internal/buildinfo.Version=${VERSION} \
      -X github.com/smartmeter/backend/internal/buildinfo.Commit=${COMMIT} \
      -X github.com/smartmeter/backend/internal/buildinfo.BuildTime=${BUILD_TIME}" \
    -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/generator ./cmd/generator

# ---- Runtime stage ----
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/api /app/api
COPY --from=builder /out/generator /app/generator
# Migrations are read at startup from a relative "migrations" directory.
COPY --from=builder /src/migrations /app/migrations

USER appuser
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/api"]

# SmartMeter backend developer tasks.

.PHONY: build run test test-cover vet fmt swag docker-up docker-down tidy

build:
	go build ./...

run:
	go run ./cmd/api

# Demo data generator (embedded seed; needs DATABASE_URL).
gen-import:
	go run ./cmd/generator -mode=import -sites=20

gen-seed:
	go run ./cmd/generator -mode=seed -days=30

gen-simulate:
	go run ./cmd/generator -mode=simulate -tick=7s

gen-all:
	go run ./cmd/generator -mode=all -sites=20 -days=30 -tick=7s

test:
	go test ./... -count=1

test-cover:
	go test ./... -cover

test-integration:
	go test -tags=integration ./test/integration/...

vet:
	go vet ./...

fmt:
	gofmt -w internal cmd

swag:
	swag init -g cmd/api/main.go -o docs --parseDependency --parseInternal

tidy:
	go mod tidy

# Bring the full stack (TimescaleDB + Redis + API) up/down.
# Build metadata is derived from git, not read from .env.
docker-up:
	cd .. && VERSION=$$(git describe --tags --always 2>/dev/null || echo 0.0.0-dev) \
		COMMIT=$$(git rev-parse --short HEAD 2>/dev/null || echo unknown) \
		BUILD_TIME=$$(date -u +%Y-%m-%dT%H:%M:%SZ) \
		docker compose up -d --build

docker-down:
	cd .. && docker compose down

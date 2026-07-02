#!/usr/bin/env bash
# Derives build metadata from git and builds + starts the stack.
# Usage:  ./scripts/build.sh
set -euo pipefail

export VERSION="$(git describe --tags --always 2>/dev/null || echo 0.0.0-dev)"
export COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
export BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "Building SmartMeter: version=${VERSION} commit=${COMMIT} build_time=${BUILD_TIME}"

docker compose build
docker compose up -d

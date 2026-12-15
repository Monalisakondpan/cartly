#!/usr/bin/env bash
# Builds the app, runs the browser tests against it, then removes everything
# (containers and the test database). Exit code is the tests' result.
set -euo pipefail
cd "$(dirname "$0")/.."
export JWT_SECRET="${JWT_SECRET:-$(openssl rand -hex 32)}"
compose=(docker compose -p cartly-e2e -f docker-compose.yml -f docker-compose.e2e.yml)
trap '"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true' EXIT
"${compose[@]}" up --build --abort-on-container-exit --exit-code-from e2e e2e

#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

echo "[unit] 0Spaggeties unit/config/core tests"
echo "[unit] local/fake-only path; no real external infra required"

go test -count=1 \
  ./internal/config \
  ./internal/secrets \
  ./internal/share \
  ./internal/xray \
  ./internal/worker \
  ./internal/postchiha \
  ./internal/transport \
  ./internal/gateway

echo "[unit] done"

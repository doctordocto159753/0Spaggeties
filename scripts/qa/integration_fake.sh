#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

echo "[integration_fake] running fake-backed integration-style tests"
echo "[integration_fake] no real Cloudflare/Vercel/Codespace/VPS/domains required"

# Cross-component fake integration coverage:
# - WorkerPool + health semantics
# - postchiha dialer envelope + pre-stream retry
# - transport pump full-duplex + shutdown
# - shared-access generation safety and output integrity
go test -count=1 -v \
  ./internal/worker \
  ./internal/postchiha \
  ./internal/transport \
  ./internal/share \
  ./internal/gateway

echo "[integration_fake] done"

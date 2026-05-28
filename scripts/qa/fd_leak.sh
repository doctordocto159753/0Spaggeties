#!/usr/bin/env bash
# fd_leak.sh — FD stability harness for Pump (Linux /proc only).
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

OS_NAME="$(uname -s 2>/dev/null || echo unknown)"
if [[ "${OS_NAME}" != "Linux" ]]; then
  echo "[fd_leak] SKIP: unsupported OS (${OS_NAME}); /proc-based FD census unavailable"
  exit 0
fi

if [[ ! -d "/proc/self/fd" ]]; then
  echo "[fd_leak] SKIP: /proc/self/fd not available"
  exit 0
fi

if ! command -v go >/dev/null 2>&1; then
  echo "[fd_leak] SKIP: go toolchain not found"
  exit 0
fi

echo "[fd_leak] running repeated Pump cycles with FD census (internal/transport)"
go test -count=1 -timeout=5m -run '^TestPump_NoFDLeakRepeatedCycles$' ./internal/transport

echo "[fd_leak] done"

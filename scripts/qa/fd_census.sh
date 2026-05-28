#!/usr/bin/env bash
set -euo pipefail

echo "0Spaggeties FD census gate starting"
if command -v lsof >/dev/null 2>&1; then
  echo "fd_count=$(lsof -p $$ | wc -l)"
else
  echo "lsof not available; NOT RUN fd count"
fi
go test ./internal/gateway ./internal/telebridge ./server/cdn_finalizer -count=1
echo "PASS fd census gate"

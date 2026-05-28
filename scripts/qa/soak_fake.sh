#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

ITERATIONS="${ITERATIONS:-20}"
SLEEP_SECS="${SLEEP_SECS:-0}"

echo "[soak_fake] fake-only soak loop"
echo "[soak_fake] iterations=${ITERATIONS}, sleep=${SLEEP_SECS}s"
echo "[soak_fake] no real external infra required"

i=1
while [[ "$i" -le "$ITERATIONS" ]]; do
  echo "[soak_fake] iteration $i/$ITERATIONS"
  bash scripts/qa/smoke_fake.sh
  if [[ "$SLEEP_SECS" != "0" ]]; then
    sleep "$SLEEP_SECS"
  fi
  i=$((i + 1))
done

echo "[soak_fake] done"

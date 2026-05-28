#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

if ! command -v rg >/dev/null 2>&1; then
  echo "[naming] ripgrep (rg) is required"
  exit 2
fi

echo "[naming] checking user-facing assets for legacy Falafel naming"

if rg -n "(\\bFalafel\\b|falafel-support|%APPDATA%\\\\Falafel\\\\)" \
  README.md README.fa.md CURRENT_LIMITATIONS.md docs/dev scripts deploy configs \
  --glob "*.md" \
  --glob "*.sh" \
  --glob "*.ps1" \
  --glob "*.yaml" \
  --glob "*.yml" \
  --glob "!docs/dev/NAMING_COMPATIBILITY.md" \
  --glob "!scripts/qa/check_user_facing_naming.sh" \
  --glob "!scripts/qa/*.log" \
  --glob "!scripts/qa/no-*" \
  --glob "!scripts/qa/qa-*" \
  --glob "!scripts/qa/*diagnosis*" \
  --glob "!scripts/qa/*validation*" \
  --glob "!scripts/qa/*remediation*"; then
  echo "[naming] FAILED: found user-facing legacy references"
  exit 1
fi

echo "[naming] OK"

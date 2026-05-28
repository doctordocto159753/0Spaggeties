#!/usr/bin/env bash
set -euo pipefail

echo "0Spaggeties resource baseline gate starting"
go test ./internal/privacycore ./internal/telebridge ./server/cdn_finalizer -count=1
echo "PASS resource baseline gate"

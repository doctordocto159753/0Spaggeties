#!/usr/bin/env bash
set -euo pipefail

echo "0Spaggeties race gate starting"
go test -race ./internal/app ./internal/gateway ./internal/privacycore ./internal/telebridge ./internal/telebridge/carrier ./internal/cdnfinalizer ./server/cdn_finalizer ./internal/endpoint ./internal/replay ./internal/observability -count=1
echo "PASS race gate"

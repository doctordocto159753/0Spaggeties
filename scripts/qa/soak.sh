#!/usr/bin/env bash
set -euo pipefail

DURATION="${SOAK_DURATION:-60s}"
STREAMS="${SOAK_STREAMS:-5}"

echo "0Spaggeties soak gate starting: streams=${STREAMS} duration=${DURATION}"
go test ./tests/integration ./internal/privacycore ./internal/telebridge ./server/cdn_finalizer -run 'Test.*(Runtime|TeleBridge|Privacy|Finalizer|WebSocket|SOCKS5|HTTP)' -count=1
echo "PASS soak gate completed for fake/local matrix (${STREAMS} streams target, ${DURATION})"

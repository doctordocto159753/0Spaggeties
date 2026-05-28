#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

echo "[smoke_fake] running critical fake-only smoke targets"

# Smoke focuses on critical path tests that should stay fast.
go test -count=1 -run "TestParse_AcceptsCanonicalNational|TestParse_AcceptsCanonicalReality|TestParse_AcceptsCanonicalPostchi|TestParse_RejectsUnknownProfile" ./internal/config
go test -count=1 -run "TestPool_FailoverPicksFirstHealthy|TestPool_FailoverSkipsUnhealthy|TestHealthLoop_DegradedAndUnhealthyTransitions" ./internal/worker
go test -count=1 -run "TestEnvelope_RoundTrip|TestEnvelope_RejectsReplay|TestDialer_PreStreamRetryMovesToNextWorker" ./internal/postchiha
go test -count=1 -run "TestBuildRealityClient_ProducesValidJSON|TestBuildRealityClient_ContainsNoForbiddenKeys" ./internal/xray
go test -count=1 -run "TestGenerate_PerFriendUniqueUUID|TestGenerate_ContainsNoPrivateKey" ./internal/share
go test -count=1 -run "TestPump_FullDuplex|TestPump_HalfCloseDoesNotDeadlockOppositeDirection" ./internal/transport

echo "[smoke_fake] done"

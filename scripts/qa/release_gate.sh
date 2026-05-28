#!/usr/bin/env bash
set -euo pipefail

missing=0
required_docs=(
  docs/ECH_GUIDE.md
  docs/ECH_LIMITATIONS.md
  docs/REPLAY_BACKENDS.md
  docs/MULTI_FINALIZER_REPLAY.md
  docs/QA_GATES.md
  docs/SOAK_TESTING.md
  docs/RELEASE_SECURITY_GATE.md
  docs/THREAT_MODEL.md
  docs/SECURITY_REVIEW_CHECKLIST.md
  docs/QUIC_POSTURE.md
)

for file in "${required_docs[@]}"; do
  if [[ ! -s "$file" ]]; then
    echo "FAIL missing $file"
    missing=1
  fi
done

go test ./internal/replay ./internal/privacycore ./internal/privacycore/adaptive ./internal/endpoint ./internal/fingerprint ./internal/dnsstrategy ./internal/probedefense -count=1
go test ./tests/integration ./tests/security -count=1

if [[ "$missing" -ne 0 ]]; then
  exit 1
fi
echo "PASS release security gate baseline"

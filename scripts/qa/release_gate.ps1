$ErrorActionPreference = "Stop"
$requiredDocs = @(
  "docs/ECH_GUIDE.md",
  "docs/ECH_LIMITATIONS.md",
  "docs/REPLAY_BACKENDS.md",
  "docs/MULTI_FINALIZER_REPLAY.md",
  "docs/QA_GATES.md",
  "docs/SOAK_TESTING.md",
  "docs/RELEASE_SECURITY_GATE.md",
  "docs/THREAT_MODEL.md",
  "docs/SECURITY_REVIEW_CHECKLIST.md",
  "docs/QUIC_POSTURE.md"
)
$missing = $false
foreach ($file in $requiredDocs) {
  if (!(Test-Path $file) -or ((Get-Item $file).Length -eq 0)) {
    Write-Host "FAIL missing $file"
    $missing = $true
  }
}
go test ./internal/replay ./internal/privacycore ./internal/privacycore/adaptive ./internal/endpoint ./internal/fingerprint ./internal/dnsstrategy ./internal/probedefense -count=1
go test ./tests/integration ./tests/security -count=1
if ($missing) { exit 1 }
Write-Host "PASS release security gate baseline"

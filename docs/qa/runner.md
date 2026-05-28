# QA Runner

This document defines a repeatable local QA matrix for Falafel v1 final profiles:

- `national_server`
- `reality_server`
- `postchiha`

All default commands run against local/unit/fake components only. They do **not** require real Cloudflare, Vercel, Codespace, VPS infrastructure, or real domains.

## Prerequisites

- Go toolchain installed (matching `go.mod`).
- Bash-compatible shell for script execution (`bash` on Linux/macOS, Git Bash/WSL on Windows).

Optional:

- `gcc` (or another C compiler) for race tests (`go test -race` requires CGO + compiler).
- `lsof` for file-descriptor metrics on platforms without `/proc`.

## Matrix

| Stage | Script | Purpose | Default dependency model |
| --- | --- | --- | --- |
| Unit | `scripts/qa/unit.sh` | Fast deterministic validation of profile/config/core logic | local code only |
| Integration (fake) | `scripts/qa/integration_fake.sh` | Cross-package behavior with fakes (`httptest`, fake dialers, fake pools) | fake/local only |
| Smoke (fake) | `scripts/qa/smoke_fake.sh` | Quick reliability gate for critical paths | fake/local only |
| Soak (fake) | `scripts/qa/soak_fake.sh` | Repeated fake-run reliability loop | fake/local only |
| Race | `scripts/qa/race.sh` | Data-race detection where environment supports CGO/compiler | fake/local only |
| Resource baseline | `scripts/qa/resource_baseline.sh` | Captures goroutines, Go memory stats, FD count where supported | local process metrics |

## Recommended run order

1. `bash scripts/qa/unit.sh`
2. `bash scripts/qa/integration_fake.sh`
3. `bash scripts/qa/smoke_fake.sh`
4. `bash scripts/qa/soak_fake.sh` (optional in fast loops)
5. `bash scripts/qa/resource_baseline.sh`
6. `bash scripts/qa/race.sh` (when CGO/compiler available)

## Platform notes

- These scripts are shell-first. If running on Windows PowerShell, invoke through Git Bash or WSL:
  - `bash scripts/qa/unit.sh`
- If `bash` is unavailable, scripts should be considered skipped in that environment.
- `race.sh` skips gracefully with guidance when CGO/compiler requirements are not met.
- `resource_baseline.sh` collects FD count via:
  - `/proc/self/fd` on Linux
  - `lsof -p $$` where available
  - otherwise reports FD count as unsupported and continues.

## Mapping to QA plan topics

The script set collectively exercises:

- profile boundaries and config validation
- base/advanced behavior
- WorkerPool health/failover logic
- REALITY endpoint/config integrity
- shared-access generation safety
- postchiha envelope/replay and route behavior
- full-duplex and shutdown behavior
- redaction behavior
- basic leak/race/resource baselines

For detailed test IDs and traceability, see the `docs/qa/q-*.md` plans and `docs/qa/q-013_traceability_matrix.md`.

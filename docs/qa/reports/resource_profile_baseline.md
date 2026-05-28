# QE-017 - Resource profile baseline

- Owner: QA Engineer
- Scope: baseline goroutines, memory stats, FD snapshot where available, optional FD leak harness.
- Evidence:
  - **Remediation validation:** `scripts/qa/no_go_remediation_validation_resource.log`
  - FD harness: `scripts/qa/fd_leak.sh` (Linux `/proc` census); wired from `scripts/qa/resource_baseline.sh`

## Result

- Status: **PASS** (baseline + script wiring); **FD census conditional on OS**
- **2026-05-12 (MINGW64 / Git Bash):**
  - Go runtime snapshot captured (goroutines, `MemStats` fields).
  - `fd_leak.sh`: **SKIP** — `unsupported OS (MINGW64_NT-10.0-26200); /proc-based FD census unavailable` — exit 0 (explicit skip, not failure).
  - Under MINGW, `resource_baseline.sh` may still report `fd_count` via Git Bash’s `/proc/self/fd`; that is **not** a substitute for the Linux-only `TestPump_NoFDLeakRepeatedCycles` census in `fd_leak.sh`.

## Blockers

- **None** as a failing test on this host.
- **Known non-blocker:** Full FD regression requires **Linux** run of `scripts/qa/fd_leak.sh` (or `go test -run '^TestPump_NoFDLeakRepeatedCycles$' ./internal/transport` on Linux).

## Historical

- Prior optional test name reference is stale; baseline now invokes `fd_leak.sh` per developer remediation.

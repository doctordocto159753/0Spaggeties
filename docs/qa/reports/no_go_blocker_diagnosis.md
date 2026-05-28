# NO-GO Blocker Diagnosis

- Owner: QA Agent
- Scope: Diagnose Phase 4 NO-GO blockers, separate true failures from blocked/skipped/inconclusive coverage.
- Inputs reviewed:
  - `docs/qa/reports/gateway_full_duplex_stream.md`
  - `docs/qa/reports/concurrent_stream_stress.md`
  - `docs/qa/reports/finalizer_policy.md`
  - `docs/qa/reports/race_detector.md`
  - `docs/qa/reports/resource_profile_baseline.md`
  - `docs/qa/reports/phase4_release_gate.md`
  - `scripts/qa/qa-run-20260512-213134.log`
  - `scripts/qa/qa-stress-20260512.log`
  - `scripts/qa/qa-transport-recheck-20260512.log`
  - Additional repro logs from this diagnosis run:
    - `scripts/qa/no-go-diagnosis-transport-20260512.log`
    - `scripts/qa/no-go-diagnosis-race-20260512.log`
    - `scripts/qa/no-go-diagnosis-finalizer-20260512.log`

## Executive Summary

- Blocker 1 (QE-011/QE-014 stream reliability) is a **real intermittent test failure** and is classified as `FLAKY_FAIL`.
- Blocker 2 (QE-010 finalizer SSRF blocked) is **not supported by current executable evidence**; runtime policy tests exist and pass repeatedly. Classified as `INCONCLUSIVE_REPORTING`.
- Blocker 3 (QE-015 race detector) is a true environment/toolchain gap. Classified as `BLOCKED_BY_ENVIRONMENT`.
- Blocker 4 (QE-017 FD leak) has baseline-only evidence and lacks sustained leak tests. Classified as `NOT_IMPLEMENTED_COVERAGE`.

## Blocker Classification Table

| Blocker | Prior QE refs | Classification | Evidence-based diagnosis | Primary owner recommendation | Category |
| --- | --- | --- | --- | --- | --- |
| Intermittent stream reliability failures under repeated stress | QE-011, QE-014 | `FLAKY_FAIL` | Reproduced intermittently in repeated runs (`-count=25`, `-count=50`) with assertion failure in transport test. | Networking/Go dev: stabilize transport pump test behavior and/or implementation ordering semantics, then rerun high-repeat suite. | code/test reliability |
| Finalizer SSRF/policy runtime validation blocked | QE-010 | `INCONCLUSIVE_REPORTING` | Runtime policy tests are present (`internal/postchiha/finalizer_test.go`) and pass with targeted repeated run. The "blocked/no runtime tests" report is stale or incorrect. | QA/reporting: update QE-010 and gate logic to use executable finalizer test evidence. | documentation/reporting |
| Race detector not executed (missing compiler) | QE-015 | `BLOCKED_BY_ENVIRONMENT` | `CGO_ENABLED=1 go test -race` fails immediately: `gcc` not found. No race result generated. | DevOps/env: install gcc/clang toolchain and rerun race suite. | environment |
| FD leak status not cleared beyond baseline | QE-017 | `NOT_IMPLEMENTED_COVERAGE` | Only baseline snapshot (`fd_count=4`) exists; no dedicated long-run FD open/close leak test campaign found. | QA+dev: add explicit FD leak test harness and trend assertions. | test coverage |

## Exact Failing Tests (QE-011, QE-014)

### Failure record A (from stress log)

- Test name: `TestPump_BidirectionalCopy`
- Package path: `./internal/transport` (module path `falafel/internal/transport`)
- Command:
  - `go test -count=25 ./internal/transport ./internal/worker ./internal/postchiha`
- Log source: `scripts/qa/qa-stress-20260512.log`
- Iteration number: not emitted by `go test`; exact iteration index unavailable from log.
- Error text:
  - `pump_test.go:85: read on a: EOF`
- Failure class: assertion failure (unexpected EOF), not timeout/deadlock/goroutine-leak signal.
- Affected area: generic transport pump reliability (impacts gateway stream behavior indirectly).

### Failure record B (reproduced in diagnosis run)

- Test name: `TestPump_BidirectionalCopy`
- Package path: `./internal/transport/...`
- Command:
  - `go clean -testcache`
  - `go test -timeout=10m -count=50 -v ./internal/transport/... ./internal/gateway/... ./internal/worker/... ./internal/postchiha/...`
- Log source: `scripts/qa/no-go-diagnosis-transport-20260512.log`
- Iteration number: not emitted by `go test`; multiple occurrences observed.
- Error text:
  - `pump_test.go:85: read on a: EOF`
- Failure class: assertion failure with EOF symptom.
- Affected area: generic transport pump path (`internal/transport`).

### Note on `TestPump_FallsBackToFullCloseWithoutHalfCloser`

- QE-011/QE-014 mention this test as failing with empty payload.
- In this diagnosis run, it **did not fail** under the required `-count=50` command.
- The claim is plausible historically but currently unconfirmed by retained reproducible log in this pass.

## Logs / Excerpts

From `scripts/qa/qa-stress-20260512.log`:

```text
--- FAIL: TestPump_BidirectionalCopy (0.00s)
    pump_test.go:85: read on a: EOF
FAIL
FAIL    falafel/internal/transport    0.939s
ok      falafel/internal/worker       4.272s
ok      falafel/internal/postchiha    1.942s
```

From `scripts/qa/no-go-diagnosis-transport-20260512.log`:

```text
=== RUN   TestPump_BidirectionalCopy
    pump_test.go:85: read on a: EOF
--- FAIL: TestPump_BidirectionalCopy (0.00s)
...
FAIL    falafel/internal/transport    0.997s
```

From `scripts/qa/no-go-diagnosis-race-20260512.log`:

```text
# runtime/cgo
cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in %PATH%
FAIL    falafel/internal/transport [build failed]
...
```

From `scripts/qa/no-go-diagnosis-finalizer-20260512.log` (targeted finalizer/policy run):

```text
=== RUN   TestPolicy_RejectsPrivateIP
--- PASS: TestPolicy_RejectsPrivateIP (0.00s)
=== RUN   TestPolicy_RejectsLoopback
--- PASS: TestPolicy_RejectsLoopback (0.00s)
=== RUN   TestPolicy_RejectsLinkLocal
--- PASS: TestPolicy_RejectsLinkLocal (0.00s)
=== RUN   TestPolicy_RejectsMulticast
--- PASS: TestPolicy_RejectsMulticast (0.00s)
=== RUN   TestPolicy_DNSFailureRejectsTarget
--- PASS: TestPolicy_DNSFailureRejectsTarget (0.00s)
```

## Reproduction Commands

Executed in Bash-compatible shell:

```bash
go clean -testcache
go test -timeout=10m -count=50 -v ./internal/transport/... ./internal/gateway/... ./internal/worker/... ./internal/postchiha/...
CGO_ENABLED=1 go test -race -timeout=20m ./...
go test -timeout=10m -count=20 -run 'Finalizer|Policy|Authorize|SSRF|DNS|Private|Loopback|LinkLocal|Multicast' -v ./internal/postchiha/...
```

## Finalizer Policy Diagnosis (requested explicit check)

- Runtime tests exist: **YES**
  - File: `internal/postchiha/finalizer_test.go`
  - Examples: `TestPolicy_RejectsPrivateIP`, `TestPolicy_RejectsLoopback`, `TestPolicy_DNSFailureRejectsTarget`.
- Why QE-010 said blocked:
  - Existing report appears to have relied on contract/artifact review rather than executing policy runtime tests.
  - Current executable evidence contradicts "no executable tests available".
- Diagnosis classification for blocker #2: `INCONCLUSIVE_REPORTING`.

## FD Leak Diagnosis (requested explicit check)

- Baseline snapshot exists: **YES** (`fd_count=4` from resource baseline run).
- Repeated open/close FD leak loop exists: **NOT FOUND** in QA scripts/reports reviewed.
- Sustained FD trend evidence: **NO**.
- Diagnosis classification for blocker #4: `NOT_IMPLEMENTED_COVERAGE`.

## Owner Recommendations

- Blocker 1 (`FLAKY_FAIL`): **Go/networking owner**
  - Add deterministic repro harness around `TestPump_BidirectionalCopy`.
  - Capture per-iteration ordering/close events.
  - Re-run `-count=100` on transport+gateway before gate update.
- Blocker 2 (`INCONCLUSIVE_REPORTING`): **QA/report owner**
  - Revise QE-010 to include executed `finalizer_test.go` evidence.
  - Remove "blocked" label unless new failing policy evidence appears.
- Blocker 3 (`BLOCKED_BY_ENVIRONMENT`): **DevOps/tooling owner**
  - Install gcc/clang toolchain.
  - Run race command and archive log artifact.
- Blocker 4 (`NOT_IMPLEMENTED_COVERAGE`): **QA + Go owner**
  - Add FD leak campaign script (repeated connect/open/close with FD sampling).
  - Define fail threshold for monotonic FD growth.


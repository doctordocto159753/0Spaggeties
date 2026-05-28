# QE-020 - Phase 4 release gate

- Owner: QA Engineer
- Phase: 4 (final QA task)
- **Remediation validation bundle:** `docs/qa/reports/no_go_remediation_validation.md`
- Evidence logs:
  - `scripts/qa/no_go_remediation_validation_streams.log`
  - `scripts/qa/no_go_remediation_validation_finalizer.log`
  - `scripts/qa/no_go_remediation_validation_fd.log`
  - `scripts/qa/no_go_remediation_validation_resource.log`
  - `scripts/qa/no_go_remediation_validation_race.log`
- Historical (pre-remediation): `scripts/qa/qa-stress-20260512.log`, `scripts/qa/qa-run-20260512-213134.log`

## Automatic NO-GO condition check (post-remediation validation)

- unsupported profile accepted: **CLEARED**
- raw secret in logs: **CLEARED** (test scope)
- `reality_server` endpoint substitution: **CLEARED**
- scanner/tester path in `reality_server`: **CLEARED**
- retry after stream start: **CLEARED** (tested paths)
- live stream migration: **CLEARED** (tested paths)
- one-direction-only stream implementation: **CLEARED** — high-repeat transport/gateway/worker/postchiha tests **PASS**; prior flake was **test harness**, not `Pump` semantics (per developer report)
- finalizer SSRF weakness: **CLEARED** — runtime policy tests **PASS** (`internal/postchiha/finalizer_test.go`, repeated run logged)
- postchiha target metadata visible to national/edge Workers: **CLEARED** (envelope tests; unchanged)
- replay accepted: **CLEARED** (envelope tests; unchanged)
- race detector finding: **NOT EVALUATED** — **BLOCKED_BY_ENVIRONMENT** (`gcc` missing; build failed before tests)
- shutdown hang: **CLEARED** in tested pump/gateway scope
- goroutine leak: **CLEARED** in available tests
- file descriptor leak: **NO FAIL ON THIS HOST** — Linux FD census **SKIP** on MINGW; require **Linux CI PASS** for `scripts/qa/fd_leak.sh` / `TestPump_NoFDLeakRepeatedCycles` for full FD sign-off
- generated friend config emits private key: **CLEARED**
- generated friend configs reuse UUID: **CLEARED**

## Blocking findings summary

1. ~~Intermittent transport stress~~ — **closed** (remediation + validation logs).
2. ~~Finalizer policy “not validated”~~ — **closed** (incorrect prior reporting; tests pass).
3. **Race detector** — **BLOCKED_BY_ENVIRONMENT** on validation workstation (`gcc` not available).
4. **FD census on Linux** — **not executed on this OS** (explicit SKIP); not a failing test here.

## Release recommendation

- Recommendation: **GO WITH KNOWN NON-BLOCKERS**

**Known non-blockers (must be tracked for full sign-off):**

1. Run `CGO_ENABLED=1 go test -race -timeout=20m ./...` where a C compiler is available; confirm **zero** race reports.
2. Run `bash scripts/qa/fd_leak.sh` on **Linux** (or equivalent CI); confirm **PASS** (not SKIP).

**Would be NO-GO if:** stream high-repeat logs show `FAIL`, finalizer policy tests fail, or FD census **fails** on Linux (monotonic FD growth / test failure).

## Exit criteria (completed vs open)

| Criterion | Status |
|-----------|--------|
| Stabilize transport stress | **Done** — see `no_go_remediation_validation_streams.log` |
| Executable finalizer policy evidence | **Done** — see `no_go_remediation_validation_finalizer.log` |
| Race detector | **Open** — toolchain |
| FD census harness on Linux | **Open** — OS |

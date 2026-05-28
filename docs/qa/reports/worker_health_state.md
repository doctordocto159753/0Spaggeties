# QE-003 - Worker health state

- Owner: QA Engineer
- Scope: startup unknown state, degrade/unhealthy transitions, recovery thresholds.
- Evidence:
  - `scripts/qa/qa-run-20260512-213134.log` (`TestHealthLoop_*`)
  - `internal/worker/health_loop_test.go`

## Result

- Status: PASS
- Health loop prefers explicit `HealthURL` when present.
- Startup `unknown` behavior retained until recovery threshold reached.
- Failures transition state to `degraded` and then `unhealthy` with threshold semantics.
- Recovery transition back to `healthy` confirmed after required successful probes.

## Blockers

- None observed.

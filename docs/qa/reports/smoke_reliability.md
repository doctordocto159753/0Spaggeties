# QE-012 - Smoke reliability

- Owner: QA Engineer
- Scope: repeated fake-only critical path verification.
- Evidence:
  - `scripts/qa/qa-run-20260512-213134.log` (`smoke_fake.sh`)

## Result

- Status: PASS
- Smoke suite passed before soak and in each soak iteration.
- Core paths remained green in smoke scope:
  - config/profile safety checks
  - worker failover basics
  - postchiha envelope/replay basics
  - xray builder sanity
  - shared-access safety basics
  - transport full-duplex smoke tests

## Blockers

- None within smoke scope.

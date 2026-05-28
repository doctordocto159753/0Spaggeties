# QE-008 - Postchiha multi-hop route

- Owner: QA Engineer
- Scope: edge selection policy, chain/finalizer metadata propagation, pre-stream retry behavior.
- Evidence:
  - `scripts/qa/qa-run-20260512-213134.log`
  - `internal/postchiha/edge_test.go`
  - `internal/postchiha/dialer_test.go`

## Result

- Status: PASS
- Stateful route selection honors compatibility and role constraints.
- Lab/degraded-style selection remains opt-in controlled.
- Envelope/headers carry expected chain and finalizer metadata.
- Pre-stream retry to next worker validated.

## Blockers

- None observed in fake multi-hop routing scope.

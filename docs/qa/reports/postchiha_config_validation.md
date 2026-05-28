# QE-006 - Postchiha config validation

- Owner: QA Engineer
- Scope: postchiha base/advanced validation, edge capability consistency, finalizer-required defaults.
- Evidence:
  - `scripts/qa/qa-run-20260512-213134.log`
  - `internal/config/config_test.go`
  - `internal/config/validation.go`

## Result

- Status: PASS
- Required pools (`postchi_workers`, `edge_workers`) and uniqueness constraints enforced.
- Incompatible stateful edge capabilities correctly rejected.
- Direct-edge mode rejected when advanced mode is not explicitly enabled.
- Finalizer-required semantics enforced by default.

## Blockers

- None observed in validation path.

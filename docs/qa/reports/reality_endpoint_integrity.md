# QE-004 - Reality endpoint integrity

- Owner: QA Engineer
- Scope: endpoint substitution guard, scanner/tester exclusion, explicit endpoint-only behavior.
- Evidence:
  - `scripts/qa/qa-run-20260512-213134.log`
  - `internal/config/config_test.go`
  - `internal/xray/config_test.go`

## Result

- Status: PASS
- No scanner/tester/cidr/best_ip fields accepted in `reality_server` path.
- REALITY config builder uses explicit configured endpoint metadata.
- No hidden endpoint substitution behavior observed in tested code paths.

## Blockers

- None observed in fake/local test scope.

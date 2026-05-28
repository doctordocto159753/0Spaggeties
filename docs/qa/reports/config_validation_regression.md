# QE-001 - Config validation regression

- Owner: QA Engineer
- Scope: profile boundary validation, base/advanced validation, forbidden field enforcement.
- Evidence:
  - `scripts/qa/qa-run-20260512-213134.log`
  - `internal/config/config_test.go`
  - `internal/config/profiles_test.go`

## Result

- Status: PASS
- Supported profiles accepted: `national_server`, `reality_server`, `postchiha`.
- Deprecated/unsupported profiles rejected (`local`, `foreign_server`, unknown names).
- Base/advanced safety guards enforced (public bind opt-in, URL scheme checks, required fields, env-var-name semantics).
- `reality_server` forbidden discovery/tester/scanner field surface rejected by strict parsing.

## Blockers

- None observed in this campaign for config regression.

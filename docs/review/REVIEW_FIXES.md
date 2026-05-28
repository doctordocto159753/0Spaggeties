# Independent Review Fixes

Date: 2026-05-28

## Summary

The review applied small, targeted hardening fixes only. No transport architecture, wire formats, Postchiha envelopes, Reality behavior, gateway data-plane contracts, or Privacy Core frame compatibility were changed.

## Files Changed

- `internal/gui/web_server.go`
  - Sanitizes config returned to frontend.
  - Shares start validation/posture gate with restart.
  - Uses constant-time local UI token comparison.
  - Adds `Cache-Control: no-store` to the token-bearing HTML page.
- `internal/gui/web_server_test.go`
  - Verifies restart cannot bypass validation.
- `internal/gui/web_server_internal_test.go`
  - Verifies config API redacts unsafe values while preserving safe env-var references.
- `internal/gui/posture.go`
  - Computes public bind from effective HTTP/SOCKS listener config.
  - Scopes public SOCKS5 no-auth warning to SOCKS5 exposure.
- `internal/gui/posture_test.go`
  - Covers public SOCKS5 exposure through effective listener config.
- `internal/config/validation.go`
  - Rejects `mhr_bridge.advanced.verify_ssl=false` in production config.
- `internal/config/config_test.go`
  - Covers the mhr TLS verification rejection.
- `internal/telebridge/config.go`
  - Rejects public client SOCKS5 listeners without password auth.
- `internal/telebridge/config_test.go`
  - Covers public client SOCKS5 rejection.

## Tests Added

- `TestWebAPIConfigGETSanitizesUnsafeValues`
- `TestWebAPIRejectsMissingTokenAndInvalidConfigDisablesStart` restart assertion
- `TestThreatPostureDetectsPublicSOCKS5Host`
- `TestParse_RejectsMHRVerifySSLDisabled`
- `TestLoadConfigRejectsPublicClientSOCKS5WithoutAuth`

## Validation Commands

```powershell
gofmt -w internal\gui\web_server.go internal\gui\web_server_test.go internal\gui\web_server_internal_test.go internal\gui\posture.go internal\gui\posture_test.go internal\config\validation.go internal\config\config_test.go internal\telebridge\config.go internal\telebridge\config_test.go
go test ./internal/gui -count=1
go test ./internal/config -count=1
go test ./internal/telebridge -count=1
go test ./internal/gateway ./internal/privacycore ./internal/dnsstrategy ./internal/fingerprint ./internal/probedefense ./internal/cdnfinalizer ./server/cdn_finalizer -count=1
go test ./tests/integration ./tests/security -count=1
go test ./...
```

## Product Claims

No new security/privacy marketing claims were added. Existing reviewed docs continue to state that 0Spaggeties reduces avoidable signatures and leakage but does not guarantee invisibility, full DPI bypass, universal ECH support, or perfect indistinguishability.

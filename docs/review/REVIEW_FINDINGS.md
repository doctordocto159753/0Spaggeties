# Independent Review Findings

Date: 2026-05-28

Scope reviewed: runtime/gateway lifecycle, Privacy Core framing/writer/scheduler, DNS defaults, active probing handlers, fingerprint carriers, TeleBridge H2/WebSocket/client config, cdn_finalizer stream handling, mhr_bridge config/GAS path, GUI backend, observability redaction, and public security claims.

## Fixed Findings

| Severity | Component | File/Line | Issue | Risk | Fix | Tests |
|---|---|---:|---|---|---|---|
| High | GUI backend | `internal/gui/web_server.go:158` | `GET /api/config` returned the in-memory config directly. If an invalid or hand-edited config contained raw secret-like values, they could enter frontend state. | Raw auth keys, password values, target metadata, or ECH config material could be exposed in the local UI. | Added field-aware frontend config sanitization while preserving safe env-var names. | `internal/gui/web_server_internal_test.go:14` |
| High | GUI backend | `internal/gui/web_server.go:237` | `/api/restart` stopped and started runtime without re-running validation and threat-posture blocking checks. | A config blocked by `/api/start` could still be launched via restart. | Restart now uses the same validation/posture gate as start. | `internal/gui/web_server_test.go:70` |
| High | mhr_bridge config | `internal/config/validation.go:633` | `mhr_bridge.advanced.verify_ssl: false` was accepted in production config. | GAS/fronted TLS could be run with certificate verification disabled. | Config validation rejects `verify_ssl=false`; unit tests can still construct fake GAS clients directly. | `internal/config/config_test.go:475` |
| High | TeleBridge config | `internal/telebridge/config.go:320` | Client role accepted a public SOCKS5 bind with `auth_mode: none`. | Standalone client role could expose an unauthenticated local proxy to the network. | TeleBridge client config rejects public SOCKS5 binds unless password auth is enabled. | `internal/telebridge/config_test.go:225` |
| Medium | GUI posture | `internal/gui/posture.go:101` | Threat posture only considered `base.listen_host` for public bind and could miss effective listener hosts. | GUI warnings could under-report or misclassify public listener exposure. | Posture now evaluates effective HTTP CONNECT and SOCKS5 listener hosts; SOCKS5 no-auth warning is scoped to SOCKS5. | `internal/gui/posture_test.go:40` |
| Low | GUI backend | `internal/gui/web_server.go:142` | UI API token comparison used normal string equality and HTML response lacked `Cache-Control: no-store`. | Minor local hardening gap for token handling and browser cache. | Added constant-time token comparison and no-store on the bootstrap page. | Covered by GUI API tests. |

## Deferred Findings

| Severity | Component | File/Line | Issue | Risk | Deferred Reason | Recommended Follow-up |
|---|---|---:|---|---|---|---|
| Medium | TeleBridge endpoint rotation | `internal/telebridge/carrier/fallback.go:20`, `internal/telebridge/dialer.go:153` | If primary H2 fails and WebSocket fallback succeeds, the dialer reports overall success for the originally selected primary endpoint. | Primary endpoint health can be over-optimistic after fallback recovery. | Correct fix needs carrier result classification that reports primary and fallback outcomes separately. | Add a carrier result envelope or callback so primary failure and fallback success are both reported without rotating mid-stream. |
| Medium | Runtime lifecycle | `internal/app/runtime.go:73` | `Start` returned once manager goroutine launched, before listeners were proven bound. | GUI/CLI could briefly report start success before failed state appeared. | Fixed: gateway services now report listener readiness and `Runtime.Start` waits for readiness or failed startup. | `internal/app/runtime_test.go` |
| Medium | ECH on Windows | `internal/ech/dns_https.go:27` | `SystemHTTPSResolver` discovered resolvers from `/etc/resolv.conf`, which is not portable to Windows. | ECH DNS HTTPS/SVCB discovery could report unavailable on the primary Windows platform unless static ECH config was used. | Fixed: ECH discovery accepts explicit endpoint resolver config and returns actionable Windows diagnostics when system HTTPS/SVCB discovery is unavailable. | `internal/ech/ech_test.go` |
| Low | Boolean defaults | `internal/ech/config.go:76`, `internal/dnsstrategy/validation.go:14` | Some bool fields cannot distinguish absent from explicit false during defaults. | Operator intent can be silently overridden for selected controls. | Requires pointer-bool schema migration or explicit mode fields. | Convert ambiguous controls to `*bool` or explicit enum modes in the next config migration. |

## Inspected Files

- `internal/app/runtime.go`
- `internal/gateway/manager.go`
- `internal/gateway/gateway.go`
- `internal/gateway/socks5.go`
- `internal/privacycore/codec.go`
- `internal/privacycore/writer.go`
- `internal/privacycore/scheduler.go`
- `internal/dnsstrategy/validation.go`
- `internal/probedefense/probedefense.go`
- `internal/fingerprint/tls.go`
- `internal/fingerprint/headers.go`
- `internal/telebridge/dialer.go`
- `internal/telebridge/relay_service.go`
- `internal/telebridge/config.go`
- `internal/telebridge/carrier/h2.go`
- `internal/telebridge/carrier/websocket.go`
- `internal/telebridge/carrier/fallback.go`
- `server/cdn_finalizer/server.go`
- `internal/cdnfinalizer/dialer.go`
- `internal/mhrbridge/gas/client.go`
- `internal/config/validation.go`
- `internal/gui/web_server.go`
- `internal/gui/controller.go`
- `internal/gui/posture.go`
- `internal/observability/support_bundle.go`
- `README.md`
- `README.fa.md`
- `CURRENT_LIMITATIONS.md`
- `docs/SECURE_ALIGNMENT.md`

# CURRENT_LIMITATIONS

This file tracks active limitations for `0Spaggeties` in `V0.3`.

## Runtime and gateway

- HTTP CONNECT and SOCKS5 are both wired in runtime and can be enabled per config.
- Default behavior remains HTTP CONNECT enabled, SOCKS5 disabled unless configured.

## GUI

- Minimal local web GUI MVP is implemented in `cmd/0spaggeties-gui`.
- The GUI can choose profiles, edit focused config fields, save config, start/stop/restart runtime, show status, show threat warnings, and view sanitized events.
- This is not a full native Windows desktop frontend and does not install certificates or change system proxy settings.

## mhr_bridge

- `bootstrap_worker` and `direct_worker` stream paths are implemented.
- Supported mhr paths in the current build: `bootstrap_worker` and `direct_worker` only.
- Production Apps Script deployment artifact exists at `apps-script/mhr_bridge/` for `bootstrap_worker`, bounded `legacy_gas_json` request/response compatibility, and `raw_tcp_bootstrap` delegation.
- Apps Script does not carry raw TCP and does not implement `direct_google`.
- The current Go client forwards `X-MHR-Bootstrap-Ticket`; production Worker deployments must verify the HMAC ticket per `docs/mhr_bridge/BOOTSTRAP_TICKET_SPEC.md`.
- `legacy_gas_json`: request/response only; it is not a transparent HTTP CONNECT/SOCKS stream backend.
- `direct_google`: not operational in current build.
- `legacy_gas_json` and `direct_google` are rejected at config validation:
  - `mhr_bridge mode legacy_gas_json is request/response only and cannot back HTTP CONNECT/SOCKS streams`
  - `mhr_bridge mode direct_google is not implemented in V0.3`
- Raw TCP requires TeleBridge, `cdn_finalizer`, or Worker stream; `raw_tcp_bootstrap` is delegation only.
- Worker plaintext target headers are disabled by default; target metadata is carried in sealed route token.
- Compatibility mode `advanced.legacy_target_headers: true` exists for legacy interop and is less private.

## cdn_finalizer

- Production client requests keep target host/port only in sealed route metadata.
- Compatibility mode `advanced.compat.expose_target_headers: true` is available for legacy interop and is less private.
- Privacy Core is available only as an optional compatible stream record layer; it is disabled by default.
- Privacy Core negotiation mismatches, including a client request to a disabled server, are rejected before target egress dialing.
- Active-probing defense returns generic unauthenticated failures, but endpoint indistinguishability is not guaranteed.

## TeleBridge standalone

- `telebridge-node` supports relay role.
- `telebridge-node --role=client` now runs a local SOCKS5 listener and forwards through TeleBridge client dialer.
- TeleBridge WebSocket fallback is implemented beside `h2_post`; it is not a browser indistinguishability claim and HTTP/2 RFC8441 remains disabled by default.
- Hybrid role is available for development/testing and should not be treated as production deployment topology.
- Privacy Core can be enabled on the TeleBridge stream path when both client and relay are configured.
- Privacy Core negotiation mismatches, including a client request to a disabled relay, are rejected before target egress dialing.

## P1/P2 secure transport controls

- Signature/fingerprint validation reduces avoidable TLS/ALPN/HTTP2/header/WebSocket/DNS inconsistencies; it does not guarantee indistinguishability.
- TeleBridge `h2_post` and WebSocket carriers consume fingerprint TLS/ALPN/header policy; other profile transports are not globally rewritten.
- Default outbound carrier headers do not include `0Spaggeties` product-branded `User-Agent` values.
- WebSocket health checks reuse stream-path fingerprint TLS/SNI/ALPN policy and do not send route tokens.
- `chrome_like` is best-effort only and fails unless uTLS is explicitly wired.
- Privacy Core traffic profiles are shaping presets, not impersonation profiles.
- TeleBridge endpoint rotation is wired through health-aware providers for `h2_post` and WebSocket fallback. `cdn_finalizer` still uses its profile-local endpoint pool in P1.1.
- Auth keyrings are config-level for TeleBridge and `cdn_finalizer`.
- Shared replay backend foundations exist for multi-finalizer/multi-relay route-token replay; Redis is a fail-closed configuration/interface foundation and requires deployment adapter validation before production use.
- Privacy Core frame replay remains per stream/process unless a deployment explicitly wires shared multi-node session replay.
- Public health endpoints are intentionally generic; detailed health must use admin health with loopback or bearer-token protection.
- ECH client-side TLS config support exists for compatible TeleBridge and `cdn_finalizer` endpoint paths. Real ECH still requires provider/CDN/domain control-panel support and DNS HTTPS/SVCB ECH records. 0Spaggeties cannot force ECH on unsupported infrastructure.
- On Windows, ECH HTTPS/SVCB discovery should use an explicit endpoint resolver or static ECHConfigList when system HTTPS/SVCB resolver discovery is unavailable.
- ECH is not applied to Reality/Xray, legacy Apps Script paths, or user target domains.
- Adaptive shaping is opt-in, bounded, and disabled by default; it is not adaptive evasion.
- Soak/race/FD/resource scripts exist, but production claims require operators to run and archive their results in the deployment environment.

## DNS and network posture

- Target DNS defaults to remote resolution; client-side local target resolution is blocked by default.
- Endpoint DNS supports scoped aliases, pins, resolver rules, `expect_ips`, and `skip_fallback`.
- DoH/DoT are disabled by default.
- UDP/443 and QUIC are disabled/rejected by default.
- QUIC is not implemented in P2. Future QUIC enablement requires explicit experimental acknowledgement and separate threat review.
- These controls reduce DNS leakage and resolver dependency; they do not guarantee full invisibility.

## Release readiness

- Unit/integration/security tests are passing locally via `go test ./...`.
- Production readiness still requires operator-side soak/race/FD/deployment gates in real infrastructure.
- Do not market this build as fully secure, DPI-resilient, traffic-analysis-resistant, or production-ready until soak/race/FD/security deployment gates pass.

# Secure Alignment

This document maps P1/P2 controls to the secure.pdf-derived concerns. 0Spaggeties reduces avoidable signatures and leaks; it does not guarantee invisibility or full DPI bypass.

## 1. Behavioral DPI

Controls: Privacy Core traffic profiles, bounded adaptive shaping, fingerprint strategy, active-probing generic responses.

Limitations: no guarantee of indistinguishability.

## 2. Entropy Monitoring

Controls: authenticated PAD/COVER frames and workload-aware shaping.

Limitations: encrypted streams still have high entropy.

## 3. Packet-Size Distribution

Controls: bounded padding, block padding, and profile-specific shaping for browsing, bulk, and AI/chat workloads.

Limitations: overhead and latency tradeoffs remain.

## 4. Timing Analysis

Controls: optional jitter, coalescing fields, and low-latency/browsing/telegram-like policies.

Limitations: latency-sensitive apps cannot use aggressive jitter.

## 5. DNS Restrictions

Controls: remote target resolution by default, scoped endpoint DNS pins/rules, DoH/DoT disabled by default, and post-resolve policy.

Limitations: remote resolver trust remains. ECH can reduce ClientHello/SNI metadata only when the provider/CDN/domain supports it and publishes the needed DNS HTTPS/SVCB records.

## 6. FQDN/IP/Port Whitelisting

Controls: endpoint scopes, allowed ports, post-resolve policy, endpoint rotation.

Limitations: resilient infrastructure still requires operator-managed endpoint configuration.

## 7. QUIC/WARP/WireGuard Signatures

Controls: QUIC disabled, UDP/443 rejected, h3 ALPN rejected.

Limitations: no QUIC fallback in P2.

## 8. Active Probing

Controls: generic unauthorized responses, optional uniform delay, invalid-attempt rate limiting, no pre-auth version leak.

Limitations: deployment-specific behavior still matters.

## 9. TLS/HTTP2 Fingerprint

Controls: profile-aware fingerprint strategy, ALPN validation, HTTP/2 settings validation, TeleBridge carrier wiring for TLS ServerName/ALPN/profile headers, and no default `0Spaggeties` product-branded outbound `User-Agent`.

Limitations: `chrome_like` is best-effort only; ECH is provider-dependent and cannot be forced locally. ECH does not enable QUIC or h3.

## 10. Negotiation Side Effects

Controls: Privacy Core missing/unknown/disabled-server mismatches are rejected before `cdn_finalizer` or TeleBridge target egress dialing.

Limitations: multi-node replay needs a configured shared backend; soak/race/FD validation must be run in the deployment environment.

## 11. Replay and Key Lifecycle

Controls: config-level keyrings and shared replay backend foundations for multi-finalizer/multi-relay deployments.

Limitations: memory replay is process-local; Redis/shared backend deployments must be validated and monitored.

## 12. Release Gates

Controls: QA scripts, release gate docs, formal threat model, and security review checklist.

Limitations: scripts prove only what was run in the target environment; not-run gates block production maturity claims.

## mhr status

Supported mhr stream modes remain `bootstrap_worker` and `direct_worker`. `legacy_gas_json` is bounded HTTP/HTTPS request/response compatibility only and is rejected as a transparent HTTP CONNECT/SOCKS backend. `direct_google` is not operational in this build and is rejected by config validation.

The Apps Script artifact under `apps-script/mhr_bridge/` validates `bootstrap_worker`, bounded `legacy_gas_json`, and `raw_tcp_bootstrap` delegation requests. It is not a raw TCP relay, WebSocket tunnel, MTProto carrier, SSH carrier, or full-duplex stream engine.

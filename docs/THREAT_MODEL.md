# Threat Model

## Scope

0Spaggeties protects compatible stream paths with route-token authentication, replay checks, remote target DNS defaults, optional Privacy Core framing, endpoint policy, active-probing hardening, and support-bundle redaction.

## Assets protected

- route tokens and auth keys
- Privacy Core keys and frame metadata
- target host/port metadata where sealed route tokens are used
- local target DNS privacy by default
- user-facing support bundles and logs

## Non-goals

0Spaggeties is not Tor, is not an anonymity guarantee, and does not prove indistinguishability. It does not implement QUIC, cannot use ECH without provider support, does not implement UDP/ICMP transport, and does not provide universal DPI bypass.

## Adversary model

The model includes behavioral and payload DPI, entropy monitoring, packet-size/timing analysis, FQDN/IP/port whitelisting, forced DNS resolvers, DoH/DoT blocking, active probing, and strict UDP/IPv6/ICMP policy environments.

## secure.pdf mapping

Controls map to Privacy Core, DNS Control Plane, active-probing defense, fingerprint validation, endpoint/key rotation, and QA gates. Limitations remain for high-entropy encrypted traffic, timing correlation, endpoint IP visibility, provider-dependent ECH, and deployment-specific signatures.

## Attack surfaces and trust boundaries

Local gateways must stay profile-neutral. GUI code must not implement network protocols. Relays/finalizers enforce auth, replay, and destination policy server-side. Workers must not become open proxies. Support bundles must never include CA private keys, raw tokens, raw targets, full deployment IDs, or endpoint URLs.

## Profile-specific risks

- `mhr_bridge`: `google_ip`, `front_domain`, and `gas_host` must remain separate; `legacy_gas_json` is request/response only and `direct_google` is unsupported. Apps Script can broker bootstrap/delegation tickets and bounded HTTP/HTTPS fetches, but must not be treated as a raw stream carrier.
- Postchiha: two-layer envelope semantics must be preserved.
- Reality: Xray lazy-start behavior remains profile-controlled and is not wrapped with Privacy Core.
- Apps Script legacy paths are not arbitrary full-duplex stream privacy carriers.

## Remaining limitations

Traffic shaping reduces avoidable regularity but does not guarantee invisibility. Chrome-like fingerprinting is best-effort. ECH depends on provider/CDN/domain support. QUIC is disabled by default. Real deployments must pass soak, race, FD/handle, DNS leak, active-probing, key rotation, replay, and support-bundle gates before production security claims.

## Test coverage map

Coverage includes unit/integration/security tests for gateway behavior, Privacy Core, DNS strategy, active probing, support bundles, TeleBridge, `cdn_finalizer`, endpoint/key rotation foundations, replay backends, and artifact presence. Soak/race/FD scripts are release gates and must be run by operators.

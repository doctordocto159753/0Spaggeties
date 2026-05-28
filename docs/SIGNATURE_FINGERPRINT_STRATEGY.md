# Signature and Fingerprint Strategy

0Spaggeties uses a profile-aware signature control layer. The goal is to reduce avoidable inconsistencies, not to guarantee invisibility or full DPI bypass.

## Principles

- TLS, ALPN, HTTP/2, headers, WebSocket, DNS posture, and active-probe behavior must be internally consistent.
- `default` uses Go stdlib TLS and compatibility-first behavior.
- `conservative` keeps strict TLS verification, stable headers, and minimal unusual behavior.
- `chrome_like` is best-effort only. It requires explicit uTLS wiring and is never the global default.
- `cdn_like` preserves DialAddr/TLS SNI/HTTP Host separation and forbids target metadata headers.
- `api_client` avoids fake browser header clutter.
- Default outbound carrier headers do not include `0Spaggeties` product branding in `User-Agent`.
- Explicit custom `User-Agent` values containing `0Spaggeties` are rejected by secure fingerprint validation.
- `low_noise` avoids random fingerprint churn and is useful for diagnostics.
- `custom_dev_only` is rejected in production unless development mode is explicitly acknowledged.

## Non-claims

- No claim of indistinguishability.
- No claim of perfect Chrome fingerprint.
- ECH is provider/CDN/domain dependent. Operators must enable it in the provider/CDN/domain control panel where available and publish required DNS HTTPS/SVCB ECH records; 0Spaggeties cannot force ECH on unsupported infrastructure.
- For compatible TeleBridge and `cdn_finalizer` endpoint paths, ECHConfigList can be discovered from endpoint HTTPS/SVCB DNS or supplied explicitly and injected into Go TLS. This does not imply QUIC, h3, or browser indistinguishability.
- No QUIC or HTTP/3 support in P2.
- No formal indistinguishability proof; soak/race/FD gates and formal threat-model validation remain release gates.

# P1 Security Summary

P1 turns the P0 secure transport foundations into a more product-grade posture:

- Signature/fingerprint validation for TLS, ALPN, HTTP/2, headers, DNS posture, WebSocket, active probing, and QUIC posture.
- TeleBridge WebSocket fallback with route-token auth and optional Privacy Core wrapping.
- Default carrier headers avoid `0Spaggeties` product-branded User-Agent values.
- Privacy Core negotiation mismatches are rejected before egress target dialing in `cdn_finalizer` and TeleBridge.
- Endpoint rotation state model and existing auth keyring rotation coverage.
- Privacy Core traffic profiles for workload-aware shaping.
- GUI/backend threat posture warnings.
- Secure alignment documentation against secure.pdf-derived concerns.

P1 does not claim perfect invisibility, complete DPI resistance, perfect browser mimicry, ECH support, QUIC support, adaptive shaping, multi-finalizer distributed replay, or completion of soak/race/FD deployment gates.

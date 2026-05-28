# WebSocket Fingerprint Policy

TeleBridge WebSocket fallback is an HTTP/1.1 WebSocket transport, not a browser-emulation claim.

- Route tokens are sent in headers, never URL query parameters.
- Target metadata is sealed in route tokens, never URL query parameters or default plaintext headers.
- Missing and invalid tokens receive generic active-probing responses.
- WebSocket fallback is endpoint-policy controlled and is used after endpoint/capability failure, not after auth or policy denial.
- Privacy Core negotiation is supported over WebSocket when both client and relay enable it.
- Privacy Core request/version mismatches are rejected before any relay target egress dial.
- WebSocket health checks reuse the same fingerprint TLS/SNI/ALPN policy as the stream path and never send route tokens.
- Default WebSocket outbound headers do not include `0Spaggeties` product-branded `User-Agent`.
- HTTP/2 RFC8441 WebSocket remains disabled by default.

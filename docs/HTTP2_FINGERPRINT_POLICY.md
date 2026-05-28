# HTTP/2 Fingerprint Policy

P1 validates HTTP/2 settings and ALPN consistency instead of forcing impossible browser fingerprints.

- `h2_post` carriers require `h2` ALPN.
- HTTP/1.1 WebSocket fallback uses `http/1.1`; HTTP/2 RFC8441 is disabled unless explicitly supported.
- `h3` ALPN is rejected while QUIC is disabled.
- Default HTTP/2 settings are conservative: initial window `65535`, max frame size `16384`, max concurrent streams `100`, push disabled.
- Invalid frame sizes are rejected.
- Header and pseudo-header ordering remain library-controlled where Go does not expose safe controls.
- Target host/port must not appear in plaintext headers by default.

# GUI Threat Warnings

P1 adds backend posture models for GUI and support workflows.

## Blocking warnings

- Insecure TLS in production.
- Public SOCKS5 without auth.
- Plaintext target headers in production.
- Unsupported mhr mode.
- QUIC enabled in production.
- Local target DNS resolution enabled in secure mode.

## High warnings

- Privacy Core disabled.
- Active probing defense disabled.
- DNS local resolution allowed.
- Missing key rotation for production.
- Single-key mode in production-oriented configs.

## Medium and info warnings

- Padding, jitter, or cover disabled.
- WebSocket fallback disabled.
- Custom traffic profile.
- `chrome_like` selected as best-effort.
- ECH deferred to P2.

Warnings are deterministic and sanitized before entering frontend state or support bundles.

P1.1 computes endpoint rotation, active-probe defense, key rotation, and TeleBridge WebSocket fallback from the effective config instead of hardcoded defaults.

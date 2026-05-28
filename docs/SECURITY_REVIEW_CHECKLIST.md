# Security Review Checklist

- Crypto: AEAD only, HKDF session keys, direction-separated nonce salts, authenticated security-relevant headers, no plaintext/ciphertext logging.
- Replay/key rotation: old keys open only, active key seals, expired keys reject, replay namespace includes audience/key/profile/purpose, raw IDs never logged.
- DNS leak: target DNS remote by default, endpoint DNS scoped, DoH/DoT opt-in only, private post-resolve policy enabled where applicable.
- Active probing: missing/invalid tokens generic, no pre-auth version leak, uniform delay/rate limit configured, no token/target in logs.
- Endpoint/fingerprint: SNI/Host/Authority separation preserved, ALPN consistent, QUIC/h3 rejected, no product-branded default outbound UA.
- Support bundle: no CA private keys, secrets, tokens, raw targets, full deployment IDs, raw endpoint URLs, or key material.
- GUI warnings: insecure TLS, public unauthenticated SOCKS5, target header exposure, unsupported mhr modes, local target DNS, and disabled active probing are visible.
- Release gates: `go test ./...`, targeted integration/security tests, race, soak, FD/handle, resource baseline, DNS leak, active probing, replay, and support-bundle gates.

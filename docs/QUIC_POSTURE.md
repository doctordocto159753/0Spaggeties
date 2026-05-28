# QUIC Posture

0Spaggeties does not implement QUIC in P2.

## Default

- QUIC disabled.
- UDP/443 rejected.
- h3 ALPN rejected.
- SOCKS5 UDP ASSOCIATE rejected.

QUIC can be useful technically, but the current threat model treats UDP and QUIC-like traffic as sensitive in strict networks. Any future QUIC support must be experimental, explicitly acknowledged, and threat-reviewed.

## Config surface

```yaml
quic:
  enabled: false
  experimental: true
  require_explicit_acknowledgement: true
```

Production validation rejects accidental QUIC enablement in this build.

# Privacy Core MVP

`0Spaggeties` includes an optional Privacy Core stream record layer for compatible opaque stream profiles.

## Status

- Default: disabled.
- Wire version: `pc_v1`.
- Implemented frame types: `DATA`, `PAD`, `COVER`, `PING`, `PONG`, `CLOSE`, `RESET`.
- Reserved frame types: `ERROR`, `REKEY`.
- Integrated compatible paths: `cdn_finalizer` stream path and TeleBridge H2 stream path.
- Full `privacy_core` config is passed to compatible stream wrappers, so enabled timing, padding, and cover settings apply to real `cdn_finalizer` and TeleBridge streams.
- Not integrated into Reality, legacy GAS JSON, direct Google mode, or Postchiha envelope internals.

## Security properties

- AES-256-GCM frame encryption.
- HKDF-SHA256 per-session key derivation.
- Direction-separated `client_to_server` and `server_to_client` keys.
- Associated data binds magic, version, frame type, flags, key id, session id, sequence, ciphertext length, profile, and purpose.
- Receiver replay checks include tracking id, sequence number, timestamp window, session id, key id, profile, and purpose.
- PAD/COVER are authenticated encrypted frames and are discarded after verification.
- `encryption.key_env` is required when Privacy Core is enabled. Compatible integrations resolve a separate Privacy Core secret from that env var instead of silently falling back to profile route-token secrets.

## Limits

Privacy Core reduces protocol fingerprint stability for compatible streams. It does not guarantee invisibility, DPI resistance, or traffic-analysis resistance. Timing, packet-size distribution, endpoint reputation, and infrastructure allowlists remain external risks.

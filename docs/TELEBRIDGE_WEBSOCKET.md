# TeleBridge WebSocket Fallback

P1 adds WebSocket fallback beside the existing `h2_post` TeleBridge carrier.

## Behavior

- Preferred carrier remains `h2_post`.
- Fallback carrier is `websocket` when configured.
- Multiple WebSocket fallback endpoints are selected through the health-aware endpoint provider.
- Network failures can move a fallback endpoint into cooldown; auth or policy denial does not rotate endpoints.
- WebSocket uses full-duplex binary messages.
- Route token is required before relay egress.
- Privacy Core can wrap the WebSocket carrier if both sides advertise and accept `pc_v1`.
- Privacy Core requirement/version checks happen before target egress dialing.
- Auth, replay, destination policy, and active-probing defense remain unchanged.

## Safety rules

- No route token in URL.
- No target metadata in URL/query/header.
- No fallback after auth or policy denial.
- Fingerprint policy is applied to WebSocket TLS ServerName/ALPN/profile headers while preserving endpoint Host/Authority separation.
- WebSocket is not QUIC, not HTTP/3, and not browser indistinguishability.

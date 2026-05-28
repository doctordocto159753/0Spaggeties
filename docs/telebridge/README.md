# TeleBridge (Chapter 9 MVP)

TeleBridge is an opaque TCP stream bridge for Telegram-style traffic.

## Scope

- SOCKS5/stream ingress is treated as opaque bytes.
- Route metadata is AEAD-sealed (`X-TeleBridge-Route`).
- Relay validates auth + replay + destination policy before TCP egress.
- HTTP/2 POST streaming is the MVP carrier (`/telebridge/stream`).

## Non-scope

- MTProto decode/encode
- Telegram API/client implementation
- Web Telegram emulation

## Run relay

```bash
export TELEBRIDGE_AUTH_KEY=change-me
go run ./cmd/telebridge-node -config ./deploy/telebridge/config.relay.example.yaml
```

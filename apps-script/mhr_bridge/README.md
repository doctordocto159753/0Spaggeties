# mhr_bridge Apps Script Bootstrap Broker

This Apps Script artifact matches the current 0Spaggeties `mhr_bridge` Apps Script compatibility contract.

## What it does

- Receives the Go client POST JSON contract.
- Validates `auth_key` from Script Properties.
- Supports `mode: "bootstrap_worker"` for Worker bootstrap tickets.
- Supports `mode: "legacy_gas_json"` for bounded HTTP/HTTPS request/response compatibility.
- Supports `mode: "raw_tcp_bootstrap"` as delegation only; it returns a signed descriptor for a stream-capable path.
- Validates target host/port and denies private, loopback, link-local, localhost, IPv6 literal, and invalid targets.
- Issues a short-lived HMAC-signed bootstrap ticket for the Worker.

## What it does not do

- It does not carry raw TCP streams.
- It does not tunnel SOCKS5, MTProto, SSH, IMAP, or arbitrary opaque protocols.
- It does not implement `direct_google`.
- It does not make Apps Script a full-duplex transport.

## Required Script Properties

- `MHR_AUTH_KEY`: shared auth key sent by the Go client.
- `MHR_TICKET_SECRET`: HMAC secret used to sign Worker-verifiable bootstrap tickets.
- `MHR_ALLOWED_PORTS`: optional comma-separated ports, default `80,443`.
- `MHR_TICKET_TTL_SECONDS`: optional TTL, default `30`, maximum `300`.
- `MHR_LEGACY_ALLOWED_METHODS`: optional comma-separated methods, default `GET,POST,PUT,DELETE,HEAD`.
- `MHR_LEGACY_MAX_BODY_BYTES`: optional request body cap, default `262144`.
- `MHR_LEGACY_MAX_RESPONSE_BYTES`: optional response body cap, default `1048576`.
- `MHR_LEGACY_ALLOWED_SCHEMES`: optional schemes, default `http,https`.

## Request

See `examples/request.json`, `examples/legacy_request.json`, and `examples/raw_tcp_bootstrap_request.json`.

## Response

Success:

```json
{
  "ticket": "...",
  "expires_in": 30
}
```

Failure:

```json
{
  "error": "forbidden"
}
```

Errors are intentionally generic. The script does not expose whether auth, mode, target policy, quota, or server setup caused the failure.

## Deployment

See `DEPLOYMENT.md`.

Detailed contracts:

- `docs/mhr_bridge/BOOTSTRAP_TICKET_SPEC.md`
- `docs/mhr_bridge/LEGACY_GAS_JSON.md`
- `docs/mhr_bridge/RAW_TCP_LIMITATION.md`

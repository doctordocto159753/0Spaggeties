# mhr_bridge Bootstrap Ticket Spec

The Apps Script `bootstrap_worker` and `raw_tcp_bootstrap` handlers issue short-lived tickets for stream-capable Worker or TeleBridge paths.

## Format

```text
base64url(json_payload) + "." + base64url(hmac_sha256(json_payload, MHR_TICKET_SECRET))
```

Padding is omitted from both base64url parts.

## Payload

Canonical JSON field order:

```json
{
  "audience": "mhr-worker",
  "expires_at": 1760000030,
  "issued_at": 1760000000,
  "mode": "bootstrap_worker",
  "nonce": "uuid",
  "target_host": "example.com",
  "target_port": 443
}
```

Required claims:

- `audience`: must be `mhr-worker`.
- `mode`: must be `bootstrap_worker`.
- `issued_at`: Unix seconds.
- `expires_at`: Unix seconds; short TTL, default 30 seconds.
- `nonce`: unique random value.
- `target_host` and `target_port`: must match the route/policy expected by the Worker.

For `raw_tcp_bootstrap`, `mode` is `raw_tcp_bootstrap` and the payload may include `carrier: "telebridge"` or `carrier: "worker_stream"`. That ticket is delegation-only; Apps Script never carries raw TCP bytes.

## Worker compatibility status

The current Go client forwards the ticket to the Worker in `X-MHR-Bootstrap-Ticket`. The repository does not currently include the production Worker verifier for this Apps Script ticket. Worker deployments must implement this verification before trusting the ticket.

Verification requirements:

1. Split ticket into two parts.
2. Base64url-decode payload and signature.
3. Recompute HMAC-SHA256 over the exact payload bytes using `MHR_TICKET_SECRET`.
4. Constant-time compare signatures.
5. Parse payload JSON.
6. Enforce `audience`, `mode`, expiry, clock skew, nonce replay protection, target policy, and target match.

The Worker must not log raw tickets, secrets, or target metadata.

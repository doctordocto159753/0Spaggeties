# national_server worker

This directory holds the canonical artefacts for a national_server Worker.

Falafel's `national_server` profile dials these workers over HTTP/2 and
delegates the TCP outbound to them. The Worker is responsible for:

- accepting a POST request with a sealed routing token in the
  `Falafel-Routing` header,
- verifying the token using the shared `FALAFEL_NATIONAL_SECRET`,
- enforcing the target policy (allowed ports, no private IPs),
- opening a TCP socket to the target and streaming bytes back.

## DNS, IPv6, and hostname policy

Workers `connect({ hostname })` effectively targets IPv4 public hostnames or
IPv4 literals resolved by the platform. This template **rejects IPv6 literals,
bracketed addresses, and any hostname containing `:`** (including accidental
`host:port` strings) to stay fail-closed. Hostnames that are not obviously
private are still resolved by the platform; operators should rely on egress
controls and Falafel’s client-side pooling because the Worker cannot reliably
implement a full SSRF-safe resolver without additional infrastructure.

## Files

- `national_handler.mjs` — fetch implementation (injectable TCP `connect` for tests).
- `worker.example.js` — Workers entry wrapping `national_handler.mjs`.
- `env.example` — declared environment variables (names only, no values).
- `wrangler.toml.example` — example deployment manifest.

The example files are templates. Operators must fill in real values in a
private environment and never commit them.

## Health endpoint

Falafel's WorkerPool probes `GET /health` by default. The expected
response is HTTP 200 with any body. Cache headers should disable caching.

## Forbidden behavior

- The Worker must not substitute, discover, or scan endpoints on behalf
  of Falafel. Endpoint selection happens client-side in the WorkerPool.
- The Worker must not log the decrypted target.
- The Worker must not extend session lifetime beyond its configured
  maximum.

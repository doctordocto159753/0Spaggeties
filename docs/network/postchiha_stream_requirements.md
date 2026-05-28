# postchiha multi-hop streaming requirements

This file extends `docs/network/streaming_requirements.md` for the postchiha chain.

## Endpoint identity on each hop

Every HTTP/TLS leg (laptop → national, national → edge, edge → finalizer when HTTP/TLS) follows `docs/network/endpoint_identity_separation_contract.md`:

- TCP connect uses `dial_addr`.
- TLS uses `tls_server_name` for SNI and certificate validation (even if `dial_addr` is an IP).
- Requests use `:authority` / `Host` = `http_authority` and request path = `stream_path`.
- Health uses configured `health_url` only.

`final_target` is not used for any of these on intermediate hops; it exists only in the inner payload decrypted at the finalizer (normal mode).

## Worker hardening and production HTTP/2

National and edge Workers **inherit** `docs/network/worker_runtime_hardening_contract.md`. Production streaming to/from these Workers assumes **HTTP/2** (`h2` via ALPN) per `national_server_contract.md` unless a documented exception applies.

## Final-target resolution

In **finalizer-required** mode, national and edge hops **forward** bytes and metadata only; they **do not** resolve or connect to the inner **final_target**. Only the finalizer decrypts and dials (after policy), except **direct-edge** advanced mode where the edge enforces **finalizer-equivalent** policy before dialing.

## Hop-by-hop lifecycle

1. Local gateway accepts the inbound application stream.
2. Postchiha engine selects national Worker, edge Worker, and finalizer.
3. Engine builds outer envelope and inner encrypted payload.
4. Engine opens a streaming request to the selected national Worker using that Worker’s `dial_addr`, `tls_server_name`, `http_authority`, and `stream_path`.
5. National Worker validates outer metadata and opens a streaming request to the selected edge using **that edge’s** explicit dial/TLS/authority fields.
6. Edge validates capability constraints and opens a streaming request to the selected finalizer using **the finalizer leg’s** explicit dial/TLS/authority fields when HTTP/TLS is used.
7. Finalizer decrypts inner payload, enforces destination policy, and opens the final outbound connection.
8. Bytes flow bidirectionally across every hop.
9. EOF, half-close, error, timeout, or cancellation propagates through the path.
10. Every hop releases resources.

If direct-edge mode is enabled, step 6 applies **the same destination policy intent as the finalizer** (`docs/network/finalizer_destination_policy.md`) at the edge **before** dialing the final destination; inner payload must remain protected from logging on national/edge.

## Stream establishment

For postchiha, the stream is established when the selected path commits to streaming. This occurs when the finalizer has accepted the inner payload and the upstream HTTP chain has returned a successful streaming response, or when any payload byte flows.

All retries before that point must remain bounded by `retry.max_attempts` and per-attempt timeout. After that point, retry is forbidden.

## Path pinning

Each established stream is pinned to:

- selected national Worker
- selected edge Worker
- selected finalizer
- selected final destination connection

No hop may change its upstream after establishment. Health updates and edge capability changes affect only future streams.

## Backpressure propagation

Backpressure must propagate across the whole chain:

- slow local application slows national Worker reads
- slow national Worker slows edge reads
- slow edge slows finalizer reads
- slow destination slows all upstream reads

Implementations must use bounded buffers and streaming copies. No hop may spool an entire stream body to memory or disk.

## Half-close propagation

When supported by the runtime:

- client write EOF propagates as upstream write half-close toward the final destination
- destination write EOF propagates back toward the local application
- the reverse direction remains open until it also closes or errors

If a platform cannot express TCP half-close, the implementation must document the limitation and close conservatively without deadlock.

## EOF behavior

Clean EOF from any hop must:

- stop copying in that direction
- signal write close to the next hop when possible
- continue the opposite direction when supported
- close the stream when both directions are complete
- release replay, buffer, counter, and context resources

Unexpected EOF or reset after establishment is a terminal stream failure. It must not trigger replay or migration.

## Edge timeout handling

Each edge declares `max_stream_duration` and `allow_stateful_tunnel`.

Rules:

- stateful streams require `allow_stateful_tunnel: true`
- `max_stream_duration` must be long enough or `unbounded`
- selectors must reject incompatible edges before establishment
- an edge timeout after establishment is a stream failure
- periodic reconnect is forbidden for live tunnels

Vercel and Codespace default to fallback, lab, or degraded roles because their runtime limits are often incompatible with long-lived tunnels. They may be promoted only with explicit capability evidence and advanced config.

## Stateless or chunked traffic

Vercel-style reconnect patterns may be used only for stateless or chunked traffic where the application protocol explicitly tolerates request boundaries. They must not be used for SOCKS-style live tunnels, TCP streams, or any stateful session.

## Observability

Every hop must report:

- `chain_id`
- `trace_id`
- selected hop name
- stream lifecycle event
- bytes in/out
- duration
- error class

Only the finalizer may classify destination policy outcomes. Intermediate hops must not log destination metadata.

## Test requirements

QA must test:

- successful multi-hop full-duplex stream
- pre-stream retry to alternate national Worker
- pre-stream retry to alternate compatible edge
- no retry after finalizer accepts stream
- backpressure with slow destination
- client half-close
- destination half-close
- edge capability rejection for Vercel-like short stream limit
- mid-stream edge reset fails the stream without migration
- cleanup after cancellation at every hop

## Non-goals

- no periodic reconnect for stateful streams
- no hidden alternate path after establishment
- no edge promotion without explicit advanced capability config
- no friend or mobile access through postchiha

## Readiness reference

For v1.1.2 operator-scale hardening and QA mapping, see `docs/network/critical_30_user_readiness_contract.md`.

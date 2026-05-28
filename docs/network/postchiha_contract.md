# postchiha network contract

`postchiha` is a private, experimental multi-hop Falafel profile. It is not for friends, mobile clients, or raw V2Ray/Xray clients.

Explicit separation of TCP dial target, TLS ServerName (SNI), and HTTP `:authority` / `Host` applies on **every HTTP/TLS hop**. See `docs/network/endpoint_identity_separation_contract.md`.

## Worker runtime hardening (national and edge)

All **postchi** and **edge** Workers that terminate HTTP/TLS and perform forwarding **must** implement `docs/network/worker_runtime_hardening_contract.md` (same production bar as `national_server`: `ALLOWED_PORTS`, address-class rejection, bounded replay, session max duration, health, streaming without full-buffer, no decrypted-target logging).

This does **not** grant friends access to postchiha and does **not** relax inner-envelope privacy.

## Full chain topology

Default topology:

```text
local application
  -> Falafel local gateway
  -> Postchiha engine
  -> national postchi Worker pool
  -> global edge pool
  -> foreign VPS finalizer
  -> final destination
```

Default rule:

```text
finalizer_required: true
```

Advanced direct-edge topology:

```text
local application
  -> Falafel local gateway
  -> national postchi Worker pool
  -> global edge pool
  -> final destination
```

Direct-edge mode is disabled by default and may be enabled only in advanced mode after destination policy enforcement exists at the edge.

### Final target and resolution boundaries

- **`final_target`** (host/port inside the inner payload) remains **visible only to the finalizer** in default `finalizer_required: true` mode.
- **National postchi Workers** and **edge Workers** **must not** perform DNS resolution, connect attempts, or policy evaluation against the **final** user destination **except** in **explicitly enabled direct-edge advanced mode**, where the edge applies policy (below).
- Forwarding upstream (national → edge, edge → finalizer) uses **only** config-driven next-hop identities (`dial_addr`, `tls_server_name`, `http_authority`, …), not inner payload contents, in normal mode.

### Direct-edge advanced mode

When enabled:

- The edge must apply **the same destination policy** as the finalizer—normatively aligned with `docs/network/finalizer_destination_policy.md` (allowed ports, blocked ranges, DNS/rebind posture, SSRF intent). Document any platform limitation; **fail closed** where ambiguous.
- Inner payload must still **not** be logged or exposed in clear text at national/edge hops.

## Path selection and stream pinning

Before establishment, the Postchiha engine selects:

- one national postchi Worker
- one edge Worker
- one finalizer when finalizer mode is enabled

After establishment, the stream is pinned to that path. Health changes, lower latency elsewhere, or edge recovery must not migrate the stream.

Retry is pre-stream only and bounded by profile retry settings. No hop may reconnect periodically to fake stateful streaming.

## Two-envelope model

Postchiha uses two envelopes so early hops can validate replay metadata without seeing the destination.

Outer envelope:

- visible to local Falafel, national postchi Worker, and optionally edge Worker
- validates freshness, chain identity, trace identity, and replay metadata
- carries opaque inner payload
- must not contain final target host, final target port, finalizer-only metadata, raw secret, or authorization material

Inner encrypted payload:

- visible only to local Falafel and the finalizer
- contains target host, target port, network, stream metadata, inner timestamp, inner nonce, inner tracking ID, and optional policy hints
- uses authenticated encryption

Any parse, version, MAC, AEAD, timestamp, or replay failure must fail closed.

## Outer envelope fields

Required fields:

- `version`
- `chain_id`
- `trace_id`
- `tracking_id`
- `timestamp`
- `expiry`
- `nonce`
- `edge_hint` when the local engine selects the edge
- `inner_payload`
- outer AEAD tag or HMAC-SHA256 MAC

Associated data should bind stable fields such as `version`, `chain_id`, `trace_id`, `tracking_id`, `timestamp`, `expiry`, and selected edge identity.

## Inner payload fields

Required fields:

- `version`
- `target_host`
- `target_port`
- `network`
- `stream_id`
- `inner_tracking_id`
- `inner_timestamp`
- `inner_expiry`
- `inner_nonce`
- optional policy hints

The inner payload must be encrypted and authenticated with finalizer-only key material. National and edge Workers must treat it as opaque bytes.

## Replay model

Outer replay validation:

- checked by national postchi Worker
- based on tracking ID, nonce, timestamp, and expiry
- bounded TTL
- bounded cache size
- in-memory cache acceptable for v1
- distributed isolate limitation must be documented

Inner replay validation:

- checked by finalizer independently
- uses inner tracking ID, inner nonce, timestamp, and expiry
- bounded TTL and bounded cache size
- failure is independent from outer replay status

Replay failure cases:

- stale timestamp
- future timestamp beyond allowed clock skew
- duplicate tracking ID
- duplicate nonce
- cache full
- invalid MAC or AEAD tag
- malformed envelope
- unsupported version

## Endpoint identity (per HTTP/TLS hop)

Each leg that uses HTTP/TLS must be configured with the same explicit field model as `national_server`:

- **Laptop → national postchi Worker:** `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, `health_url` on each postchi Worker entry.
- **National postchi Worker → edge Worker:** national Worker’s upstream config must supply the same fields for the selected edge (no implicit single-domain join).
- **Edge Worker → finalizer:** when the finalizer is reached over HTTP/TLS, the edge uses the same separation for that upstream leg.

Rules inherited from the endpoint contract:

1. All of `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, and `health_url` are config-driven per hop.
2. Production must not use `InsecureSkipVerify`. If `dial_addr` is an IP, TLS still uses `tls_server_name` for SNI and verification.
3. `final_target` must never be used as dial target, SNI, or HTTP authority on any hop; it exists only inside the inner payload (and only the finalizer decrypts it in normal mode).

## Visibility and privacy boundaries

Endpoint identity fields (`dial_addr`, `tls_server_name`, `http_authority`, etc.) describe **how** each hop connects. They must **not** be confused with `final_target` or substitute for inner payload visibility.

- **Local Falafel** knows the full path and destination.
- **National postchi Worker** sees **outer envelope only** (and config for upstream dial/TLS/HTTP to the edge). It does **not** see `final_target`.
- **Edge Worker** sees **outer metadata only** unless **direct-edge** advanced mode is explicitly enabled and documented; in default **finalizer-required** mode it does not decrypt the inner payload and does **not** see `final_target`.
- **Finalizer** (normal mode) is the **only** component that decrypts the inner payload and observes `final_target`.
- **Friends** have no access to postchiha.

Separate config fields per hop do not change this: intermediate hops still do not receive `final_target` in clear text.

## Hop responsibilities

National postchi Worker:

- accepts streaming request from Falafel
- verifies outer envelope integrity
- checks outer freshness and replay cache
- forwards to selected edge
- streams response back
- never decrypts or logs inner payload

Edge Worker:

- accepts request from national postchi Worker
- optionally verifies outer envelope if configured with validation key
- enforces capability constraints
- forwards to finalizer by default
- supports direct-edge only when advanced mode and destination policy are enabled
- never reads inner target metadata in finalizer mode

Finalizer:

- verifies/decrypts inner payload
- checks inner replay cache
- enforces destination policy
- opens final outbound connection
- streams bytes both directions
- is the only component that sees the final target

## Edge capability matrix

| Platform | Default role | Long streams | WebSocket | HTTP/2 streaming | Stateful tunnel default |
| --- | --- | --- | --- | --- | --- |
| Cloudflare | primary | allowed when configured true | platform dependent | platform dependent | allowed only when `allow_stateful_tunnel` is true |
| Vercel | fallback/degraded | no by default | possible | no by default | false |
| Codespace | lab/emergency | no by default | possible | no by default | false |
| custom | explicit | configured | configured | configured | configured |

Required **national postchi Worker** metadata (each `postchi_workers` entry) matches `national_server` Worker entries: `name`, `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, `health_url`, plus optional `weight` and `enabled`. Legacy `url` must expand into explicit fields at load time.

Required edge metadata (each edge entry):

- `name`
- `platform`
- `dial_addr`
- `tls_server_name`
- `http_authority`
- `stream_path`
- `weight`
- `role`
- `supports_long_stream`
- `supports_websocket`
- `supports_http2_streaming`
- `max_stream_duration`
- `allow_stateful_tunnel`
- `health_url`
- `enabled`

A legacy `edge_url` may appear only as load-time shorthand and must expand into `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, and `health_url` (or document a deterministic mapping).

Stateful streams must not be sent to an edge with `allow_stateful_tunnel: false`.

## Finalizer policy

The finalizer must enforce `docs/network/finalizer_destination_policy.md` before dialing. Direct-edge mode must enforce an **equivalent** policy at the edge **before** any dial to the user destination; edge policy must not be a weaker subset without explicit documented exception signed off for the deployment.

## Observability

All hops must carry `chain_id` and `trace_id`. Logs must follow `docs/network/traceability_observability_contract.md`. Intermediate hops must not log target host or port because they must not have access to that data.

## Backpressure

Every hop must stream with bounded buffers. A slow final destination must slow the finalizer, edge, national Worker, and local gateway. No hop may spool an unbounded request or response body.

## Failure modes

- `endpoint_identity_config_invalid`: hop config missing explicit `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, or `health_url`, or legacy shorthand not expanded.
- `postchi_worker_unavailable`
- `edge_unavailable`
- `edge_capability_mismatch`
- `finalizer_unavailable`
- `outer_replay_rejected`
- `inner_replay_rejected`
- `outer_envelope_invalid`
- `inner_payload_invalid`
- `destination_policy_denied`
- `mid_stream_hop_reset`
- `all_paths_unavailable`

Mid-stream failures are terminal for the stream.

## Non-goals

- No friend sharing.
- No Xray/V2Ray client compatibility.
- No scanner, tester, CIDR probing, or hidden endpoint substitution.
- No periodic reconnect for stateful tunnels.
- No direct-edge default.
- No “shortcut” final-target resolution on national or edge Workers in default mode.

## Critical readiness (~30-operator scale)

See `docs/network/critical_30_user_readiness_contract.md` for Worker hardening and readiness traceability (postchiha remains private; not for friends).

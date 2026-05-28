# Worker runtime hardening contract

This contract applies to **all Worker runtimes** behind HTTP/TLS streaming profiles—primarily `national_server` Workers and `postchiha` **national** and **edge** Workers. It defines production-grade bounds for policy, replay, sessions, logging, health, and streaming behavior.

Friend access and shared configs remain **only** on `reality_server`. Worker hardening does not change that boundary.

Normative companion: `docs/network/finalizer_destination_policy.md` informs what “blocked destinations” and “allowed ports” mean at a high level; Workers must implement an equivalent **allowed-ports** contract via `ALLOWED_PORTS` and network classification as specified below.

## Environment-driven limits (production)

| Variable | Requirement |
| --- | --- |
| `ALLOWED_PORTS` | **Required in production.** Parsed set (or ordered allowlist) of destination TCP/UDP ports the Worker may relay toward **after** decrypting or consuming routing metadata. The Worker **must** read this from the environment at cold start (or first request) and **must** reject relay attempts to ports not in the set. |
| `MAX_REPLAY_ENTRIES` | **Required in production.** Upper bound on replay-cache cardinality. When full, the Worker must fail closed (reject new streams) or evict in a documented, deterministic way that cannot revive stale replays unsafely. |
| `REPLAY_WINDOW_MS` | **Required in production.** Maximum age for a replay window entry. Entries **must** expire after this duration. |
| `MAX_SESSION_DURATION_MS` | **Required in production.** Wall-clock ceiling for a single Worker-handled stream/session. When exceeded, the Worker must **force-close** the upstream and downstream sides and release resources. |

Operators document concrete numeric defaults per deployment; Falafel’s network contracts require that these knobs exist and are enforced, not that a single global number applies to every operator.

## Destination policy on the Worker

After valid auth and routing-token / outer-envelope checks **where the Worker has visibility into a destination** (e.g. `national_server` decrypts routing metadata to a host/port):

- The Worker **must** enforce `ALLOWED_PORTS` against the **relay** port.
- The Worker **must** reject, where technically possible without spurious collateral damage:
  - private ranges
  - loopback
  - link-local
  - multicast
  - unspecified / invalid addresses (e.g. `0.0.0.0`, `::`)

Classification should follow the same intent as `docs/network/finalizer_destination_policy.md` for SSRF-style abuse, scoped to what the Worker can evaluate (often IP literals after DNS on-Worker, or hostname policy if applicable). If the platform cannot safely resolve or classify, the Worker must **fail closed** for ambiguous cases.

**Logging:** The Worker **must not** log the decrypted target hostname, port pair, or raw routing payload in production. Aggregates and error classes are allowed (e.g. `policy_denied`, `port_denied`).

## Replay cache

- Bounded by `MAX_REPLAY_ENTRIES`.
- Entries expire by `REPLAY_WINDOW_MS` (and by outer-envelope TTL where applicable).
- Duplicate or stale replays must be rejected per profile replay contract.

## Session lifetime

- Every accepted stream is subject to `MAX_SESSION_DURATION_MS`.
- No Worker may extend session lifetime indefinitely beyond configured max.

## Health endpoint

- **Must** expose `GET /health` returning **HTTP 200** with an empty or minimal body when the Worker process can accept new work.
- If operator maps `health_url` in Falafel config to a different path for legacy reasons, the **template** in `worker/*/README` must still document canonical `GET /health` for operators; production Workers should implement `/health` or redirect **only** if the operator documents an exception.

## Streaming and memory

- **Backpressure:** Reads and writes must propagate backpressure; slow peers must slow readers, not grow unbounded queues.
- **No full buffering:** The Worker **must not** buffer the entire request body or entire response body in memory (or disk) for relay streaming. Chunked/streaming I/O is required.

## Observability without leakage

- Structured logs may include `trace_id`, `chain_id` (postchiha), replay/session counters, error class, and timing.
- **Forbidden:** decrypted target, raw routing token, secrets, friend UUIDs.

## Non-goals

- Defining a specific cloud vendor’s Worker CPU limits.
- Replacing operator key rotation or VPS policy—that remains out of band.
- Applying this contract to `reality_server` VPS Xray (different runtime); see `reality_server` contract and `critical_30_user_readiness_contract.md` for REALITY operator readiness.

## Acceptance criteria (documentation / deployment audit)

1. Production Worker env templates list `ALLOWED_PORTS`, `MAX_REPLAY_ENTRIES`, `REPLAY_WINDOW_MS`, and `MAX_SESSION_DURATION_MS` as **required** with no “silent unlimited” defaults.
2. Worker reference implementation documents rejection paths for disallowed ports and blocked address classes.
3. Worker documents that `GET /health` returns 200 when healthy.
4. Worker documents streaming-only relay paths with explicit no-full-buffer policy.

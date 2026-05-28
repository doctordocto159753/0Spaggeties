# national_server network contract

`national_server` is a private laptop profile that routes local application traffic through one selected Worker endpoint per stream. **Endpoint identity** (TCP dial vs TLS SNI vs HTTP `:authority`) is defined in `docs/network/endpoint_identity_separation_contract.md` and summarized below.

## Topology

```text
local application
  -> Falafel local gateway
  -> RelayDialer
  -> WorkerPool
  -> selected Worker
  -> destination or configured relay path
```

The laptop process owns Worker selection, health checks, failover, pre-stream retry, stream pinning, and logging. Workers do not select other Workers.

Endpoint identity for each hop follows `docs/network/endpoint_identity_separation_contract.md`. Falafel must not use one domain-like value for TCP dial, TLS SNI, and HTTP `:authority` without explicit, separate config fields.

## Worker endpoint requirements

Each Worker pool entry must be explicit in config. **All** of the following are required and config-driven (no hardcoded `cfDomain`-style or implicit combined URL):

| Field | Role |
| --- | --- |
| `name` | Unique within the pool. |
| `dial_addr` | TCP destination (`hostname:port` or `ip:port`) for opening the connection. |
| `tls_server_name` | TLS ServerName (SNI) and production certificate verification name. |
| `http_authority` | HTTP/1.1 `Host` and HTTP/2 `:authority` for Worker routing. |
| `stream_path` | Path for stream establishment (typically `/stream`). |
| `health_url` | Full URL for health probes (scheme, authority, path). |

Optional fields:

- `weight`: positive integer for weighted strategies.
- `enabled`: disabled Workers are not selected or probed.

**Rules:**

1. `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, and `health_url` must come from configuration, not from compiled defaults that collapse roles.
2. No production code path may rely on `InsecureSkipVerify`. If `dial_addr` is an IP address, TLS must still use `tls_server_name` for SNI and certificate validation.
3. `tls_server_name` and `http_authority` may default to the same string when the operator does not split roles, but they remain **distinct fields** in schema and in the dial/TLS/HTTP layers.
4. Setting `tls_server_name` or `http_authority` differently is allowed only when explicitly configured and documented by the operator; Falafel must not infer a split from `final_target` or from decrypted routing metadata.
5. **`final_target`** (the user-requested destination) must appear **only** inside the sealed routing token. It must never be used as `dial_addr`, `tls_server_name`, `http_authority`, or `stream_path`.

A legacy **`edge_url`** shorthand may exist only as an operator convenience at config load time: it must be **expanded** into the explicit fields above and must not be the sole runtime representation. HTTPS is required outside local test mode. Raw endpoint discovery, scanner output, CIDR probing, and hidden substitution are forbidden.

## Worker runtime hardening and destination policy

`national_server` **includes** production expectations for the upstream Worker, not only the laptop binary. Worker runtimes **must** conform to `docs/network/worker_runtime_hardening_contract.md`, including:

- `ALLOWED_PORTS` from env with enforcement on relay ports.
- Rejection of private, loopback, link-local, multicast, and unspecified destinations where possible.
- Bounded replay (`MAX_REPLAY_ENTRIES`, `REPLAY_WINDOW_MS`), max session (`MAX_SESSION_DURATION_MS`), no logging of decrypted target, streaming with backpressure, no full request/response buffering, and `GET /health` => **200** when healthy.

Destination policy on the Worker is **Normative** for this profile. It is **not** optional documentation: misconfigured or non-compliant Workers are out of spec for production `national_server`.

## HTTP transport assumptions

Falafel uses a streaming HTTP transport to the selected Worker:

- **HTTP/2 is required for production** Worker streaming. The laptop MUST negotiate HTTP/2 to the Worker (ALPN `h2` after TLS) unless the operator has a **written deployment exception** demonstrating that HTTP/1.1 is safe for that Worker (chunked streaming, limits, platform guarantees). Default configs and reference deployments assume HTTP/2.
- **TLS / ALPN behavior must be testable:** operators or automation must be able to assert that production paths negotiate `h2` (or document the approved HTTP/1.1 exception and how it is verified).
- Compression is disabled for tunnel traffic.
- TLS verification is required. `InsecureSkipVerify` is forbidden outside explicit local tests. The TLS client must use `tls_server_name` for SNI and verification even when `dial_addr` uses an IP literal.
- **Endpoint identity** remains mandatory: `dial_addr`, `tls_server_name`, and `http_authority` are separate config fields per `docs/network/endpoint_identity_separation_contract.md`.
- HTTP requests must set `:authority` / `Host` to `http_authority` and the request path to `stream_path`, independent of `dial_addr`.
- Request bodies and response bodies are streamed, not fully buffered.
- `ResponseHeaderTimeout` applies before stream establishment.
- Live stream lifetime is controlled by idle timeout and peer closure, not by a short absolute timeout, subject to Worker `MAX_SESSION_DURATION_MS` caps.

Required request metadata:

- routing token in the configured routing header
- trace ID in a safe trace header
- profile identifier
- content type or stream marker chosen by implementation

The request must not contain raw target metadata outside the sealed routing token.

## Stream establishment sequence

1. Local gateway accepts a local connection and validates local bind/auth rules.
2. Gateway parses the target without logging it at info level.
3. RelayDialer asks WorkerPool for a candidate Worker.
4. RelayDialer creates a sealed routing token using the configured secret loaded from env.
5. RelayDialer opens TCP to the Worker’s `dial_addr`, completes TLS with SNI `tls_server_name`, then opens a streaming HTTP request with `:authority` / `Host` = `http_authority` and path `stream_path`.
6. If the Worker rejects or fails before establishment, retry policy may select the next eligible Worker.
7. Once a Worker returns a successful streaming response or bytes flow in either direction, the stream is established and pinned.
8. The pump copies bytes both directions until EOF, error, idle timeout, or cancellation.
9. Cleanup releases all buffers, goroutines, counters, and contexts.

## Selection strategies

Base strategy is `failover`.

Allowed advanced strategies:

- `failover`: try Workers in configured order, skipping ineligible Workers.
- `round_robin`: rotate among eligible Workers with deterministic order.
- `weighted_round_robin`: rotate according to positive integer weights.
- `health_aware`: score eligible Workers using health state, recent latency, failure count, and weight.

For `health_aware`, the scoring function must be deterministic for a fixed pool snapshot and covered by table-driven tests.

Health priority:

1. `healthy`
2. `unknown`
3. `degraded`
4. `unhealthy` is not selected for normal traffic

Degraded Workers are used only when every healthy and unknown candidate failed pre-stream establishment or is unavailable.

## Worker health model

Worker health follows `docs/network/worker_health_contract.md`.

Profile defaults:

- health enabled in advanced defaults
- interval: 30 seconds
- timeout: 5 seconds
- failure threshold: 3
- recovery threshold: 2

Startup begins with Workers in `unknown`. The first stream may use an unknown Worker if no health result exists yet.

## Retry boundaries

| Phase | Retry allowed | Notes |
| --- | --- | --- |
| Worker selection failed before network I/O | yes | choose next eligible Worker within max attempts |
| TCP/TLS/HTTP setup failed | yes | pre-stream only |
| Worker returned non-streaming error response | yes | pre-stream only |
| response headers committed streaming success | no | stream is pinned |
| any payload byte copied in either direction | no | stream is established |
| idle timeout after establishment | no | report stream failure/close |
| Worker crash or network reset after establishment | no | no migration or replay |

`retry.max_attempts` counts total upstream attempts for the inbound stream. A value of `2` means one initial attempt plus one retry.

## Stream pinning

Each stream is pinned to exactly one Worker after establishment. Health changes, better latency, or Worker recovery must not move an established stream. The selected Worker name should be attached to the stream context for logging and metrics.

## Failure modes

- `endpoint_identity_config_invalid`: Worker entry missing or inconsistent `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, or `health_url`, or sole reliance on legacy shorthand without expansion.
- `tls_certificate_verification_failed`: TLS handshake completed but server certificate does not validate against `tls_server_name` in production (including IP `dial_addr` cases).
- `worker_unreachable`: TCP, DNS, TLS, or HTTP setup failure before establishment.
- `worker_rejected`: Worker returned an explicit non-streaming rejection.
- `worker_unhealthy`: selector skipped Worker due to health state.
- `all_workers_unavailable`: no eligible Worker could establish a stream.
- `routing_token_rejected`: Worker rejected sealed metadata.
- `mid_stream_reset`: selected Worker or network failed after establishment.
- `idle_timeout`: no traffic in either direction for configured idle interval.
- `policy_denied`: Worker denied destination by policy.
- `worker_replay_rejected`: Worker bounded replay or window rejected the request.
- `worker_session_limit`: Worker closed stream due to `MAX_SESSION_DURATION_MS` or equivalent cap.

All failure modes must be testable without real external endpoints.

## Logging fields

Per stream logs must include:

- `event`
- `profile`: `national_server`
- `trace_id`
- `stream_id`
- `worker_name`
- `worker_state_at_selection`
- `strategy`
- `attempt`
- `established`
- `duration_ms`
- `bytes_in`
- `bytes_out`
- `error_class`

Debug logs may include normalized target class or port class if explicitly approved, but info logs must not include raw target host, raw token, secret, authorization header, or decrypted metadata.

## All-workers-down behavior

When all Workers are down:

- return a deterministic local proxy failure
- do not block indefinitely waiting for a future health cycle
- do not scan, discover, or generate substitute endpoints
- log `all_workers_unavailable`
- keep health probes running for future streams

## Non-goals

- Friend sharing is not supported here.
- Scanner, tester, CIDR probing, and BestIP selection are not part of this profile.
- Mid-stream retry, replay, resume, and migration are forbidden.
- Workers do not receive raw secrets in requests.
- Collapsing `dial_addr`, SNI, and HTTP authority into a single hidden default (legacy `cfDomain` behavior) is not supported without explicit per-field configuration.
- Optional “soft” Worker policy: production Workers must enforce hardening and ports as specified; “best effort” policy is not in scope for v1.1.2 readiness.

## Operator readiness (~30-user cohort context)

For multi-user operational context and worker/reality acceptance bars, see `docs/network/critical_30_user_readiness_contract.md`.

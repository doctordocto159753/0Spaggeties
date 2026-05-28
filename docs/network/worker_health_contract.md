# Worker health and failover contract

This contract applies to Worker-style endpoint pools used by `national_server` and reused by `postchiha` where applicable.

## Worker identity

Each Worker endpoint is identified by a stable config entry. Per `docs/network/endpoint_identity_separation_contract.md`, **HTTP Worker** pools (`national_server`, HTTP/TLS postchiha hops) must expose explicit identity fields including `health_url` (full URL). Legacy `edge_url` or `url` may exist only as shorthand and must expand to explicit fields at config load.

Stable fields include:

- `name`
- `dial_addr`, `tls_server_name`, `http_authority`, `stream_path` (HTTP/TLS Worker pools; see national/postchiha contracts)
- `health_url` (full URL for probes)
- `weight`, default `100` when supported
- enabled flag, default true unless omitted by an older config

Health updates must never erase or rewrite endpoint metadata. A Worker can change state without changing its configured dial/TLS/authority/path/health URL, name, weight, or role.

## Health endpoint

Probes use the configured `health_url` exactly (scheme, host, port, path). If legacy config provides only a path relative to an authority, the loader must resolve it to a full `health_url` before probing.

Default probe:

- method: `GET`
- target: `health_url` as configured (path is whatever the URL specifies, often `/health`)
- success: HTTP 200 through 299
- timeout: profile `health_check.timeout`
- body: ignored, except optional JSON status described below
- caching: endpoint should return `Cache-Control: no-store`

Optional JSON body:

```json
{
  "status": "healthy",
  "version": "string",
  "active_streams": 0,
  "max_streams": 1000
}
```

Valid `status` values are `healthy`, `degraded`, and `unhealthy`. If the body is absent, any 2xx response means healthy.

Probe failures include timeout, network error, TLS error, HTTP 5xx, HTTP 429, invalid required response, and explicit `unhealthy`.

## States

Workers have exactly these states:

- `unknown`: startup state before enough health evidence exists.
- `healthy`: recent probes succeeded and the endpoint is eligible for normal traffic.
- `degraded`: endpoint is reachable but less preferred because of threshold failures, high latency, partial health response, or explicit degraded status.
- `unhealthy`: endpoint must not receive new streams unless the profile explicitly allows emergency behavior.

## Thresholds

Default thresholds:

- `failure_threshold`: 3 consecutive failed probes move `healthy` or `unknown` to `unhealthy`.
- `recovery_threshold`: 2 consecutive successful probes move `unhealthy` to `healthy`.
- `degraded` may be entered after one failed probe from `healthy` or from an explicit degraded response.

Threshold counters are per Worker. A successful probe resets the consecutive failure counter. A failed probe resets the consecutive recovery counter.

## Startup behavior

At startup all enabled Workers are `unknown`. Before the first health cycle finishes:

- `failover` may use configured order among unknown Workers.
- `round_robin` may rotate among unknown Workers.
- `weighted_round_robin` may use configured weights among unknown Workers.
- `health_aware` must treat unknown as eligible but lower priority than known healthy.

If `health_check.enabled` is false, Workers remain eligible according to selection strategy and their health state must be reported as `unknown` or `disabled_by_config`.

## Selection impact

Selection priority for state-aware strategies:

1. `healthy`
2. `unknown`
3. `degraded`
4. `unhealthy` only if the profile explicitly allows emergency use

For `national_server`, degraded Workers may be used only when no healthy or unknown Worker can establish a stream. For `postchiha`, a degraded edge can be used for stateful traffic only if its capability metadata still allows stateful tunnels and advanced mode allows degraded selection.

The selector must be deterministic for a fixed pool snapshot and request class. Health-aware scoring may consider state, latency, recent failures, and weight, but the scoring function must be table-tested.

## Structured logs

Worker health logs must include:

- `event`: `worker_health_probe`, `worker_state_change`, or `worker_selection`
- `profile`
- `worker_name`
- `worker_state`
- `previous_state` when changed
- `strategy`
- `probe_latency_ms`
- `failure_count`
- `recovery_count`
- `error_class`
- `trace_id` when associated with a stream

Logs must not include raw secrets, routing tokens, authorization headers, decrypted targets, friend configs, or envelope MACs.

## All-workers-down behavior

If every eligible Worker is `unhealthy` or fails pre-stream establishment:

- no stream is established
- the local gateway returns a deterministic proxy failure
- the error class is `all_workers_unavailable`
- the failure is counted once for the inbound stream
- Falafel must not invent, scan, discover, or substitute an endpoint

## Non-goals

- Health probing is not a scanner.
- Health probing must not discover new endpoints.
- Health state must not override forbidden profile rules.
- Health state must not trigger mid-stream migration.

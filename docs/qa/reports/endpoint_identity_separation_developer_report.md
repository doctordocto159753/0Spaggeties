# Endpoint identity separation — developer report (Falafel v1.1.1)

## Summary

HTTP-based profiles (`national_server`, `postchiha` postchi workers and edge config rows) now use an explicit **`worker.EndpointIdentity`** at runtime: **`dial_addr` → TCP**, **`tls_server_name` → TLS SNI/certificate verification**, **`http_authority` → `Host` / HTTP/2 `:authority`**, **`stream_path` → request path**. Legacy **`edge_url`** / **`url`** inputs are still accepted and normalized during **`AppConfig.Validate()`** into **`ResolvedEndpoint`** on each config row (`yaml:"-"`).

`reality_server` / Xray REALITY mappings were audited via tests: **`Server`/`Port` → `vnext.address`/`vnext.port`**, **`SNI` → `realitySettings.serverName`** only; shared-access client JSON keeps **`publicKey`** and forbids **`password`** / **`privateKey`**.

## Files changed

- `internal/config/config.go` — edge worker YAML fields aligned with separated endpoint model + `ResolvedEndpoint`.
- `internal/config/validation.go` — validates `edge_url` **or** `dial_addr`/`url`; runs normalization; fills `ResolvedEndpoint`; requires ≥1 enabled worker per pool.
- `internal/config/worker_endpoint.go` — (existing) normalization + typed errors.
- `internal/config/worker_endpoint_test.go` — normalization / migration / TLS policy tests.
- `internal/worker/endpoint.go` — `EndpointIdentity`, `StreamURL()`, `CacheKey()`.
- `internal/worker/http_client.go` — dial `DialAddr`; TLS `ServerName` from identity; `Proxy: nil`.
- `internal/worker/worker.go` — `Spec.Endpoint` replaces monolithic URL field.
- `internal/worker/loop.go` — health probes use **`health_url` only** (no stream-URL fallback).
- `internal/worker/spec_test.go`, `internal/worker/worker_test.go`, `internal/worker/health_test.go`, `internal/worker/health_loop_test.go` — tests updated for `Endpoint`.
- `internal/national/dialer.go` — per-endpoint cached `http.Client`; request URL from `StreamURL()`; `req.Host = http_authority`.
- `internal/national/dialer_test.go`, `internal/national/transport_internal_test.go` — transport + Host / URL assertions.
- `internal/postchiha/dialer.go` — same client pattern as national; finalizer locator is **not** sent on the wire; **`Falafel-Edge-Route`** carries an opaque **`edge_route_id`** from laptop YAML, and the outer envelope binds the same id for edge-side resolution from env/secrets only.
- `internal/postchiha/edge.go` — `EdgeCapabilities.Endpoint` from `ResolvedEndpoint`.
- `internal/postchiha/dialer_test.go` — postchi worker specs + outer HTTP metadata checks.
- `internal/xray/config_test.go` — IP dial vs distinct `serverName` regression.
- `internal/share/reality_test.go` — shared client JSON `vnext` vs `realitySettings.serverName` separation.
- `cmd/relay/main.go` — builds worker `Spec` from `ResolvedEndpoint`; skips disabled workers; postchi transport tune from advanced stream.

## Config model changes

| Area | Fields (YAML) | Runtime |
|------|-----------------|---------|
| National workers | `edge_url`, `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, `scheme`, `tls_skip_verify`, `health_url`, `weight`, `enabled` | `ResolvedEndpoint worker.EndpointIdentity` |
| Postchi workers | `url`, `dial_*` (same pattern) | `ResolvedEndpoint` |
| Edge workers | `edge_url`, `dial_*` (same pattern) | `ResolvedEndpoint` |

## Migration behaviour

If only legacy URL (`edge_url` / `url` / `edge_url` on edges) is set, it is parsed for scheme/host/port/path and merged with any explicit overrides. Explicit `dial_addr` + TLS/HTTP fields override URL-derived dial/SNI/host defaults where allowed. **`tls_skip_verify`** remains **disallowed** unless `allow_insecure_worker_urls` applies (advanced + same flag).

## Tests added / updated

- **config:** IP + `tls_server_name` + `http_authority`; split SNI vs authority; missing TLS name on IP dial; `edge_url` normalization; production `tls_skip_verify` rejection; postchi + edge normalization.
- **national:** record `ReqHost`; assert stream URL hostname is not user target; transport tests target per-endpoint `http.Client` from `worker.NewHTTPClient`; default verification / no proxy / advanced tuning.
- **postchiha:** worker specs via normalization; assert `Host` is worker authority and target hostname does not appear in URL.
- **xray:** IP `Server` vs distinct `SNI` in emitted JSON.
- **share:** generated friend client JSON separates `vnext.address` vs `realitySettings.serverName`; no `privateKey` in REALITY settings.

## Commands run

```text
go clean -testcache
go build ./...
go build -tags noxray ./...
go vet ./...
go test ./...
go test -tags noxray ./...
go test -timeout=10m -count=50 -v ./internal/config/... ./internal/national/... ./internal/postchiha/... ./internal/xray/... ./internal/share/...
```

## Pass / fail results

All of the commands above exited **0** on the integration machine after these changes.

## Remaining risks

- **Operators must set `health_url`** for workers where health probing is desired; Falafel no longer falls back to the stream URL for probes (explicit **`health_url`** contract).
- **Multi-endpoint caches:** distinct `DialAddr`/TLS/host/path combinations create distinct HTTP clients (memory proportional to distinct identities).
- **Finalizer / next-hop routing** is **never** sourced from plaintext HTTP locator headers (`Falafel-Finalizer` removed): the opaque **`edge_route_id`** is echoed as **`Falafel-Edge-Route`** and in **`OuterEnvelope`**, while Cloudflare / edge Workers map that id to the real outbound URL strictly from Worker env/secrets.

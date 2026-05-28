# Endpoint identity separation — QA validation (Falafel v1.1.1+)

**Date:** 2026-05-12  
**Normative contract:** `docs/network/endpoint_identity_separation_contract.md`  
**Developer report:** `docs/qa/reports/endpoint_identity_separation_developer_report.md`

## Scope

Independent confirmation that HTTP-based profiles use `worker.EndpointIdentity` after config validation, health probing uses only `health_url`, user `final_target` stays in encrypted routing or inner envelope only (not dial/TLS/HTTP edge identities), production TLS verification is not globally skipped, REALITY mappings and shared-access JSON match the contract, and the requested `go` commands succeed.

## Commands executed (host: Windows / PowerShell)

| Command | Result |
|--------|--------|
| `go clean -testcache` | exit **0** |
| `go build ./...` | exit **0** |
| `go build -tags noxray ./...` | exit **0** |
| `go vet ./...` | exit **0** |
| `go test ./...` | exit **0** |
| `go test -tags noxray ./...` | exit **0** |
| `go test -timeout=10m -count=50 -v ./internal/config/... ./internal/national/... ./internal/postchiha/... ./internal/xray/... ./internal/share/...` | exit **0** |

Working directory: `D:\Code projects\0x\backup\Falafel\Falafel v1`.

## Required checks

### 1. National server runtime uses `ResolvedEndpoint`, not raw `edge_url`

- `cmd/relay/main.go` builds national worker specs with `Endpoint: w.ResolvedEndpoint` (after `AppConfig.Validate()` fills `ResolvedEndpoint`; legacy `edge_url` is normalized during validation, not read at dial time).
- `internal/national/dialer.go` `openStream` uses `ep := sel.Spec.Endpoint`, then `ep.StreamURL()`, `req.Host = ep.HTTPAuthority`, and `d.httpClientFor(ep)` (per-endpoint dial/TLS from identity).

**Verdict:** **PASS** (aligned with contract §national_server and developer report).

### 2. Postchiha `postchi_workers` and `edge_workers` use `ResolvedEndpoint`

- Postchi worker pool in `cmd/relay/main.go`: `Endpoint: w.ResolvedEndpoint` for each `PostchiWorkerConfig`.
- `internal/postchiha/edge.go` `EdgesFromConfig` sets `Endpoint: c.ResolvedEndpoint` on each `EdgeCapabilities`.

**Verdict:** **PASS**.

### 3. Health loop uses only `health_url` and never falls back to stream URL

- `internal/worker/loop.go`: `target := spec.HealthURL` and `if target == "" { continue }` — workers with no health URL are skipped; no use of `StreamURL()` or stream path for probes.
- `internal/worker/health_loop_test.go` probes expected URL is the configured `HealthURL` only.

**Verdict:** **PASS** (matches contract “Health checks use `health_url` exactly”).

### 4. `final_target` does not appear in `dial_addr`, `tls_server_name`, `http_authority`, `Host`, `:authority`, or outer envelope

- **National:** `internal/national/dialer.go` — user target is only inside the encrypted `Falafel-Routing` token (`buildRoutingToken` with `target.Host` / `target.Port`); HTTP URL and `req.Host` come from `ep` (worker identity).
- **Postchiha:** `internal/postchiha/dialer.go` — target passed to `sealer.Seal` (inner payload); `OuterEnvelope` in `internal/postchiha/envelope.go` documents and implements **no** final target fields in the outer JSON; wire request URL/`req.Host` from `sel.Spec.Endpoint`.
- **Headers:** `Falafel-Edge-Route` carries opaque **`edge_route_id`** aligned with **`OuterEnvelope.edge_route_id`**; **`Falafel-Finalizer`** is forbidden on the laptop → national hop. Finalizer VPS details exist only at the edge Worker binding layer, not in laptop YAML, outer JSON, national logs/state, or national → edge plaintext.

**Verdict:** **PASS** for contract intent (user destination gated to encrypted routing token / inner AEAD).

### 5. Production TLS does not use `InsecureSkipVerify`

- `internal/worker/http_client.go` sets `InsecureSkipVerify` only when `ep.TLSSkipVerify`.
- `internal/config/worker_endpoint.go` rejects `tls_skip_verify` unless `allowTLSSkip` is true (derived from advanced `allow_insecure_worker_urls`-style path per validation).
- `internal/config/worker_endpoint_test.go` asserts production rejection of `tls_skip_verify` without the allow flag.

**Verdict:** **PASS** for default/production configuration paths.

### 6. Reality server maps `Server`/`Port` to `vnext.address`/`port` and SNI only to `realitySettings.serverName`

- Covered by `internal/xray/config_test.go` (`TestBuildRealityClient_IPDialAddressDoesNotBecomeServerName` and balancer outbound checks for `publicKey` vs `password`).
- Shared-access path: `internal/share/reality_test.go` `TestGenerate_ClientJSON_VnextAddressSeparateFromSNISeparateFields`.

**Verdict:** **PASS**.

### 7. Shared-access generated config contains `publicKey` and not `password` / `privateKey`

- `internal/share/reality_test.go` — asserts `publicKey`, forbids `realitySettings.password`, and forbids `privateKey` in friend client JSON.
- `internal/xray/config_test.go` — balancer REALITY outbounds must have `publicKey`, no `password`.

**Verdict:** **PASS**.

## Consistency with developer report

The developer report’s file list, migration behaviour (`ResolvedEndpoint` from legacy URLs at validate time), health URL-only probing, and REALITY/share test claims match the codebase and the commands above.

---

## Final verdict

**PASS**

All eight contractual checks are satisfied by code inspection and the full `go` build/vet/test matrix (including `-tags noxray` and `-count=50` on the specified packages) completed with exit code **0**.

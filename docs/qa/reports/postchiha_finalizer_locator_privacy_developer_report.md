# Postchiha finalizer locator privacy — developer report

## Goal

Prevent finalizer VPS hostname/IP/port/SNI/locator URLs from appearing on the Falafel laptop, in laptop→national plaintext, in `OuterEnvelope` JSON, or in artifacts we expect operators to persist on national postchi Workers. The outbound hop identifier is **`edge_route_id`**: opaque, non-URL-shaped, echoed as HTTP header **`Falafel-Edge-Route`** and bound into the outer AEAD AAD alongside **`edge_hint`**. Cloudflare Workers resolve that id strictly from **Worker env/secrets** (deployment-side bindings).

Legacy **`finalizer.server`/`port`** in laptop YAML stays **disallowed** unless `advanced.enabled` and `allow_legacy_client_finalizer_locator` are explicitly set during migration drills.

## Code changes

- **`internal/postchiha/envelope.go`** — **`EnvelopeVersion` 2**, `OuterEnvelope.EdgeRouteID`, signature/AAD binds `edge_route_id` after `edge_hint`.
- **`internal/postchiha/dialer.go`** — Removes **`FinalizerTarget`**, **`Falafel-Finalizer`**, **`opts.Finalizer`**; validates **`EdgeRouteID`**; **`Seal(chain, hint, routeID, target…)`**; sets **`Falafel-Edge-Route`**.
- **`internal/postchiha/envelope_test.go`**, **`internal/postchiha/dialer_test.go`** — Updated callers; marshal-level regression guarding against `"finalizer"` JSON keys leaking on the outer object.
- **`cmd/relay/main.go`** — Loads inner secret via **`EffectiveFinalizerSecretEnv()`**; passes **`EdgeRouteID`/`EdgeHint`** from **`PostchiBase`**.
- **`internal/config`** — **`PostchiBase`**: `finalizer_secret_env`, `edge_route_id`, `edge_hint`, deprecated nested `finalizer` with opt-in; validation enforces **`edge_route_id`** and rejects legacy locator by default (**`ErrPostchiClientFinalizerLocatorForbidden`**).
- **`configs/postchiha.yaml`** — Drops nested finalizer locator; declares **`finalizer_secret_env`**, **`edge_route_id`**, **`edge_hint`**.
- **`internal/logging/logging.go`** — **`sensitiveKeys`** extended with **`edge_route`** and **`edge_hint`** fragments to reduce accidental operator log leakage.

## Workers (reference modules + tests)

- **`worker/postchiha_national/`** — **`postchi_inbound.mjs`**: rejects **`falafel-finalizer`**, **`Finalizer-Host`/`Port`/IP/url/SNI-equivalents**, and smuggled `x-finalizer-*` headers; validates **`Falafel-Edge-Route`**. **`national_forward.mjs`**: allowlists headers for national→edge `fetch` so spoofed locator headers are never forwarded. **`postchi_envelope_surface.mjs`**: fast JSON surface guards for length-prefixed outer frames (prior to/full AEAD in production). **`node:test`** coverage for negative cases above.
- **`worker/postchiha_edge/`** — **`postchi_finalizer_env.mjs`**: resolves outbound hop from **`FINALIZER_ROUTES`** (preferred) or **`FINALIZER_HOST` / `FINALIZER_PORT`** / **`FINALIZER_TLS_SERVER_NAME`**; **`postchi_edge_inbound.mjs`**: rejects client-supplied finalizer-ish headers; **`postchi_edge_log.mjs`**: **SHA256** fingerprint helpers so logs omit raw **`FINALIZER_HOST`**. Thin **`postchi_route.mjs`** re-exports the resolver.

Documentation touch-ups: **`docs/qa/reports/endpoint_identity_separation_developer_report.md`**, **`docs/qa/reports/endpoint_identity_separation_validation.md`**, **`worker/*/README.md`**.

## TCP test harness (Windows / stress)

High-iteration localhost listener churn can trigger **`connectex: … address … in use`** on Windows. **`internal/transport`** and **`internal/gateway`** tests now use **`SO_REUSEADDR`** listeners on **unix/windows** builds via small `listen_helper_*_test.go` helpers backing **`internal/transport`**’s **`newLocalTCPConnPair`**.

## Grep audit (after change)

Tracked down and removed or rewired references to **`Falafel-Finalizer`** in active Go paths and QA docs cited above; remaining historical mentions live only in scripted logs/archives under **`scripts/qa/`** (left unchanged).

## Verification

Recommended:

```text
go test ./...
npm test --prefix worker/postchiha_national
npm test --prefix worker/postchiha_edge
```

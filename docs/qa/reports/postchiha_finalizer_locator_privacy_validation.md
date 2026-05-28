# Postchiha finalizer locator privacy validation

## 1. Summary

Independent QA review of whether the **finalizer VPS locator** (host, IP, port, URL, SNI) stays **off** the laptop→national and national→edge segments, and is resolved **only** at the Cloudflare edge from Worker **env/secrets**.

**Final verdict: FAIL.**

The **Go laptop path** (config, dialer, `OuterEnvelope`) is largely aligned with the threat model and is backed by solid unit tests. **Worker-side coverage and implementation depth do not meet** the stated PASS criteria: the national package is a **header guard helper only** (no envelope verify, no forward-to-edge harness, no proof that outbound edge requests carry no locator). The edge resolver uses **`EDGE_UPSTREAM_<opaque_id>`** rather than the **`FINALIZER_HOST` / `FINALIZER_PORT`** (and related) env names required in the validation checklist, and has **no tests** for rejecting request-supplied locators, logging hashes, or split host/port failure modes. Required **negative tests (Step 10)** are **incomplete**. Additionally, **`go test -tags noxray ./...`** failed reproducibly on the QA host during this run; the mandated **combined** stress command with `count=100` across `postchiha`+`gateway`+`transport` **failed** on this host (gateway tests under repetition).

No production code was modified for this report.

## 2. Environment

| Item | Value |
|------|--------|
| OS | Windows 10 (win32 10.0.26200) |
| Go | `go version go1.26.3 windows/amd64` |
| Repo root | `d:\Code projects\0x\backup\Falafel\Falafel v1` |
| Shell | PowerShell |

## 3. Threat model (restated)

**Must not appear before Cloudflare edge:** finalizer IP/hostname/port/URL/SNI in laptop config, laptop HTTP headers/body, `OuterEnvelope`, national runtime/logging, or national→edge requests.

**May appear:** edge Worker env/secrets, edge-only tests, docs explicitly marked forbidden examples, finalizer deployment.

## 4. Files inspected

| Area | Paths |
|------|--------|
| Config | `internal/config/` (`config.go`, `validation.go`, `loader.go`, `config_test.go`, …), `configs/postchiha.yaml` |
| Contract docs | `docs/network/postchiha_contract.md` |
| Laptop dialer | `internal/postchiha/dialer.go`, `internal/postchiha/dialer_test.go` |
| Envelope | `internal/postchiha/envelope.go`, `internal/postchiha/envelope_test.go` |
| Finalizer policy (library) | `internal/postchiha/finalizer.go` |
| National worker (repo) | `worker/postchiha_national/postchi_inbound.mjs`, `postchi_inbound.test.mjs`, `README.md` |
| Edge worker (repo) | `worker/postchiha_edge/postchi_route.mjs`, `postchi_route.test.mjs`, `README.md`, `env.example` |
| Finalizer deploy stub | `server/postchiha_finalizer/` (README, `env.example` only — no server implementation in tree) |
| Logging | `internal/logging/logging.go` |

## 5. Config validation result

**PASS (default path).**

- `configs/postchiha.yaml` profile uses `edge_route_id`, `edge_hint`, `finalizer_secret_env` (secret **name**), and **no** `finalizer.server` / host / port / url / sni.
- `yaml.v3` decode uses **`KnownFields(true)`** in `internal/config/loader.go`, so unknown keys (e.g. stray `url` under `finalizer:`) **fail parse** rather than silently accepting a locator.
- **Default** validation rejects legacy laptop finalizer locator: `TestParse_RejectsPostchiLegacyFinalizerLocatorByDefault` expects `ErrPostchiClientFinalizerLocatorForbidden` when `finalizer: server: 203.0.113.10` is present without opt-in.
- **Opt-in escape hatch:** `advanced.enabled` + `allow_legacy_client_finalizer_locator: true` can re-admit `finalizer.server`/`port` (`TestParse_AllowsLegacyFinalizerLocatorWhenExplicitlyOptedIn`). This violates a strict reading of “production validation accepts finalizer locator by default” (**default is reject**); operators who opt in can still place a locator on the laptop — call this **residual risk**, not a default PASS breach.

**Note:** There is **no** dedicated test named for `finalizer.url` specifically; strict YAML suggests it is rejected as an unknown nested field, but Step 10 item (2) is **not explicitly exercised** in tests.

## 6. Laptop dialer validation

**PASS.**

`internal/postchiha/dialer.go` sets `Falafel-Chain`, `Falafel-Edge-Route` (`edge_route_id`), standard envelope headers, and POSTs a length-prefixed JSON `OuterEnvelope`. **No** `Falafel-Finalizer`, **no** Finalizer-Host/IP/Port/URL headers, **no** finalizer locator in clear body beyond opaque envelope bytes.

`TestDialer_WritesEnvelopeAndEdgeRouteHeader` **fails** if `Falafel-Finalizer` is non-empty and checks the envelope carries `edge_route_id`.

## 7. OuterEnvelope validation

**PASS** for “no finalizer locator fields” on the struct: only routing metadata (`edge_hint`, `edge_route_id`, …) and inner ciphertext.

`TestEnvelope_MarshaledOuterJSONHasNoFinalizerLocatorLeak` asserts marshaled outer JSON does **not** contain `"finalizer"` / `falafel-finalizer` and does contain `edge_route_id`.

**Gap vs Step 10 (5):** there is **no** dedicated assertion that outer JSON excludes literal **`203.0.113.10`** (the IP appears in **config** negative tests, not outer marshal tests). Inner target bytes could theoretically encode an IP without JSON keys containing `"finalizer"`; the test’s substring checks are **not** equivalent to “no IP leak in outer JSON.”

## 8. National worker validation

**FAIL** relative to the stated PASS criteria.

**What exists:** `worker/postchiha_national/postchi_inbound.mjs` exports `assertPostchiInboundHeaders`, which rejects a single forbidden header name **`falafel-finalizer`** and validates **`falafel-edge-route`** shape. Tests cover acceptance, missing route, and forbidden finalizer header.

**Missing / insufficient:**

- **No** rejection of **`Finalizer-Host`**, **`Finalizer-IP`**, **`Finalizer-Port`**, or other “equivalent” locator headers required in Step 4 / negative test (7).
- **No** in-repo national Worker `fetch` handler: **no** outer envelope verification, **no** replay/timestamp validation, **no** code that **forwards** to edge — so **no** automated proof that national→edge requests **omit** finalizer locators (Step 10 item 8).
- README describes responsibilities (verify envelope, forward); **implementation** for those responsibilities is **not** in the reviewed files.

## 9. Edge worker validation

**FAIL** relative to the checklist naming and depth.

**What exists:** `worker/postchiha_edge/postchi_route.mjs` implements `resolveEdgeUpstream(id, env)` → reads **`EDGE_UPSTREAM_${id}`** from `env`, validates `id` charset, **fails closed** if missing. Tests: valid binding, missing binding, invalid id.

**Gaps:**

- Step 5 / negative tests (9–13) call for **`FINALIZER_HOST`**, **`FINALIZER_PORT`**, **`FINALIZER_TLS_SERVER_NAME`**, **`FINALIZER_ROUTES`**. The implementation uses **`EDGE_UPSTREAM_*`** (URL string) instead — **different contract** than specified for this audit.
- **No** Worker code here ignores/rejects **request-supplied** finalizer locators (no `Request` handling at all in this module).
- **No** logging layer in this module; **no** tests that edge logs only a **hash** of a locator.
- `env.example` does **not** document `EDGE_UPSTREAM_*` bindings (only generic edge tuning vars).

**Semantic note:** Resolving the next hop **only** from `env` is the right **idea**; it does **not** match the **letter** of the validation target env var names or the required negative cases.

## 10. Finalizer validation

**Partial / not executable as a server in-tree.**

- `internal/postchiha/finalizer.go` implements **destination policy** (SSRF-style blocks including TEST-NET `203.0.113.0/24`, loopback, private, link-local, multicast). **PASS** for policy library intent.
- `server/postchiha_finalizer/` contains **documentation and examples only** — **no** Go/JS server that proves “target only from decrypted inner payload” or “no target from edge headers/query” in code review here.

## 11. Logs/redaction validation

**PASS (Go logger key redaction).** `internal/logging/logging.go` includes `finalizer`, `edge_route`, `edge_hint`, `target_host`, `target_port`, `host`, `hostname`, etc., in `sensitiveKeys`.

**Gap:** National/edge Worker modules reviewed **do not implement structured logging** with hash-only finalizer locators; **cannot** verify Step 5 / Step 11 edge logging rules in code.

## 12. Static grep audit

Method: PowerShell `Select-String` over the repo for (case-insensitive):

`Falafel-Finalizer`, `Finalizer-Host`, `Finalizer-IP`, `Finalizer-Port`, `finalizer_host`, `finalizer_ip`, `finalizer_port`, `finalizer_url`, `upstream_host`, `FINALIZER_HOST`, `FINALIZER_PORT`, `203.0.113.10`, `178.162.253.217`.

**Classification of matches (representative):**

| Class | Examples |
|--------|-----------|
| **allowed_docs** / QA narrative | `docs/qa/reports/*endpoint_identity*`, `postchiha_finalizer_locator_privacy_developer_report.md` — describe removal of `Falafel-Finalizer`, edge binding model |
| **allowed_test_fixture** | `internal/config/config_test.go` — `203.0.113.10` under legacy `finalizer.server` expecting **rejection**; `internal/postchiha/dialer_test.go` / `envelope_test.go` — strings that **assert absence** or forbidden headers; `worker/postchiha_national/postchi_inbound.test.mjs` — negative case header |
| **allowed_implementation** | `worker/postchiha_national/postchi_inbound.mjs` — literal `falafel-finalizer` in forbidden set |
| **other_worker_tests (not postchiha national)** | `worker/national_server/national_fetch.test.mjs` — uses `203.0.113.10` as **`target_host`** in a **different** national_server test harness — **not** a postchiha finalizer locator leak; treat as **allowed_test_fixture** for that component |
| **blocker** | **None** of the grep hits showed a **laptop sample config** (`configs/postchiha.yaml`) or **production dialer** embedding a real finalizer IP/host |

**No match** for `FINALIZER_HOST` / `FINALIZER_PORT` in application code (only narrative docs). Binding name in edge code is **`EDGE_UPSTREAM_`**.

## 13. Commands run

Recorded exactly as executed (PowerShell, repo root).

```text
go version
go clean -testcache
go test -count=1 ./internal/config/... ./internal/postchiha/... ./internal/logging/...
go test -count=1 ./...
go test -timeout=10m -count=100 ./internal/postchiha/...
go test -timeout=10m -count=100 ./internal/postchiha/... ./internal/gateway/... ./internal/transport/...
go test -tags noxray -count=1 ./...
npm test --prefix worker/postchiha_national
npm test --prefix worker/postchiha_edge
```

**Outcomes observed:**

| Command | Result |
|---------|--------|
| `go test -count=1 ./internal/config/... ./internal/postchiha/... ./internal/logging/...` | **PASS** |
| `go test -count=1 ./...` | **PASS** (on final full run) |
| `go test -timeout=10m -count=100 ./internal/postchiha/...` | **PASS** |
| `go test -timeout=10m -count=100 ./internal/postchiha/... ./internal/gateway/... ./internal/transport/...` | **FAIL** — many `internal/gateway` tests errored with `dial tcp 127.0.0.1:<port>: connectex: Only one usage of each socket address ...` under high repetition on this host |
| `go test -tags noxray -count=1 ./...` | **FAIL** — `internal/transport` `TestPump_NoGoroutineLeak` (same Windows `connectex` pattern) on multiple attempts |
| `npm test --prefix worker/postchiha_national` | **PASS** (3 tests) |
| `npm test --prefix worker/postchiha_edge` | **PASS** (3 tests) |

**Note:** Earlier parallel/background runs showed intermittent `internal/transport` failures on default `go test ./...` as well; a later sequential `go test -count=1 ./...` **passed**. Flakiness is **environment-sensitive** but violates a strict “all tests pass every time” bar for this machine.

## 14. Negative test results (Step 10)

| # | Requirement | Result |
|---|-------------|--------|
| 1 | Laptop `finalizer.server` ⇒ validation FAIL | **PASS** — `TestParse_RejectsPostchiLegacyFinalizerLocatorByDefault` |
| 2 | Laptop `finalizer.url` ⇒ validation FAIL | **Not explicitly tested**; `KnownFields` suggests parse failure — **UNVERIFIED** in a named test |
| 3 | Laptop dialer: no `Falafel-Finalizer` | **PASS** — `TestDialer_WritesEnvelopeAndEdgeRouteHeader` |
| 4 | Outer marshal: no `finalizer.example.com` | **Not literal**; test uses different inner host string — **PARTIAL** |
| 5 | Outer marshal: no `203.0.113.10` | **MISSING** as explicit outer JSON check |
| 6 | National rejects `Falafel-Finalizer` | **PASS** — `postchi_inbound.test.mjs` |
| 7 | National rejects `Finalizer-Host` | **FAIL** — not implemented |
| 8 | National forwarded request has no locator | **FAIL** — no forward harness / test |
| 9 | Edge ignores/rejects request-supplied locator | **FAIL** — no request path; no tests |
| 10 | Edge uses `FINALIZER_HOST` / `FINALIZER_PORT` | **FAIL** — uses `EDGE_UPSTREAM_*` URL only |
| 11 | Missing `FINALIZER_HOST` fails closed | **N/A / FAIL** — variable names differ; missing **binding** for route fails closed |
| 12 | Missing `FINALIZER_PORT` fails closed | **N/A / FAIL** — same |
| 13 | Edge logs: no raw `FINALIZER_HOST` | **UNVERIFIED** — no logging code under test |
| 14 | Final target inner-only | **PASS** (Go envelope model + opener/verifier split) |

## 15. Remaining risks

1. **Legacy opt-in** can restore a finalizer locator on the laptop for migration — undermines “laptop never holds locator” for deployments that enable it.
2. **National worker** is not a complete worker in-repo; operational code could still **forward** forbidden headers unless the **full** handler uses `assertPostchiInboundHeaders` and strips/copy-only safe headers (not demonstrated by tests).
3. **Edge binding naming** (`EDGE_UPSTREAM_*`) diverges from audit expectations (`FINALIZER_*`), making misconfiguration and security reviews harder.
4. **Windows test flakiness** (`connectex: Only one usage...`) affects `go test -tags noxray` and high-`count` combined runs — not a privacy bug but blocks a clean CI-style “all green” signal on this OS.
5. **`server/postchiha_finalizer`** lacks implementation in tree — **cannot** prove server-side “target from inner only” in code review.

## 16. Final verdict

### FAIL

**Reasons (must all be resolved for PASS under the user’s criteria):**

1. **National worker** does not meet Step 4 PASS: no broad rejection of equivalent locator headers, no envelope/replay validation, no forwarding implementation/tests proving national→edge carries **no** locator.
2. **Edge worker** does not meet Step 5 PASS as written: wrong env var contract, no request-supplied locator rejection, no logging/hash tests, no split host/port / SNI handling tests.
3. **Step 10** negative matrix is **incomplete** (items 2, 4–5, 7–13).
4. **`go test -tags noxray ./...`** and **`go test -count=100`** for the **combined** package list **failed** during this validation on the QA host (documented above).

**Not BLOCKED:** Go toolchain and `npm` were available; failures are **test/environment + requirement gaps**, not missing binaries.

---

## 17. Follow-up remediation landed in-tree (post-FAIL)

Traces the deltas applied to address §16 items **1–3** and to mitigate **§15 item 4** (Windows listener churn), without relaxing the Go laptop profile:

1. **National header surface:** `worker/postchiha_national/postchi_inbound.mjs` now enumerates present headers (when `Headers#forEach` is available) and rejects `Finalizer-Host` / IP / Port / URL / SNI-style names and `x-finalizer-*` extensions, in addition to `Falafel-Finalizer`.
2. **National→edge locator-free forward path (tested):** `national_forward.mjs` builds an allowlisted outbound header map (`node:test` proves smuggled locator / forward headers are omitted).
3. **Outer JSON surface guard (pre/full AEAD compose point):** `postchi_envelope_surface.mjs` + tests for length-prefixed JSON and `finalizer*` key rejection.
4. **Edge binding contract:** `postchi_finalizer_env.mjs` implements `FINALIZER_ROUTES` JSON + `FINALIZER_HOST` / `FINALIZER_PORT` / `FINALIZER_TLS_SERVER_NAME` with fail-closed tests (split host/port + per-route SNI).
5. **Edge ingress + logging:** `postchi_edge_inbound.mjs` rejects client-supplied finalizer-ish headers; `postchi_edge_log.mjs` fingerprints bind material with SHA256 (tests assert raw host substrings do not appear in log fields).
6. **Go Step 10 backlog:** `TestParse_RejectsPostchiLegacyFinalizerURLField`; outer marshal regressions for literal `203.0.113.10` and `finalizer.example.com` substring absence in `OuterEnvelope` JSON.
7. **Windows stress:** `listen_helper_{unix,windows,other}_test.go` in `internal/transport` + `internal/gateway` set `SO_REUSEADDR` where supported to reduce `connectex … in use` during high `count`.

**Still partial by design:** full national outer AEAD verification and a deployable `server/postchiha_finalizer` implementation remain operator-owned; this repo supplies composable helpers + Go library policy tests only.

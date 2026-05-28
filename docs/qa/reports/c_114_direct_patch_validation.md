# C-114 direct patch — QA validation (Falafel v1.1.4)

**Validation date:** 2026-05-14  
**Basis:** CTO patches C-114-001 (Worker token time + replay ordering), C-114-002 (per-attempt timer race in national/postchiha dialers), C-114-003 (postchiha operational/lab labelling).

## 1. Summary

| Scope | Result |
|--------|--------|
| C-114-001 national Worker timestamp/replay | **PASS** — `npm test --prefix worker/national_server` **41/41** |
| C-114-002 dialer timer race | **PASS** — code + Go tests + 100× stress (national/postchiha/gateway/transport) |
| C-114-003 postchiha status | **PASS_MARKED_LAB_ONLY** — README + `configs/postchiha.yaml` + QA docs; no E2E production claim |
| Prior regressions (F-001, identity, C-113-*) | **PASS** — targeted `go test` packages all **ok** |
| Full `go build` / `vet` / test matrix | **PASS** — exit **0** |
| Race + FD/resource scripts | **BLOCKED_BY_ENVIRONMENT** — no `gcc` on this host; bash/FD scripts not executed |

**Final verdict:** **PASS_WITH_KNOWN_ENV_BLOCKERS** (all executable checks passed; race detector and FD census not run due to missing C toolchain / POSIX QA shell on Windows).

---

## 2. Environment

| Item | Value |
|------|--------|
| OS | Windows (amd64) |
| Go | `go1.26.3 windows/amd64` |
| Node | `v22.22.0` |
| npm | `11.6.2` |
| gcc/clang (race) | **not installed** (`gcc`: `CommandNotFoundException` / `cgo: C compiler "gcc" not found`) |

---

## 3. Files inspected

- **C-114-001:** `worker/national_server/national_handler.mjs`, `national_fetch.test.mjs`, `nat_replay.mjs`, `env.example`, `target_resolve.mjs` (DNS path)
- **C-114-002:** `internal/national/dialer.go`, `internal/national/dialer_test.go`, `internal/postchiha/dialer.go`, `internal/postchiha/dialer_test.go`, `internal/gateway/gateway_test.go`, `docs/qa/reports/c_114_002_attempt_timer_race_fix.md`
- **C-114-003:** `README.md`, `configs/postchiha.yaml`, `worker/postchiha_national/README.md`, `worker/postchiha_edge/README.md`, `server/postchiha_finalizer/README.md`, `docs/qa/reports/c_114_003_postchiha_operational_status.md`, `docs/qa/reports/c_114_direct_patch_summary.md`

---

## 4. C-114-001 — Timestamp / replay (national Worker)

### Implementation (`national_handler.mjs`)

- **Payload field:** routing metadata uses integer **`ts`** (Unix seconds). Validation: `Number.isSafeInteger(meta?.ts)` — missing or non-integer **`ts`** fails.
- **Freshness:** `validateTokenTimestamp`: rejects if `now - tokenMs > REPLAY_WINDOW_MS` (default **120000**); rejects if `tokenMs - now > ALLOWED_CLOCK_SKEW_MS` (default **10000**, clamped 0–300000).
- **Order (critical):** after decrypt + port allow-list: **`validateTokenTimestamp` → `replay.tryConsume` → `resolveHook` (DNS)** — so invalid time skips DNS; replay duplicate skips DNS; replay is consumed **before** connect/DNS resolution on the success path.
- **Responses:** invalid cases → **404** / **Not Found** body (generic).
- **Logging:** no `console.log` of decrypted **`target_host`** / **`meta`** in handler (only programmatic use for port parse and resolve).

### Config (`env.example`)

- **`ALLOWED_CLOCK_SKEW_MS=10000`** documented alongside **`REPLAY_WINDOW_MS`**, **`MAX_REPLAY_ENTRIES`**.

### Executable evidence

```bash
npm test --prefix worker/national_server
```

**Result:** **41** tests, **41** passed — including:

- missing / non-integer **`ts`** → **404**, `dnsCalls === 0`
- expired **`ts`** → **404**, no DNS
- future **`ts`** beyond skew → **404**, no DNS
- future **`ts`** within skew → **200** + connect path
- **`replay is consumed before DNS failure and cannot be reused`** (second request **404**, `dnsCalls === 1`, `connectCalls === 0`)
- **`replay duplicate is rejected before DNS resolution`** (duplicate stops before second DNS)
- existing replay-duplicate, **`ALLOWED_PORTS`**, SSRF/DNS suites

---

## 5. C-114-002 — Per-attempt timer race (national / postchiha)

### Required pattern (both dialers)

On **`openStream` success:**

1. **`if !timer.Stop()`** → **`stream.Close()`**, **`cancelAttempt()`**, pool **`ReportFailure`**, **`lastErr = context.DeadlineExceeded`**, retry or fail — **stream is not returned** to gateway.

On failure path: **`timer.Stop()`**, **`cancelAttempt()`**.

Successful return still wraps stream so **`cancelAttempt` runs on `Close`** (national **`wrapWithCancel`**, postchiha **`cancelOnClose`**).

### Executable evidence

| Command | Result |
|---------|--------|
| `go test -v ./internal/national/... ./internal/postchiha/...` | **ok** |
| `go test -timeout=10m -count=100 -v ./internal/national/... ./internal/postchiha/... ./internal/gateway/... ./internal/transport/...` | **exit 0** |
| `go test -timeout=10m -count=100 -v ./internal/gateway/... ./internal/transport/... ./internal/worker/... ./internal/national/... ./internal/postchiha/... ./internal/reality/...` | **exit 0** |

**Coverage note:** `internal/national/dialer_test.go` and `internal/postchiha/dialer_test.go` do **not** define a dedicated **`lateSuccessOpenStream`** helper mirroring **`TestGateway_LateSuccessAfterBudgetClosesStreamWith502`**. The **gateway** test exercises a **`StreamDialer`** that completes **after** the **gateway** establish budget (“late success”) with **`timer.Stop()==false`** semantics at the integration boundary. **National/postchiha** timer handling is **verified by implementation review** and by the full dialer + stress suite (**including** **`TestNational_NoRetryAfterStreamHandoff`**, pre-stream retry, pool pinning).

---

## 6. C-114-003 — Postchiha operational status

| Check | Evidence |
|-------|----------|
| Lab / not E2E production-certified | **`README.md`** — `postchiha` described as **private multi-hop/lab**; server-side artefacts **reference**, not certified chain; **“Do not present postchiha as production-ready until…”** |
| Config warning | **`configs/postchiha.yaml`** header — **lab/fake-tested**, placeholders **`.example`**, **not certified production components** |
| national / reality not downgraded | **`README.md`** — **`national_server` private**; **`reality_server` only shareable / friend-facing** |
| Friend sharing | **`README.md`** + **`cmd/share-reality`** / **`internal/share`** — only **REALITY** paths for friends |
| Sub-READMEs (`worker/postchiha_*`, `server/postchiha_finalizer`) | Behavioural docs; **no** “production-ready end-to-end” claim; root README + config carry the lab warning |

**Verdict:** **PASS_MARKED_LAB_ONLY** (per `c_114_003` intent — not **PASS_IMPLEMENTED**).

---

## 7. Regression — prior critical fixes

| Area | Evidence |
|------|----------|
| **F-001 publicKey** | `TestGenerate_ClientJSON_RealitySettingsUsesPublicKeyNotPassword`, `TestBuildRealityClient_ContainsNoForbiddenKeys`, balancer tests |
| **Endpoint identity** | `internal/config` worker normalization tests; **`TestBuildRealityClient_IPDialAddressDoesNotBecomeServerName`**; postchiha dialer **Host** / URL tests |
| **C-113-001 gateway stream ctx** | **`TestGateway_DialContextNotCanceledImmediatelyAfterSuccess`**, pump/teardown tests |
| **C-113-002 shared-access** | **`TestWriteFriendBundles_*`**, traversal / containment |
| **C-113-003 Xray stub port** | **`TestOccupied38447_*`**, **`TestTwoEmbeddedXRayStartConcurrentlyWithoutBindError`** |
| **C-113-005 DNS / SSRF Worker** | **`target_resolve.test.mjs`** included in **`npm test`** — passes as part of **41** tests |

**Command:**  
`go test -v ./internal/xray/... ./internal/share/... ./internal/config/... ./internal/gateway/... ./internal/worker/... ./internal/reality/...` → **ok**  
`go test -tags noxray ./...` → **ok**  
`npm test --prefix worker/national_server` → **41/41**

---

## 8. Full build / test regression

```text
go build ./...           → exit 0
go build -tags noxray ./... → exit 0
go vet ./...              → exit 0 (via combined run with tests)
go test ./...             → exit 0
go test -tags noxray ./... → exit 0
```

---

## 9. Race detector

**Required:** `CGO_ENABLED=1 go test -race -timeout=20m ./...`

**Executed on this host:** **yes** — **failed to build**

**Error (verbatim):**  
`cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in %PATH%`

**Classification:** **BLOCKED_BY_ENVIRONMENT** — **not** scored as PASS.

---

## 10. FD / resource scripts

**Required:** `bash scripts/qa/fd_leak.sh`, `bash scripts/qa/resource_baseline.sh`

**Executed:** **no** (Windows session; WSL/bash not validated for this run).

**Classification:** **BLOCKED_BY_ENVIRONMENT** — **not** scored as PASS.

---

## 11. Static safety scan (sample / classification)

**Method:** repository search for high-risk tokens (`InsecureSkipVerify`, `password`/`privateKey` in REALITY output paths, `scanner`/`tester`/`BestIP` in **reality** config, `cfDomain`, broad `0.0.0.0`, `tls_skip_verify`, `final_target` in wire paths, etc.).

**Findings:**

| Class | Examples |
|-------|-----------|
| **Expected** | `InsecureSkipVerify` only when **`ep.TLSSkipVerify`** in `internal/worker/http_client.go`; tests for **`InsecureSkipVerify` false**; **`password`/`scanner`/`tester`** in **rejection** tests / forbidden-key lists in `internal/config`; comments in `internal/xray`, `internal/reality` stating **no** scanner/tester/BestIP |
| **Suspicious** | None triaged as product **blockers** in this pass |
| **Blocker** | **None** observed: no **reality_server** scanner/tester path enabled; **`TestParse_RealityForbiddenFieldsAreAllRejected`** covers **`tester`/`scanner`/`best_ip`/`endpoints_discovery`**; friend JSON tests enforce **`publicKey`**, not **`password`** for REALITY |

---

## 12. Remaining risks

1. **Race / FD:** Run **`go test -race`** and **`fd_leak.sh`** on **Linux/macOS/WSL + gcc** before treating concurrency/resource gates as closed.
2. **C-114-002:** Add **explicit** national/postchiha unit tests for **`!timer.Stop()` after synthetic late **`openStream`** if further regression-proofing is desired beyond gateway + stress.
3. **Worker runtime:** Production behaviour still depends on **Cloudflare** DOH and **`fetch`** availability (already documented in C-113-005 reports).

---

## 13. Final verdict

**PASS_WITH_KNOWN_ENV_BLOCKERS**

**Rationale:** C-114-001–003 requirements met with **executable** Node + Go evidence on this host; full build/test matrix **green**; **postchiha** correctly **lab-only** from a release-claim perspective; **race** and **FD** gates **not executed** (documented **gcc** / shell gap) and therefore **not** marked passed per CTO rules.

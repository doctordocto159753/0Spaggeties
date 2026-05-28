# Critical 30-user readiness — C-113-002 / C-113-003 / C-113-005 validation (Falafel v1.1.3)

**Validation date:** 2026-05-14  
**Basis:** Developer QA reports  
`docs/qa/reports/c_113_002_shared_access_reference_script_fix.md`,  
`docs/qa/reports/c_113_003_xray_stub_port_fix.md`,  
`docs/qa/reports/c_113_005_worker_dns_rebinding_fix.md`

## 1. Summary

| Ticket | Topic | Result |
|--------|--------|--------|
| **C-113-002** | Shared-access reference generator (`WriteFriendBundles`, `share-reality`, `generate-client`) | **PASS** — Go tests + reference `generate-client` smoke |
| **C-113-003** | Embedded Xray stub inbound port (no fixed `38447` collision / concurrent start) | **PASS** — `internal/xray` + `internal/reality` (`!noxray`) tests |
| **C-113-005** | National Worker DNS rebinding / SSRF + optional domain allowlist | **PASS** — **`npm test --prefix worker/national_server`** (34 tests) |
| **Linux/WSL** | Race + FD/resource scripts | **BLOCKED_BY_ENVIRONMENT** on this host (WSL/bash broken) |

**Final verdict:** **PASS** (executable checks all green; Linux-only items documented, not scored as passing those steps).

## 2. Commands run

| Command | Exit |
|---------|------|
| `npm test --prefix worker/national_server` | **0** (34 tests) |
| `go test ./...` | **0** |
| `go test -tags noxray ./...` | **0** |
| `go test -v ./internal/share/... ./cmd/share-reality/...` | **0** |
| `go test -v ./internal/xray/... ./internal/reality/...` (embedded) | **0** |
| `go run ./server/reality_server/shared_access/generate-client.go -profile … -friends … -out …` | **0** (ephemeral YAML; hash-only stdout) |
| `CGO_ENABLED=1 go test -race -timeout=20m ./...` (Linux/WSL) | **not run** — WSL unavailable |
| `bash scripts/qa/fd_leak.sh` | **not run** — same |
| `bash scripts/qa/resource_baseline.sh` | **not run** — same |

**WSL error (verbatim):** `execvpe(bash) failed: No such file or directory`

## 3. C-113-002 — Shared-access safety + generate-client smoke

**Developer report claims:** containment (`filepath.Clean` / `Rel`), safe dirs, permissions, `WriteFriendBundles`, `share-reality` / `generate-client` alignment.

**Re-validated:**

- **`go test -v ./internal/share/... ./cmd/share-reality/...`** — includes `write_bundles_test.go` cases (traversal, collision, overwrite, `client.json` / manifest expectations) and CLI tests.
- **Reference smoke:** `go run ./server/reality_server/shared_access/generate-client.go` with minimal `-profile` / `-friends` YAML; emitted `client.json`, `manifest.json`, etc., under `SafeDirectory`; stdout lines list **label**, **directory**, **uuid_hash**, **config_hash** only.

**Verdict:** **PASS**

## 4. C-113-003 — Embedded Xray stub port + concurrent start

**Developer report claims:** `StubInboundPort` / ephemeral loopback; `stub_integration_test.go` occupies `38447`, concurrent `StartEngine`.

**Re-validated (`go test -v ./internal/xray/... ./internal/reality/...`, default tags / embedded):**

- `TestBuildRealityClient_StubInboundOnLoopbackMatchesOptions`, `TestBuildRealityClient_RejectsInvalidStubInboundPort`
- `TestEmbeddedXraySmoke_*`, `TestStartEngine_*` (freedom + REALITY JSON paths)
- `TestOccupied38447_DialerUsesDifferentStubPort`, `TestOccupied38447_RealXrayStarts`, **`TestTwoEmbeddedXRayStartConcurrentlyWithoutBindError`**, `TestRealityEngine_EmbeddedXraySmoke`

**`go test -tags noxray ./...`** — still **0** (stub tests excluded by build tag; expected).

**Verdict:** **PASS**

## 5. C-113-005 — Worker DNS rebinding tests (`npm test`)

Mapped to **`worker/national_server/target_resolve.test.mjs`** and **`national_fetch.test.mjs`** (blocked port uses **`ALLOWED_PORTS`**).

| Required scenario | Test name(s) / notes |
|-------------------|----------------------|
| Hostname → **private IP only** | `hostname only private IPs rejected` |
| Hostname → **mixed public / private** RRs | `hostname with private RR rejected mixed public private` |
| **DNS failure** | `DNS failure rejected` (mock ` Status: 2` path) |
| **No-answer** DNS | `DNS no answer rejected` |
| **Public-only** DNS | `hostname resolving only to public IPv4 picks sorted first` |
| **Blocked port** | `env ALLOWED_PORTS honored; blocked port returns 404` (`national_fetch.test.mjs`) |
| **`ALLOWED_TARGET_DOMAINS` negative** | `allowed domain required when ALLOWED_TARGET_DOMAINS set` — `other.com` blocked |
| **`ALLOWED_TARGET_DOMAINS` positive** | same test — `x.ok.example` allowed with `*.ok.example` |
| Extra | `DNS nxdomain rejected`, localhost-like without DNS, literal public IPv4 no DNS, allowlist parse/wildcard helpers |

**Full suite:** **`34`** Node tests under **`npm test --prefix worker/national_server`** — **PASS**.

## 6. Full Go regression (default + noxray)

**`go test ./...`** and **`go test -tags noxray ./...`:** both **exit 0** (all packages **ok**).

## 7. Linux/WSL — race + FD census

**Required on Linux/WSL:** `CGO_ENABLED=1 go test -race -timeout=20m ./...`, `bash scripts/qa/fd_leak.sh`, `bash scripts/qa/resource_baseline.sh`.

**This run:** WSL integration on the validation host does not provide a working `bash`; steps were **not executed**. Do **not** treat as PASS of race/FD gates—record **BLOCKED_BY_ENVIRONMENT**.

## 8. Remaining risks (from developer reports)

- **C-113-002:** Operator misuse of `-out` paths outside intended roots (mitigated by tests + `Rel` checks in code).
- **C-113-003:** Narrow TOCTOU between ephemeral bind probe and Xray bind (accepted vs previous fixed-port collision).
- **C-113-005:** Hostname resolution depends on mock **`fetchDns` in tests**; production path uses Cloudflare DOH—blocked network would fail closed. IPv6 edge cases per report.

## 9. Final verdict

**PASS**

C-113-002, C-113-003, and C-113-005 are consistent with their developer reports and pass the re-run commands above. Linux/WSL race and shell QA scripts remain **BLOCKED_BY_ENVIRONMENT** here, explicitly documented and not conflated with a passing grade for those steps.

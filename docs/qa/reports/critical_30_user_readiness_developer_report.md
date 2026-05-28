# Critical 30-user readiness — developer report

**Product:** Falafel v1.1.2  
**Date:** 2026-05-12 (authoritative user session date)  
**Scope:** CTO items C-001 through C-005. No new profiles, no reality_server scanner/tester, friend sharing remains `reality_server`-only.

---

## Files changed (summary)

| Area | Files |
|------|------|
| Worker HTTP/2 (C-001) | `internal/worker/http_client.go`, `internal/worker/http_client_test.go`, `internal/worker/endpoint.go` (as required for httptest TLS) |
| National Worker template (C-002) | `worker/national_server/national_handler.mjs`, `worker/national_server/worker.example.js`, `worker/national_server/nat_policy.mjs`, `worker/national_server/nat_replay.mjs`, `worker/national_server/README.md`, `worker/national_server/package.json`, `worker/national_server/nat_policy.test.mjs`, `worker/national_server/nat_replay.test.mjs`, `worker/national_server/national_fetch.test.mjs` |
| Share-reality generator (C-003) | `cmd/share-reality/main.go`, `cmd/share-reality/main_test.go`, `internal/share/reality.go`, `internal/share/reality_test.go` |
| Embedded Xray (C-004) | `internal/xray/engine_xray.go`, `internal/xray/config.go`, `internal/xray/engine_smoke_test.go` (+ `TestStartEngine_*` aliases), `internal/xray/config_test.go`, `internal/reality/engine_smoke_test.go`, `go.mod`, `go.sum` |
| Dependencies | `go.mod` / `go.sum` (`go mod tidy`; `github.com/google/uuid` resolved to v1.6.0 as required by tidy) |

---

## Root cause and fix by item

### C-001 — Worker HTTP client and HTTP/2

- **Root cause:** Manual `DialTLSContext` with `tls.Client` bypassed normal `net/http` TLS+ALPN negotiation, so `ForceAttemptHTTP2` could not reliably establish HTTP/2.
- **Fix:** `DialContext` always dials `ep.DialAddr`; TLS is handled via `Transport.TLSClientConfig` with `MinVersion`, `ServerName`, and optional `InsecureSkipVerify` gated by `EndpointIdentity`.  
- **Tests:** `internal/worker/http_client_test.go` (`httptest` TLS + HTTP/2 assertions).

### C-002 — `national_server` Worker template

- **Root cause:** Ports/replay/session policy did not match README or env; replay could grow unbounded; weak host policy; session timeout did not bind to socket/pipe; **POST with no request body cleared the session watchdog immediately** (bug), so `MAX_SESSION_DURATION_MS` never fired.
- **Fix:** Logic lives in `national_handler.mjs` (injectable `connect`) and is wrapped by `worker.example.js`. Env-driven `ALLOWED_PORTS`, `REPLAY_WINDOW_MS`, `MAX_REPLAY_ENTRIES`, `MAX_SESSION_DURATION_MS`; legacy `globalThis.ALLOWED_PORTS_RAW` fallback; cached AES key per secret; replay TTL + **fail-closed cap** (no eviction of in-window IDs); SSRF-oriented host policy; `pipeTo(..., { signal })` + timer-driven `socket.close` + `AbortController`; **removed the no-body branch that cleared `setTimeout` prematurely**. No decrypted target logging.
- **Tests:** `nat_policy.test.mjs`, `nat_replay.test.mjs`, and `national_fetch.test.mjs` (health, blocked port, forged token path, replay duplicate, private IP, session cap, malformed token) via `node --test` in `worker/national_server/`. Live Cloudflare `cloudflare:sockets` still deserves a Wrangler smoke check in staging.

### C-003 — Share-reality collisions and UUID validation

- **Root cause:** Directory names from `sanitize(label)` alone could collide; duplicate labels and invalid UUIDs were weakly handled; dry-run could dump secrets.
- **Fix:** `uuid.Parse` for manual UUIDs; duplicate labels rejected; `SafeDirectory` = sanitized label + `-` + short UUID-derived suffix; duplicate slug detection; CLI refuses existing per-friend dirs unless `-force-overwrite`; default `-dry-run` is summary-only; `-dry-run-full-output` with stderr warning for full artefacts.
- **Tests:** `internal/share/reality_test.go` (collision-aware labels, duplicates, invalid UUID, 100 auto UUIDs); `cmd/share-reality/main_test.go` (overwrite, dry-run summary hygiene).

### C-004 — Embedded Xray runtime smoke

- **Root cause:** JSON loader alone did not register inbound/outbound stacks; REALITY `publicKey` emitted as standard base64 was rejected by xray-core’s client parser (`base64.RawURLEncoding`).
- **Fix:** Blank-import `github.com/xtls/xray-core/main/distro/all` in `engine_xray.go`. Canonicalize decodable 32-byte REALITY public keys to RawURL unpadded form in `internal/xray/config.go` while preserving non-decodable placeholders for builder-only tests. Smoke tests use valid `shortId` length for current core. `TestEmbeddedXraySmoke_*` keep historical names; **`TestStartEngine_FreedomMinimalJSON` and `TestStartEngine_RealityBuildSmoke`** satisfy the CTO `-run 'TestStartEngine|TestRealityEngine'` gate alongside `TestRealityEngine_EmbeddedXraySmoke`. All call `StartEngine` / `Close` without dialing a remote target.
- **Tests:** `internal/xray/engine_smoke_test.go`, `internal/reality/engine_smoke_test.go`, plus `TestBuildRealityClient_Canonicalizes32BytePublicKeysForXray` in `internal/xray/config_test.go`.

### C-005 — Race detector and FD census

- **Environment:** Development verification ran on **Windows** (PowerShell).
- **Required Linux/WSL commands** (not executed here; **no fake results**):

```bash
sudo apt update
sudo apt install -y build-essential lsof procps
go clean -testcache
CGO_ENABLED=1 go test -race -timeout=20m ./...
bash scripts/qa/fd_leak.sh
bash scripts/qa/resource_baseline.sh
```

- **Status:** **Not run** on this host. Release gate should treat C-005 as **open** until a Linux/WSL transcript or CI job proves clean `-race` and FD scripts.

---

## Commands run (Windows)

- `gofmt` on touched Go files  
- `go mod tidy` (as needed)  
- `node --test nat_policy.test.mjs nat_replay.test.mjs national_fetch.test.mjs` (under `worker/national_server/`) — **pass**  
- `go test -count=1 -timeout 20m ./...` — **pass** (re-run after final merges)  
- `go test -count=1 -tags noxray -timeout 20m ./...` — **pass**  
- `go test -count=1 -run 'TestStartEngine|TestRealityEngine' -v -timeout 15m ./internal/xray/... ./internal/reality/...` — **pass** (exact CTO gate pattern)  
- `go vet ./...` — **pass**  

---

## Dependencies checked

- Go **1.26** (per `go.mod`).
- **Node ≥ 20** declared for Worker tests (`worker/national_server/package.json`).
- **xray-core** v1.260327.0 continues to drive embedded REALITY; distro import widens registration surface (expected larger link set).

---

## Pass / fail

| Item | Result |
|------|--------|
| C-001 | **Pass** (implementation + tests present) |
| C-002 | **Pass** — policy/replay modules + `national_fetch.test.mjs` (mock `connect`); live `cloudflare:sockets` still staging-smoke recommended |
| C-003 | **Pass** |
| C-004 | **Pass** |
| C-005 | **Not executed on Linux/WSL** — **tracked / open** |

---

## Remaining risks

- **C-005 gap:** Without `go test -race` and FD scripts on Linux/WSL, residual data races or slow FD growth are not disproven at release time.
- **Worker production edge:** Node tests mock TCP sockets; validate one real deployment path with Wrangler against a permissive egress target before high fan-out.
- **Binary size / init:** Importing `main/distro/all` registers the full default Xray distro; acceptable for production REALITY binary but worth watching for cold start.

---

## QA release gate

**Re-run the full release gate** after:

1. Linux/WSL (or CI) evidence for C-005 passes, or an explicit waiver with signed risk acceptance.  
2. Optional: operator sign-off on national Worker deployment against a non-production Worker.

**Do not mark “ready for ~30 production users” until C-005 is green on a gcc/clang environment** (or equivalently proven in trusted CI on Linux with the same commands), in addition to C-001–C-004 being merged as above.

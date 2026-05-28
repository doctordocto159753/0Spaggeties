# F-001 — REALITY client `publicKey` fix validation (Falafel v1.1.1)

- **Role:** QA Tester  
- **CTO audit topic:** Client-side Xray REALITY JSON must use `realitySettings.publicKey`, not legacy `password`, for the server public key.  
- **Date:** 2026-05-12  

## 1. Summary

| Check | Outcome |
|--------|---------|
| `internal/xray/config.go` emits `publicKey` | **Verified** |
| `password` absent from client `realitySettings` in builder | **Verified** |
| Server private key not in friend client JSON | **Verified** (tests + dry-run) |
| Unit / regression tests | **All pass** |
| Structured JSON tests (unmarshal, not string-only) | **Added / pass** |
| share-reality CLI sample (dummy values) | **PASS** — JSON contains `publicKey`, no `password` in REALITY block |

**Final verdict:** **PASS** — fix verified; CTO blocker cleared for client config generation under release rule below.

## 2. Files inspected

- `internal/xray/config.go` — `buildOutbound` → `realitySettings`: `serverName`, `fingerprint`, `publicKey`, `shortId` (no `password` key).
- `internal/xray/config_test.go` — assertions + `TestBuildRealityClient_RealitySettingsJSONShape` + balancer outbound scan.
- `internal/share/reality.go` — `buildClientJSON` → `xray.BuildRealityClientConfig`.
- `internal/share/reality_test.go` — friend JSON shape + fingerprint default.
- `cmd/share-reality/main.go` — reads `public_key` from input YAML only (no private key).
- `server/reality_server/xray-server.example.json` — **server** inbound template: `privateKey` placeholder (expected on server only).

## 3. Commands run

```powershell
gofmt -w internal/xray/config_test.go internal/share/reality_test.go
go clean -testcache
go test -v ./internal/xray/...
go test -v ./internal/share/...
go test -v ./cmd/...
go build -o $env:TEMP\share-reality-test.exe ./cmd/share-reality
```

```powershell
go build ./...
go build -tags noxray ./...
go vet ./...
go test ./...
go test -tags noxray ./...
```

**Regression log:** terminal exit `0` for full chain (`676793.txt` capture, ~27s).

**share-reality dry-run:**

```powershell
$env:TEMP\share-reality-test.exe -input scripts\qa\f001_share_reality_sample.yaml -dry-run
```

**Log:** `scripts/qa/f001_share_reality_dryrun.log` (stdout tee).

## 4. Static grep results (equivalent to `grep -RniE ...`)

Searches for `password`, `publicKey`, `privateKey`, `realitySettings` in `internal/`, `cmd/`, `server/`, `configs/`:

- **`internal/xray/config.go`:** `publicKey` in emitted client `realitySettings`; comments reference non-emission of legacy `password`.
- **`internal/xray/config_test.go` / `internal/share/reality_test.go`:** test assertions and `password` absence checks.
- **`internal/reality/dialer.go`:** parameter names `publicKey` (Go), not JSON.
- **`internal/logging/logging.go`:** string `"password"` in redaction keyword list (unrelated to Xray JSON field names).
- **`cmd/`:** no matches for these JSON keys in CLI sources.
- **`configs/`:** no matches.
- **`server/reality_server/xray-server.example.json`:** `realitySettings.privateKey` — **server-side example only** (not client output).

**Conclusion:** Client generation path uses **`publicKey`**. **`password` does not appear as a REALITY public-key field in generated client JSON.**

## 5. Unit test results

All **PASS**:

- `falafel/internal/xray` — 6 tests (including `TestBuildRealityClient_RealitySettingsJSONShape`, balancer `publicKey` / no `password` per outbound).
- `falafel/internal/share` — 11 tests (including `TestGenerate_ClientJSON_RealitySettingsUsesPublicKeyNotPassword`, `TestGenerate_ClientJSON_FingerprintDefaultsToChromeWhenEmpty`).
- `falafel/cmd/...` — no test files (`?`); **share-reality built successfully**.

## 6. JSON shape validation results

**Mechanism:** `json.Unmarshal` into `map[string]any` and field-by-field checks (no reliance on substring matching for the REALITY key).

**`TestBuildRealityClient_RealitySettingsJSONShape` asserts:**

- `outbounds[0].protocol` == `vless`
- `streamSettings.network` == `tcp`
- `streamSettings.security` == `reality`
- `realitySettings.serverName` == SNI
- `realitySettings.publicKey` == configured public key
- `realitySettings.shortId` == configured short ID
- `realitySettings.fingerprint` == configured fingerprint
- `realitySettings.password` **absent** (map key check)

**`TestGenerate_ClientJSON_RealitySettingsUsesPublicKeyNotPassword`** asserts the same class of properties on **friend** `ClientJSON` plus VLESS user `id`.

## 7. Shared-access generator validation

**Input:** `scripts/qa/f001_share_reality_sample.yaml` (dummy values per spec).

**Dry-run `client.json` excerpt (compact, from stdout):**

`"realitySettings":{"fingerprint":"chrome","publicKey":"TEST_PUBLIC_KEY_DO_NOT_USE","serverName":"example.com","shortId":"abcd1234"}`

**Checks:**

- Contains **`publicKey":"TEST_PUBLIC_KEY_DO_NOT_USE"`** — yes  
- No **`privateKey`** in client blob — yes  
- No **`password`** key inside `realitySettings` — yes  
- **`security":"reality"`** on `streamSettings` — yes  
- VLESS user id present — `id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee`  
- Valid JSON — parsed in output  

**VLESS URI:** contains `pbk=TEST_PUBLIC_KEY_DO_NOT_USE`, `security=reality`, friend UUID in authority.

## 8. Full regression results

- `go build ./...` — **ok** (exit 0)  
- `go build -tags noxray ./...` — **ok**  
- `go vet ./...` — **ok**  
- `go test ./...` — **all packages ok**  
- `go test -tags noxray ./...` — **all packages ok**  

No regression signal for `national_server`, `postchiha`, or shared-access beyond REALITY client JSON (unchanged product scope).

## 9. Runtime smoke (Xray-compatible client)

**Skipped.** No controlled local/staging Xray REALITY endpoint was available in this QA environment. Schema verification is covered by unmarshalled JSON tests and CLI dry-run.

**Expected when smoke is run later:** client accepts `publicKey` in `realitySettings`; no schema error for missing `publicKey` or unknown misuse of `password` for the REALITY public key.

## 10. Final verdict

**PASS**

**Release rule applied:**

- `realitySettings.publicKey` **present** in client config generation.  
- `realitySettings.password` **absent** from client config generation.  
- Regression tests **pass**.  

→ **CTO blocker on client REALITY field naming is cleared** for v1.1.1 verification scope.

## Artefacts

- Sample input: `scripts/qa/f001_share_reality_sample.yaml`  
- CLI output: `scripts/qa/f001_share_reality_dryrun.log`  

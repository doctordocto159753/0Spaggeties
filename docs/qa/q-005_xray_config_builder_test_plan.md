# Q-005 - Xray config builder test plan

Owner: QA Engineer

Goal: verify the embedded Xray config builder emits valid, standard-compatible, redacted REALITY configs.

## Q-005-TC-001 - Minimal outbound JSON validity

- Test case ID: `Q-005-TC-001`
- Setup: call Xray config builder with fixture secrets.
- Input config: base `reality_server` config with UUID, public key, short ID, SNI, flow, and port.
- Expected result: builder emits valid Xray JSON with VLESS REALITY outbound.
- Pass/fail criteria: pass if JSON parses and required Xray fields exist; fail if JSON is malformed or missing REALITY settings.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake secret loader.

## Q-005-TC-002 - Defaults applied

- Test case ID: `Q-005-TC-002`
- Setup: build config with optional advanced fields omitted.
- Input config: base REALITY config only.
- Expected result: defaults include `flow: xtls-rprx-vision`, `fingerprint: chrome`, `network: tcp`, `security: reality`, `encryption: none` where applicable.
- Pass/fail criteria: pass if defaults match centralized defaults; fail if defaults differ or are absent.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: fake secret loader.

## Q-005-TC-003 - Secret redaction on build error

- Test case ID: `Q-005-TC-003`
- Setup: force builder validation error after loading fixture secrets.
- Input config: invalid port plus fixture UUID/public key/short ID.
- Expected result: returned error contains no raw secret values.
- Pass/fail criteria: pass if UUID, short ID, and key fixtures are absent from error text; fail if any appears.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake secret loader, log sink.

## Q-005-TC-004 - noxray diagnostic guard

- Test case ID: `Q-005-TC-004`
- Setup: build/test diagnostic mode with `noxray` where supported.
- Input config: production-like `reality_server` config.
- Expected result: diagnostic mode is clearly marked non-production and cannot silently satisfy production acceptance.
- Pass/fail criteria: pass if production tests require embedded Xray path; fail if `noxray` path is treated as production.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: build-tag test fixture.

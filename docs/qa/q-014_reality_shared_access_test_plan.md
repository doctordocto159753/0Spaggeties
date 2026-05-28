# Q-014 - Reality shared-access test plan

Owner: QA Engineer

Goal: verify the shared-access generator creates standard Xray/V2Ray-compatible per-friend configs without leaking server secrets and supports per-user revoke.

## Q-014-TC-001 - Generate N unique friends

- Test case ID: `Q-014-TC-001`
- Setup: run shared-access generator in a temp directory.
- Input config: server metadata plus friends `alice`, `bob`, and `carol` without explicit UUIDs.
- Expected result: three friend directories are created with unique UUIDs.
- Pass/fail criteria: pass if each friend has client output and UUID hashes differ; fail if any UUID is reused or output is missing.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: deterministic UUID generator, temp filesystem.

## Q-014-TC-002 - Client JSON importability

- Test case ID: `Q-014-TC-002`
- Setup: generate one friend config and validate JSON schema/required Xray fields.
- Input config: server, port, SNI, public key, short ID, flow, fingerprint, and friend label.
- Expected result: `client.json` is valid Xray-compatible REALITY/VLESS client config.
- Pass/fail criteria: pass if JSON parses and required outbound fields exist; fail if malformed or missing required fields.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: temp filesystem, optional Xray config validator fake.

## Q-014-TC-003 - VLESS URI and QR-ready text

- Test case ID: `Q-014-TC-003`
- Setup: generate one friend bundle.
- Input config: server metadata with optional `spiderX`.
- Expected result: `vless.uri` and QR-ready text include public import fields and the friend UUID, but not private key.
- Pass/fail criteria: pass if URI parses and excludes private server secret; fail if unsupported fields are malformed or private key appears.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: temp filesystem, URI parser.

## Q-014-TC-004 - Server patch adds only intended user

- Test case ID: `Q-014-TC-004`
- Setup: existing server client list with two users.
- Input config: add friend `dave`.
- Expected result: `server-patch.json` adds only Dave's client entry.
- Pass/fail criteria: pass if existing users remain unchanged and one new UUID is added; fail if patch rewrites unrelated users.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fixture server config, deterministic UUID generator.

## Q-014-TC-005 - Per-user revoke

- Test case ID: `Q-014-TC-005`
- Setup: manifest and server client list with Alice and Bob.
- Input config: revoke Alice.
- Expected result: revoke patch removes or disables only Alice; Bob remains active.
- Pass/fail criteria: pass if Alice has `RevokedAt` and Bob is unchanged; fail if revoke affects other users.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fixture manifest, fixture server config, fake clock.

## Q-014-TC-006 - Private key never output

- Test case ID: `Q-014-TC-006`
- Setup: run generator with a fixture private key present in the test environment.
- Input config: normal friend generation.
- Expected result: private key is never read for client generation and never appears in output files, logs, stdout, or stderr.
- Pass/fail criteria: pass if full output scan finds no private key fixture; fail on any occurrence.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: temp filesystem, memory stdout/stderr/log sinks.

## Q-014-TC-007 - Duplicate UUID prevention

- Test case ID: `Q-014-TC-007`
- Setup: generator with two friends configured with same explicit UUID.
- Input config: friends `alice` and `bob` share UUID.
- Expected result: generator rejects input before writing partial outputs.
- Pass/fail criteria: pass if duplicate UUID error is returned and no bundle is written; fail if duplicate credentials are generated.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: temp filesystem.

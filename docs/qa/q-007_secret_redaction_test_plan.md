# Q-007 - Secret redaction test plan

Owner: QA Engineer

Goal: prove secrets are never exposed in logs, errors, panics, CLI output, generated manifests, or test output.

## Q-007-TC-001 - Runtime error redaction

- Test case ID: `Q-007-TC-001`
- Setup: inject fixture secrets and force startup errors.
- Input config: all profiles with known fixture UUIDs, keys, short IDs, routing tokens, and env var names.
- Expected result: errors contain env var names or redacted placeholders, not raw values.
- Pass/fail criteria: pass if raw fixtures are absent from returned errors and logs; fail if any fixture appears.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake secret loader, memory log sink.

## Q-007-TC-002 - Stream failure redaction

- Test case ID: `Q-007-TC-002`
- Setup: force Worker, Xray, and postchiha stream failures after secrets are loaded.
- Input config: valid configs with known fixture secret values.
- Expected result: stream failure logs classify errors without leaking tokens, UUIDs, target metadata, or envelope MACs.
- Pass/fail criteria: pass if scanner over log sink finds no raw fixtures; fail on any secret leak.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: failing Worker, failing Xray runner, failing finalizer, log sink.

## Q-007-TC-003 - Panic recovery redaction

- Test case ID: `Q-007-TC-003`
- Setup: trigger controlled panic inside a component after adding secret values to context.
- Input config: test profile with fake secret fixtures.
- Expected result: recovered panic output redacts secret values.
- Pass/fail criteria: pass if panic log contains safe error class only; fail if raw context values appear.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: panic-injecting dialer, memory log sink.

## Q-007-TC-004 - Friend output not logged

- Test case ID: `Q-007-TC-004`
- Setup: run shared-access generator with memory stdout/stderr/log sinks.
- Input config: two friends with generated UUIDs.
- Expected result: client JSON, VLESS URI, QR-ready text, and raw UUIDs are written only to intended output files, not logs.
- Pass/fail criteria: pass if logs contain labels and hashes only; fail if generated credentials appear.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: temp output directory, deterministic UUID generator, memory log sink.

## Q-007-TC-005 - Manifest hash-only storage

- Test case ID: `Q-007-TC-005`
- Setup: generate shared-access bundle.
- Input config: friend with known UUID fixture.
- Expected result: manifest stores `UUIDHash` and `ConfigHash`, not raw UUID or full config.
- Pass/fail criteria: pass if raw UUID and VLESS URI are absent from manifest; fail otherwise.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: deterministic UUID generator, temp filesystem.

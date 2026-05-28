# Q-009 - Postchiha envelope/replay test plan

Owner: QA Engineer

Goal: verify two-envelope privacy, authenticated parsing, timestamp checks, and independent outer/inner replay caches.

## Q-009-TC-001 - Outer envelope hides target

- Test case ID: `Q-009-TC-001`
- Setup: seal a postchiha envelope for a known target.
- Input config: target host `target.example`, target port `443`, valid postchiha and finalizer secrets.
- Expected result: serialized outer envelope contains no raw target host or port.
- Pass/fail criteria: pass if byte/string scan finds no target metadata outside encrypted inner payload; fail if target is visible.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: deterministic nonce source for test fixtures.

## Q-009-TC-002 - Outer replay duplicate rejected

- Test case ID: `Q-009-TC-002`
- Setup: national Worker replay cache initialized empty.
- Input config: submit the same valid outer envelope twice.
- Expected result: first submit succeeds, second fails with `outer_replay_rejected`.
- Pass/fail criteria: pass if duplicate tracking ID or nonce is rejected; fail if replay passes.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake replay cache, fake clock.

## Q-009-TC-003 - Inner replay independent

- Test case ID: `Q-009-TC-003`
- Setup: finalizer replay cache initialized empty and outer validation already passed.
- Input config: submit two envelopes with distinct outer metadata but duplicate inner tracking ID/nonce.
- Expected result: finalizer rejects second payload with `inner_replay_rejected`.
- Pass/fail criteria: pass if inner replay is caught independently; fail if outer uniqueness bypasses finalizer replay.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake finalizer decryptor harness, fake clock.

## Q-009-TC-004 - Timestamp and clock skew

- Test case ID: `Q-009-TC-004`
- Setup: configure `outer_ttl: 30s`, `inner_ttl: 30s`, `allowed_clock_skew: 10s`.
- Input config: stale envelope, future envelope within skew, and future envelope beyond skew.
- Expected result: stale and beyond-skew envelopes fail; within-skew envelope passes.
- Pass/fail criteria: pass if decisions match TTL/skew rules for both outer and inner; fail otherwise.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: fake clock.

## Q-009-TC-005 - Tamper failures fail closed

- Test case ID: `Q-009-TC-005`
- Setup: generate valid envelope, mutate one byte in MAC/tag, version, nonce, and inner payload in separate subcases.
- Input config: tampered serialized envelopes.
- Expected result: every tampered envelope is rejected without forwarding or dialing.
- Pass/fail criteria: pass if error class is parse/MAC/version failure and no downstream call occurs; fail if any tamper passes.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: no-op downstream spy.

# Q-008 - Postchiha config validation test plan

Owner: QA Engineer

Goal: verify postchiha config requires explicit chain components, valid capabilities, finalizer defaults, and no forbidden discovery behavior.

## Q-008-TC-001 - Required pools

- Test case ID: `Q-008-TC-001`
- Setup: run config validation.
- Input config: postchiha config missing `postchi_workers`, then missing `edge_workers`.
- Expected result: validation rejects each config before runtime construction.
- Pass/fail criteria: pass if errors identify the missing pool; fail if empty chains are accepted.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

## Q-008-TC-002 - Unique names

- Test case ID: `Q-008-TC-002`
- Setup: run config validation.
- Input config: duplicate postchi Worker names and duplicate edge names in separate subcases.
- Expected result: validation rejects duplicate names within each pool.
- Pass/fail criteria: pass if duplicate field path is reported; fail if later entries overwrite earlier entries.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: none.

## Q-008-TC-003 - Finalizer required by default

- Test case ID: `Q-008-TC-003`
- Setup: resolve postchiha config.
- Input config: base postchiha config omitting `finalizer_required` and omitting finalizer block in separate subcases.
- Expected result: `finalizer_required` defaults to true, and missing finalizer is rejected.
- Pass/fail criteria: pass if direct-edge is not enabled by omission; fail if config starts without finalizer.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake secret loader.

## Q-008-TC-004 - Edge capability consistency

- Test case ID: `Q-008-TC-004`
- Setup: run validation for edge fixtures.
- Input config: `allow_stateful_tunnel: true` with `supports_long_stream: false` or `max_stream_duration: 20s`.
- Expected result: validation rejects inconsistent stateful capability.
- Pass/fail criteria: pass if invalid capability combinations fail; fail if stateful streams can be routed to short-duration edges.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

## Q-008-TC-005 - Forbidden scanner keys

- Test case ID: `Q-008-TC-005`
- Setup: run config validation.
- Input config: postchiha config containing `scanner`, `tester`, `cidrs`, `best_ip`, or hidden discovery keys.
- Expected result: validation rejects every forbidden key.
- Pass/fail criteria: pass if all forbidden keys fail with precise errors; fail if any are ignored or accepted.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

# Q-002 - Base/advanced config test plan

Owner: QA Engineer

Goal: verify base config is sufficient for normal use, advanced config is opt-in, and defaults are centralized.

## Q-002-TC-001 - Safe base listener defaults

- Test case ID: `Q-002-TC-001`
- Setup: load config with only global base fields omitted.
- Input config: minimal supported profile config with no explicit `listen_host`, `listen_port`, or `public_bind_allowed`.
- Expected result: defaults resolve to `listen_host: 127.0.0.1`, `listen_port: 10808`, `public_bind_allowed: false`.
- Pass/fail criteria: pass if resolved config matches defaults from `internal/config/defaults.go`; fail if defaults differ or are scattered.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake secret loader.

## Q-002-TC-002 - Public bind rejected by default

- Test case ID: `Q-002-TC-002`
- Setup: run config validation.
- Input config: `listen_host: 0.0.0.0`, `public_bind_allowed: false`.
- Expected result: validation fails before listener startup.
- Pass/fail criteria: pass if error class is `bind_denied`; fail if process binds publicly.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

## Q-002-TC-003 - Advanced config ignored unless enabled

- Test case ID: `Q-002-TC-003`
- Setup: resolve config for each profile.
- Input config: `advanced.enabled: false` plus advanced strategy values that differ from defaults.
- Expected result: base behavior remains active and advanced-only features are not used.
- Pass/fail criteria: pass if resolved runtime mode uses base strategy; fail if advanced fields affect runtime while disabled.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: fake WorkerPool selector or fake Xray builder depending on profile.

## Q-002-TC-004 - Advanced config strict validation

- Test case ID: `Q-002-TC-004`
- Setup: run validation with advanced enabled.
- Input config: `advanced.enabled: true` with invalid duration, unknown strategy, zero retry attempts, and negative buffer size in separate subcases.
- Expected result: each invalid field is rejected with a precise validation error.
- Pass/fail criteria: pass if no invalid subcase reaches runtime construction; fail if invalid values are coerced silently.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

## Q-002-TC-005 - Secret fields are env var names

- Test case ID: `Q-002-TC-005`
- Setup: run validation for all profile configs.
- Input config: secret fields containing raw-looking values, empty strings, and valid env var names.
- Expected result: raw-looking and empty values are rejected; valid env names are accepted.
- Pass/fail criteria: pass if fields such as `uuid_env`, `secret_env`, `postchi_secret_env`, and `finalizer_secret_env` only accept env names; fail if raw values pass.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

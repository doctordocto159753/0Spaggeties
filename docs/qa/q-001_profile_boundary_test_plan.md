# Q-001 - Profile boundary test plan

Owner: QA Engineer

Goal: prove that `national_server`, `reality_server`, and `postchiha` remain separate runtime profiles and that deprecated profiles are rejected.

## Q-001-TC-001 - Supported profile registry

- Test case ID: `Q-001-TC-001`
- Setup: run config validation with the profile registry loaded.
- Input config: `active_profile: national_server`, `active_profile: reality_server`, and `active_profile: postchiha` in separate minimal configs.
- Expected result: each supported profile is accepted and mapped to its own dialer family.
- Pass/fail criteria: pass if all three profile names validate and select distinct constructors; fail if any name is rejected or aliases another profile.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake secret loader with non-secret fixture values.

## Q-001-TC-002 - Deprecated profile rejection

- Test case ID: `Q-001-TC-002`
- Setup: run config validation.
- Input config: `active_profile: local` and `active_profile: foreign_server` in separate configs.
- Expected result: validation fails with an actionable unsupported-profile error.
- Pass/fail criteria: pass if both names are rejected before runtime startup; fail if either profile starts or silently maps to another profile.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

## Q-001-TC-003 - Friend sharing limited to reality_server

- Test case ID: `Q-001-TC-003`
- Setup: invoke shared-access generator and profile config validation.
- Input config: generator request against `reality_server`, then equivalent requests against `national_server` and `postchiha`.
- Expected result: generator accepts only `reality_server` inputs.
- Pass/fail criteria: pass if non-REALITY profiles fail with `profile_not_shareable`; fail if they produce friend configs.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: temp output directory, fake server metadata.

## Q-001-TC-004 - No cross-profile forbidden keys

- Test case ID: `Q-001-TC-004`
- Setup: run schema/config validation.
- Input config: `reality_server` config containing `workers`, `scanner`, `postchi_secret_env`, and `edge_workers`.
- Expected result: validation rejects keys that belong to other profiles or forbidden discovery behavior.
- Pass/fail criteria: pass if validation returns precise field-level errors; fail if forbidden keys are ignored or accepted.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

## Q-001-TC-005 - StreamDialer boundary

- Test case ID: `Q-001-TC-005`
- Setup: start local gateway with a fake profile dialer.
- Input config: each supported profile with local listener bound to `127.0.0.1`.
- Expected result: gateway depends only on the profile-neutral stream dialer interface.
- Pass/fail criteria: pass if gateway tests can run with a fake dialer and without Worker/Xray/Postchiha internals; fail if gateway imports profile-specific packages.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: fake `StreamDialer`.

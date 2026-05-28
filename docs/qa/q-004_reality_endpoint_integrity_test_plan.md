# Q-004 - Reality endpoint integrity test plan

Owner: QA Engineer

Goal: prove `reality_server` uses exactly configured endpoints and contains no scanner, tester, CIDR probing, BestIP, or hidden substitution.

## Q-004-TC-001 - Base endpoint exactness

- Test case ID: `Q-004-TC-001`
- Setup: build REALITY runtime config from a fixture.
- Input config: `server: reality.example.com`, `port: 443`, `sni: www.example.com`.
- Expected result: generated Xray outbound uses exactly `reality.example.com:443`.
- Pass/fail criteria: pass if no alternate IP, backup host, or discovered endpoint appears; fail if endpoint is modified.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake secret loader.

## Q-004-TC-002 - Forbidden discovery keys rejected

- Test case ID: `Q-004-TC-002`
- Setup: run config validation.
- Input config: `reality_server` with `scanner`, `tester`, `cidrs`, `best_ip`, and `backup_ip` in separate subcases.
- Expected result: validation rejects every forbidden key.
- Pass/fail criteria: pass if all subcases fail with field-level errors; fail if any key is ignored or accepted.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: none.

## Q-004-TC-003 - No scanner code path invoked

- Test case ID: `Q-004-TC-003`
- Setup: instrument scanner/tester packages with test doubles that fail the test if called.
- Input config: valid `reality_server` config.
- Expected result: runtime construction and one fake stream handoff never call scanner/tester code.
- Pass/fail criteria: pass if call count is zero; fail on any scanner/tester invocation.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: panic-on-call scanner/tester fakes, fake Xray runner.

## Q-004-TC-004 - Advanced Xray balancer explicit endpoints only

- Test case ID: `Q-004-TC-004`
- Setup: build advanced Xray config.
- Input config: `advanced.enabled: true`, `xray_balancer.enabled: true`, two explicit endpoints.
- Expected result: Xray config contains only the two explicit endpoints and uses Xray-native balancer fields.
- Pass/fail criteria: pass if Falafel does not create a Go-side balancer and no implicit endpoint appears; fail otherwise.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: fake Xray config builder sink.

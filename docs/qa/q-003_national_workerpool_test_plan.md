# Q-003 - National WorkerPool test plan

Owner: QA Engineer

Goal: verify Worker selection, health states, failover, retry boundaries, and stream pinning for `national_server`.

## Q-003-TC-001 - Failover order

- Test case ID: `Q-003-TC-001`
- Setup: create WorkerPool with three fake Workers.
- Input config: `strategy: failover`, Workers `primary`, `backup`, `third`; fake `primary` setup fails, `backup` succeeds.
- Expected result: attempts occur in configured order and stop after `backup` establishes.
- Pass/fail criteria: pass if attempt log is `primary`, `backup`; fail if `third` is attempted after success or order differs.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake Worker HTTP servers or fake transport.

## Q-003-TC-002 - Degraded used after healthy candidates fail

- Test case ID: `Q-003-TC-002`
- Setup: WorkerPool snapshot with one healthy failing Worker and one degraded succeeding Worker.
- Input config: `strategy: health_aware`, retry max high enough for both attempts.
- Expected result: degraded Worker is attempted only after healthy candidate fails pre-stream.
- Pass/fail criteria: pass if degraded selection is last eligible fallback; fail if degraded is preferred over healthy.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: deterministic health snapshot, fake transport.

## Q-003-TC-003 - Retry stops after stream establishment

- Test case ID: `Q-003-TC-003`
- Setup: fake first Worker establishes streaming response then resets mid-stream; second Worker is available.
- Input config: `retry.max_attempts: 2`.
- Expected result: stream fails without retrying second Worker.
- Pass/fail criteria: pass if second Worker receives zero stream attempts after establishment; fail if live stream migrates.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: streaming Worker server that can reset after first byte.

## Q-003-TC-004 - Unknown startup eligibility

- Test case ID: `Q-003-TC-004`
- Setup: create WorkerPool before first health probe completes.
- Input config: two enabled Workers with state `unknown`.
- Expected result: selector can choose an unknown Worker according to strategy.
- Pass/fail criteria: pass if startup does not block indefinitely waiting for health; fail if no stream can start until first probe.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: paused health checker, fake clock.

## Q-003-TC-005 - All workers unavailable

- Test case ID: `Q-003-TC-005`
- Setup: all fake Workers fail setup or are unhealthy.
- Input config: `retry.max_attempts: 2`, two Workers.
- Expected result: no stream establishes and error class is `all_workers_unavailable`.
- Pass/fail criteria: pass if gateway receives deterministic failure and no scanner/substitution occurs; fail if it hangs or invents an endpoint.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: fake Worker servers returning failures, log sink.

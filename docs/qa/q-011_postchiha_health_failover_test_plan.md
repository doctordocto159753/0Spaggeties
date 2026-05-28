# Q-011 - Postchiha health/failover test plan

Owner: QA Engineer

Goal: verify postchiha health states, failover, degraded behavior, and all-paths-down behavior across national and edge pools.

## Q-011-TC-001 - National Worker pre-stream failover

- Test case ID: `Q-011-TC-001`
- Setup: two national Worker fakes; first fails before establishment, second succeeds.
- Input config: `postchi_balancing.strategy: failover`, retry max allows two attempts.
- Expected result: route retries to second national Worker before establishment.
- Pass/fail criteria: pass if second Worker establishes and stream succeeds; fail if no retry occurs or both are used after establishment.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: failing national Worker, successful national Worker, fake edge/finalizer.

## Q-011-TC-002 - Edge pre-stream failover

- Test case ID: `Q-011-TC-002`
- Setup: one national Worker, two compatible edges; first edge fails setup, second succeeds.
- Input config: `edge_balancing.strategy: failover`, retry max allows alternate edge.
- Expected result: path establishes through second edge.
- Pass/fail criteria: pass if failed edge receives setup attempt only and second edge carries stream; fail if incompatible retry happens mid-stream.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: fake national Worker, failing edge, successful edge, fake finalizer.

## Q-011-TC-003 - Degraded edge selection requires advanced allowance

- Test case ID: `Q-011-TC-003`
- Setup: selector with no healthy edges and one degraded long-stream-capable edge.
- Input config: advanced disabled, then advanced enabled with degraded selection allowed.
- Expected result: disabled advanced mode fails; enabled advanced mode may select degraded edge.
- Pass/fail criteria: pass if degraded edge is not silently selected in base mode; fail if base mode uses it.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: static health snapshot.

## Q-011-TC-004 - Health probe state transitions

- Test case ID: `Q-011-TC-004`
- Setup: fake health endpoints returning success/failure sequences.
- Input config: `failure_threshold: 3`, `recovery_threshold: 2`.
- Expected result: states transition unknown to healthy/degraded/unhealthy and recover after thresholds.
- Pass/fail criteria: pass if counters and states match contract; fail if thresholds are ignored.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: fake health endpoints, fake clock.

## Q-011-TC-005 - All paths unavailable

- Test case ID: `Q-011-TC-005`
- Setup: all national Workers or all compatible edges unavailable.
- Input config: valid postchiha config with retry attempts exhausted.
- Expected result: stream fails pre-establishment with `all_paths_unavailable`.
- Pass/fail criteria: pass if no hidden endpoint substitution occurs and health probes continue; fail if stream hangs or invents a path.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: failing Worker/edge pool, log sink.

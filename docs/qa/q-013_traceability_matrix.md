# Q-013 - Traceability matrix

Owner: QA Engineer

Goal: map critical requirements to tests and verify logs/metrics are useful without leaking sensitive data.

## Q-013-TC-001 - Trace ID on every stream event

- Test case ID: `Q-013-TC-001`
- Setup: run one successful stream and one failing stream per profile with memory log sink.
- Input config: valid minimal configs using fakes.
- Expected result: every stream lifecycle event includes `trace_id`.
- Pass/fail criteria: pass if accepted, established, completed, and failed events all contain non-empty trace IDs; fail if any event lacks one.
- Owner: QA Engineer
- Blocker classification: high
- Test type: integration
- Required fakes: fake dialers, memory log sink.

## Q-013-TC-002 - Postchiha chain ID propagation

- Test case ID: `Q-013-TC-002`
- Setup: run postchiha stream through fake national Worker, edge, and finalizer.
- Input config: valid postchiha chain.
- Expected result: same `chain_id` appears at local engine, national Worker, edge, and finalizer.
- Pass/fail criteria: pass if all hop logs correlate by one chain ID; fail if chain ID changes or is missing.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: fake hop servers, memory log sinks.

## Q-013-TC-003 - Error class coverage

- Test case ID: `Q-013-TC-003`
- Setup: trigger representative failures from each taxonomy group.
- Input config: configs that cause bind denial, all Workers down, Xray config invalid, envelope invalid, and policy denied.
- Expected result: every failure maps to a documented `error_class`.
- Pass/fail criteria: pass if no failure emits empty, raw, or unknown error class except controlled `internal_error`; fail otherwise.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: fake failing components.

## Q-013-TC-004 - Safe metrics labels

- Test case ID: `Q-013-TC-004`
- Setup: collect metrics during streams and failures.
- Input config: fixture target, UUID, short ID, routing token, and envelope MAC.
- Expected result: metrics include safe counts/latencies but no forbidden labels.
- Pass/fail criteria: pass if raw secret and target fixtures are absent from metric names and labels; fail on any forbidden label.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: in-memory metrics registry.

## Q-013-TC-005 - Requirement-to-test mapping review

- Test case ID: `Q-013-TC-005`
- Setup: review QA plan IDs against network contract requirements.
- Input config: the Q-001 through Q-014 plans and docs/network contracts.
- Expected result: each release-blocking contract has at least one test case ID.
- Pass/fail criteria: pass if matrix has no untested release blocker; fail if a critical requirement has no planned test.
- Owner: QA Engineer
- Blocker classification: high
- Test type: unit
- Required fakes: none.

## Matrix seeds

| Requirement | Primary test cases |
| --- | --- |
| only supported profiles accepted | `Q-001-TC-001`, `Q-001-TC-002` |
| friend sharing only in REALITY | `Q-001-TC-003`, `Q-014-TC-001` |
| safe bind default | `Q-002-TC-001`, `Q-002-TC-002` |
| national retry pre-stream only | `Q-003-TC-003`, `Q-006-TC-005` |
| REALITY no scanner/tester | `Q-004-TC-002`, `Q-004-TC-003` |
| Xray config validity | `Q-005-TC-001`, `Q-005-TC-002` |
| stream half-close/backpressure | `Q-006-TC-004`, `Q-010-TC-001` |
| secret redaction | `Q-007-TC-001`, `Q-007-TC-004`, `Q-013-TC-004` |
| postchiha config strictness | `Q-008-TC-001`, `Q-008-TC-004` |
| postchiha envelope privacy/replay | `Q-009-TC-001`, `Q-009-TC-002`, `Q-009-TC-003` |
| postchiha route pinning | `Q-010-TC-002` |
| postchiha health/failover | `Q-011-TC-001`, `Q-011-TC-005` |
| finalizer SSRF policy | `Q-012-TC-001`, `Q-012-TC-005` |

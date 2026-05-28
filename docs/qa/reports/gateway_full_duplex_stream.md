# QE-011 - Gateway full-duplex stream

- Owner: QA Engineer
- Scope: bidirectional stream behavior, half-close propagation, cancellation path.
- Evidence:
  - **Remediation validation:** `scripts/qa/no_go_remediation_validation_streams.log`
  - Developer context: `docs/qa/reports/no_go_remediation_developer_report.md`
  - Implementation/tests: `internal/transport/pump.go`, `internal/transport/pump_test.go`

## Result

- Status: **PASS** (post-remediation)
- **2026-05-12:** After developer harness fix (single consumer per relay direction; TCP loopback for portable half-close), high-repeat transport tests completed with **exit 0**.
  - `go test -timeout=10m -count=100 -v ./internal/transport/...`
  - `go test -timeout=10m -count=50 -v ./internal/transport/... ./internal/gateway/... ./internal/worker/... ./internal/postchiha/...`
- Prior intermittent `TestPump_BidirectionalCopy` / shared-`io.Pipe` reader race is **resolved at test harness level** per developer report; production `Pump` unchanged.

## Blockers

- None for stream full-duplex **in executed test scope**.

## Historical (pre-remediation)

- Legacy evidence: `scripts/qa/qa-stress-20260512.log` — retained for audit only.

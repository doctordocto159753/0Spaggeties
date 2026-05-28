# Q-006 - General stream reliability test plan

Owner: QA Engineer

Goal: verify full-duplex stream behavior, timeout boundaries, half-close handling, and resource cleanup across profiles.

## Q-006-TC-001 - Five-minute smoke stream

- Test case ID: `Q-006-TC-001`
- Setup: run local gateway with a fake echo upstream.
- Input config: each profile using test-safe fake upstreams and idle timeout above 5 minutes.
- Expected result: bidirectional echo stream remains active for at least 5 minutes.
- Pass/fail criteria: pass if bytes continue both directions and no timeout fires; fail on disconnect, deadlock, or goroutine leak.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: smoke
- Required fakes: local echo server, fake Worker/Xray/Postchiha dialers.

## Q-006-TC-002 - Thirty-to-sixty-minute soak stream

- Test case ID: `Q-006-TC-002`
- Setup: run one or more streams through fake upstreams.
- Input config: production-like copy buffer and idle timeout settings.
- Expected result: active streams survive 30 to 60 minutes without absolute timeout.
- Pass/fail criteria: pass if traffic continues and memory/goroutines remain bounded; fail if active streams are closed by wall-clock timeout.
- Owner: QA Engineer
- Blocker classification: high
- Test type: soak
- Required fakes: echo server, fake clock where practical, resource monitor.

## Q-006-TC-003 - Concurrent stream stress

- Test case ID: `Q-006-TC-003`
- Setup: start gateway with configured connection limit.
- Input config: `max_connections: 128` or test-specific limit.
- Expected result: streams up to the limit are accepted; streams above the limit are rejected cleanly.
- Pass/fail criteria: pass if no unbounded memory growth and rejection error class is `connection_limit_exceeded`; fail if process crashes or exceeds limit.
- Owner: QA Engineer
- Blocker classification: high
- Test type: stress
- Required fakes: many local clients, fake upstream echo service.

## Q-006-TC-004 - Half-close propagation

- Test case ID: `Q-006-TC-004`
- Setup: connect client, send data, then close client write side while upstream keeps writing.
- Input config: profile under test with half-close-capable fake upstream.
- Expected result: upstream observes write half-close and downstream bytes still reach client.
- Pass/fail criteria: pass if reverse direction remains open until upstream EOF; fail if stream deadlocks or closes both directions prematurely.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: half-close-aware TCP server.

## Q-006-TC-005 - Idle versus active timeout

- Test case ID: `Q-006-TC-005`
- Setup: run two streams, one idle and one with periodic traffic.
- Input config: `idle_timeout: 5s` in test mode.
- Expected result: idle stream closes after timeout; active stream remains open.
- Pass/fail criteria: pass if only idle stream closes; fail if active stream closes because of absolute time.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: fake upstream, controllable ticker or fake clock.

# General streaming requirements

This contract applies to every Falafel profile. A profile-specific document may add stricter requirements, but it must not weaken this file.

## Stream establishment

A stream is considered established at the earliest of:

- the local gateway has accepted the inbound application connection, selected a profile dialer, and the dialer has received a successful upstream response that commits the upstream path; or
- bytes have been copied in either direction between the local connection and the selected upstream path.

For HTTP-based dialers, the commit point is the first successful streaming response from the upstream endpoint, not the completion of the full response body. For embedded Xray, the commit point is the successful handoff of the local connection to the Xray outbound.

## Retry boundary

Retry is allowed only before stream establishment. After establishment:

- Falafel must not retry the stream on another Worker, edge, finalizer, endpoint, or Xray outbound.
- Falafel must not replay already-read bytes.
- Falafel must not migrate the live stream.
- Falafel must not hide the failure with a resume mechanism.

If the selected path fails after establishment, the stream fails and the local application observes EOF, reset, or an appropriate proxy error.

## Required stream behavior

- Streams are full duplex.
- Implementations must copy both directions concurrently.
- Implementations must not buffer the full request body, response body, or tunnel payload in memory.
- Copy buffers must be bounded and preferably sourced from the shared buffer pool.
- One-sided EOF must not deadlock the opposite direction.
- When the runtime and transport support it, a half-close from one side must be propagated to the peer write side while the reverse direction remains open.
- Disconnects must release goroutines, sockets, buffers, active counters, timers, and context state.
- Active streams must not be killed by a short absolute timeout.
- Idle timeout applies only when neither direction has useful traffic for the configured idle interval.

## Timeouts

Connection setup timeouts, health probe timeouts, and response header timeouts are pre-stream controls. Idle timeout is a live-stream control and starts only after establishment.

Default targets:

- setup attempt timeout: profile-specific, normally 10 seconds
- response header timeout: profile-specific, normally 15 seconds
- live stream idle timeout: normally 90 seconds
- no default absolute lifetime limit for active streams

If a platform has a hard maximum stream duration, the selector must treat that as a capability constraint. It must not pretend the stream can be kept alive by periodic reconnects.

## Backpressure

Falafel must preserve TCP and transport backpressure:

- slow downstream readers must slow upstream reads
- slow upstream readers must slow local reads
- bounded queues only
- no unbounded goroutine spawning per chunk
- no unbounded in-memory accumulation
- cancellation must interrupt blocked reads and writes where the platform permits it

## Test targets

QA must include:

- smoke: one bidirectional stream remains active for at least 5 minutes
- soak: one or more bidirectional streams remain active for 30 to 60 minutes
- stress: concurrent streams at the configured connection limit and near the limit
- half-close: client write close with server still sending
- upstream EOF: upstream closes cleanly and local side exits without goroutine leaks
- downstream EOF: local app closes and upstream is closed promptly
- idle timeout: idle stream is closed after the configured interval
- active timeout: active stream is not closed merely because wall-clock time passed

## Failure expectations

Mid-stream failure is visible to the local application. Implementations may classify and log the failure, but they must not retry, replay, or substitute a path after establishment.

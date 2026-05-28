# Soak Testing

Minimum soak matrix:

- runtime HTTP CONNECT + fake echo
- runtime SOCKS5 + fake echo
- TeleBridge H2 with Privacy Core off
- TeleBridge H2 with Privacy Core on
- TeleBridge WebSocket with Privacy Core on
- `cdn_finalizer` with Privacy Core on
- `cdn_finalizer` with Privacy Core off
- controlled endpoint fallback failure

Minimum durations:

- 30 streams for 30 minutes
- 100 streams for 15 minutes
- 1 stream for 2 hours

Collect goroutines, heap, RSS where available, file descriptors or Windows handles, active streams, bytes up/down, Privacy Core queue depth, replay cache entries, endpoint failovers, auth failures, policy denials, idle timeouts, scheduler lifecycle, and cover-loop lifecycle.

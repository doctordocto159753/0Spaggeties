# C-113-001 — Gateway stream context after successful DialStream

**Product:** Falafel v1.1.3  
**Scope:** Fix unsafe immediate cancellation of `DialStream` context after CONNECT establishment for profiles (for example `national_server`, `postchiha`) whose HTTP/2 request lifecycle is tied to that context.

---

## Root cause

`internal/gateway/gateway.handle` used `context.WithTimeout`, called `DialStream`, then invoked the returned `cancel()` **immediately**, even when dialing succeeded. For `national.DialStream` and `postchiha.DialStream`, the outbound HTTP request is built with `http.NewRequestWithContext(ctx, ...)` where `ctx` is the gateway-supplied dial context. Canceling it right after `DialStream` returns tears down the in-flight HTTP/2 stream despite a successful CONNECT, while the gateway still intends to pump bytes until the tunnel ends.

---

## Exact code change

### `internal/gateway/gateway.go`

1. **`Options.DialEstablishTimeout`** — Optional pre-stream establishment budget (defaults to **30s** when unset; **`0`** means default; **negative** rejected in `New`).

2. **`handle`** — Replaced `WithTimeout` plus immediate `cancel()` with:

- `dialCtx, dialCancel := context.WithCancel(ctx)`
- `timer := time.AfterFunc(dialBudget, dialCancel)`
- On **`DialStream` error:** `timer.Stop()`, `dialCancel()`, respond `502`.
- On **success:** if `timer.Stop()` is **`false`** (timer already fired), treat as establishment failure: `stream.Close()`, `dialCancel()`, `502` (defensive).
- On **success with timer stopped:**  
  `defer func() { _ = stream.Close(); dialCancel() }()` — **the live dial context stays valid until the returned stream closes** after `Pump` returns.
- **`dialEstablishDuration()`** resolves configured or default timeout.

Relevant excerpt:

```168:192:internal/gateway/gateway.go
	dialCtx, dialCancel := context.WithCancel(ctx)
	dialBudget := g.dialEstablishDuration()
	timer := time.AfterFunc(dialBudget, dialCancel)
	stream, err := g.opts.Dialer.DialStream(dialCtx, target)
	if err != nil {
		timer.Stop()
		dialCancel()
		// ... 502 ...
		return
	}
	if !timer.Stop() {
		// Establish timer already fired; the stream must not be used.
		_ = stream.Close()
		dialCancel()
		// ... 502 ...
		return
	}
	defer func() {
		_ = stream.Close()
		dialCancel()
	}()
```

The package-level guarantee text was tightened to distinguish **pre-stream** establishment budget from the **live** pump.

### `internal/national/dialer.go` / `internal/postchiha/dialer.go`

**Documentation only:** Notes that callers (the gateway) must keep the parent dial context alive until the returned stream closes. Behavior was already aligned (`attemptCtx` plus cancel-on-close wrappers).

---

## Tests added (`internal/gateway/gateway_test.go`)

| Test | Intent |
|------|--------|
| `TestGateway_DialContextNotCanceledImmediatelyAfterSuccess` | After `200 Connection Established`, captured `DialStream` context remains alive; duplex still moves bytes. |
| `TestGateway_PreStreamTimeoutStillFailsHungDial` | `blockingDialer` with **150ms** `DialEstablishTimeout` yields **`502`** within a bounded time. |
| `TestGateway_ClientDisconnectEventuallyTearsDownDialContext` | After client disconnect and **`CloseWrite`** on fake upstream (so `Pump` can finish), **`dctx`** is canceled via deferred teardown. |
| `TestGateway_ServeCancelPropagatesToDialContext` | Canceling gateway `Serve` context leads to **`dctx.Done()`**. |
| `TestGateway_LateSuccessAfterBudgetClosesStreamWith502` | Dialer ignores canceled context but returns later; **`timer.Stop()==false`** closes stream + **`502`**. |

Helpers: `newTestGatewayWithBudget`, `captureCtxDialer`, `blockingDialer`, `lateSuccessDialer`, `readConnectEstablished`.

**Retry semantics:** Unchanged (no retry after stream establishment; no live migration).

---

## Commands run

- `go clean -testcache`
- `go test -v ./internal/gateway/... ./internal/national/... ./internal/postchiha/...`
- `go test -timeout=10m -count=100 -v ./internal/gateway/... ./internal/transport/... ./internal/national/... ./internal/postchiha/...`
- `go test ./...`

---

## Pass / fail

All of the above completed with **PASS** / exit code **0** on the development host.

---

## Is live stream context preserved after successful DialStream?

**Yes.** On successful `DialStream`, the gateway does **not** invoke `dialCancel()` until `stream.Close()` runs in the `defer` after `Pump` exits (aside from gateway **Serve** shutdown canceling parent `ctx`, or defensive handling when the establishment timer wins before a misbehaved dialer returns). The **`dialCtx` passed into `DialStream` therefore stays valid for national/postchiha HTTP relay for the tunnel lifetime**, matching requirement (1)-(3).

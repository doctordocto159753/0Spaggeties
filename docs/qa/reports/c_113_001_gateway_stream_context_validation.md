# C-113-001 — Gateway stream context (Falafel v1.1.3)

**Validation date:** 2026-05-14  
**Scope:** Gateway must not cancel a **live** stream context immediately after `DialStream` succeeds; pre-stream budget must still bound `DialStream`; teardown must occur on close, disconnect, or shutdown.

## Code review — `internal/gateway/gateway.go`

### Dial / establish phase (pre-stream)

- `dialCtx, dialCancel := context.WithCancel(ctx)` — child of the **Serve** context (`ctx`).
- `timer := time.AfterFunc(dialBudget, dialCancel)` enforces **`DialEstablishTimeout`** on **`DialStream(dialCtx, target)`** only.
- **Failure:** `dialCancel()` and `timer.Stop()` on error paths.
- **Success + deadline race:** if the timer already fired, the stream is closed and the client gets **502** (`dial abandoned`); no “extra” use of the stream.
- **Success + timer stopped:** a `defer` schedules `stream.Close()` and **`dialCancel()`** when **`handle` returns** — i.e. **not** immediately after `DialStream` returns.

### Live stream phase (post-CONNECT 200)

- After sending **`200 Connection Established`**, the gateway builds **`streamCtx, streamCancel := context.WithCancel(ctx)`** — a **new** child of **`ctx`**, **not** of **`dialCtx`**.
- **`transport.Pump(streamCtx, wrapped, stream, …)`** runs the data plane on **`streamCtx`**.
- **`streamCancel`** is **`defer`’d** in **`handle`**, so the live stream context is canceled when **`handle` exits** (after pump completes or after cleanup), not at dial return.

**Conclusion vs release rule:** A successful **`DialStream`** does **not** immediately cancel the context used for the live pump: the pump uses **`streamCtx`**, and neither **`streamCancel()`** nor **`dialCancel()`** runs on the success path at dial return — only **`defer`s** and gateway/pump-driven teardown.

### Pre-stream timeout (hanging `DialStream`)

- **`TestGateway_PreStreamTimeoutStillFailsHungDial`** (and **`blockingDialer`**) confirms a dial that only returns when **`dialCtx` is canceled** fails within the establish budget and yields **502**.

### Cancellation: stream close, client disconnect, gateway shutdown

| Event | Mechanism |
|-------|-----------|
| **Gateway shutdown** | **`Serve`** cancels **`ctx`** → **`streamCtx`** is canceled → **`transport.Pump`** sees **`ctx.Done()`**, closes client and upstream, waits for copy goroutines (`pump.go`). |
| **Client disconnect** | **`handle`** `defer client.Close()`; pump **`io.Copy`** errors / EOF; **`handle` exits**; **`defer streamCancel()`** and dial cleanup **`defer`** run. |
| **`TestGateway_ClientDisconnectEventuallyTearsDownDialContext`** | Exercises post-CONNECT teardown so the dial context is not left dangling incorrectly (after FIN-style half-close on the fake upstream). |
| **`TestGateway_ServeCancelPropagatesToDialContext`** | **`cancel()` on gateway **`ctx`** propagates to the stored dial context (same root **`ctx`**). |

**`internal/transport/pump.go`:** On **`ctx.Done()`**, **`Pump`** closes both **`client`** and **`upstream`**, then waits for both copy directions — consistent with shutdown while a stream is live.

## Tests executed

| Command | Result |
|---------|--------|
| `go clean -testcache` | **exit 0** |
| `go test -v ./internal/gateway/... ./internal/national/... ./internal/postchiha/...` | **exit 0** |
| `go test -timeout=10m -count=100 -v ./internal/gateway/... ./internal/transport/... ./internal/national/... ./internal/postchiha/...` | **exit 0** |
| `go test ./...` | **exit 0** |

## Key regression tests (gateway)

- **`TestGateway_DialContextNotCanceledImmediatelyAfterSuccess`** — immediately after **200**, dial context must not be **`Done`**; bytes must still reach the upstream fake stream.
- **`TestGateway_PreStreamTimeoutStillFailsHungDial`** — establish budget still fails a stuck dial (**502**, bounded time).
- **`TestGateway_LateSuccessAfterBudgetClosesStreamWith502`** — if **`DialStream` returns after the timer wins, stream is closed and client sees **502**.
- **`TestGateway_ClientDisconnectEventuallyTearsDownDialContext`** / **`TestGateway_ServeCancelPropagatesToDialContext`** — teardown paths.

## Verdict

**PASS**

Successful **`DialStream`** does not immediately cancel the context that governs the live **`Pump`**; establish timeout remains on **`dialCtx`** only; national/postchiha/transport stress and full **`go test ./...`** succeeded.

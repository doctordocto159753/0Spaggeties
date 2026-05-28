# C-114-002 - pre-stream attempt timer race fix

- Owner: CTO direct patch
- Status: PATCHED; Go regression pending in Go 1.26 environment

## Root cause

`internal/national.DialStream` and `internal/postchiha.DialStream` used
`time.AfterFunc(perAttempt, cancelAttempt)`, called `openStream`, then returned
the stream on success without checking whether the timer had already fired. A
late success could therefore hand the gateway a stream whose HTTP request context
was already canceled.

## Fix

Updated both dialers so that on successful `openStream`:

1. `timer.Stop()` is checked.
2. If it returns `false`, the stream is closed, `cancelAttempt()` is called, the
   selected worker is marked failed, and the attempt is treated as
   `context.DeadlineExceeded`.
3. Only streams whose attempt timer was stopped before firing are returned.

Files changed:

- `internal/national/dialer.go`
- `internal/postchiha/dialer.go`

## Required validation outside this container

```bash
go clean -testcache
go test -v ./internal/national/... ./internal/postchiha/...
go test -timeout=10m -count=100 -v ./internal/national/... ./internal/postchiha/... ./internal/gateway/... ./internal/transport/...
go test ./...
```

## Release note

This closes the residual timer race identified after the gateway context fix.
Do not mark this fully QA-closed until the Go 1.26 test suite passes.

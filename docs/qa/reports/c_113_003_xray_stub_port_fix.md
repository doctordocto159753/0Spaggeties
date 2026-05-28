# C-113-003 Xray embedded stub inbound port — QA report

## Summary

Embedded REALITY configs no longer hardcode SOCKS stub port `38447` at runtime. `xray.RealityOptions` carries `StubInboundPort` (required in builder validation). `reality.newWithStart` allocates `127.0.0.1:0` before `BuildRealityClientConfig` / balancer build. Exported friend `client.json` from `internal/share` still uses placeholder `38447` for standalone clients (outside Falafel process).

## Files changed

- `internal/xray/config.go` — `StubInboundPort`, `baseConfig(opts)`
- `internal/xray/config_test.go`, `internal/xray/engine_smoke_test.go`
- `internal/reality/dialer.go` — ephemeral loopback allocation
- `internal/reality/engine_smoke_test.go`
- `internal/share/reality.go` — explicit `StubInboundPort: 38447` for issued JSON
- `internal/reality/stub_integration_test.go` — occupy `38447`, real/concurrent embedded start

## Commands run

- `go clean -testcache`
- `go test -v ./internal/xray/... ./internal/reality/...`
- `go test -tags noxray ./internal/xray/... ./internal/reality/...`
- `go test ./...`
- `go build ./...`

## Result

PASS.

## Risks / notes

Ephemeral allocation uses bind-then-close; a narrow TOCTOU window exists before Xray binds the same port, but the prior fixed port collided reliably under concurrency or when `38447` was occupied.

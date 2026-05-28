# Postchiha operational worker/finalizer patch report

## Summary
This patch turns the v1.1.8 postchiha skeleton into a deployable reference chain while preserving the strict finalizer-locator privacy boundary.

Implemented:
- National postchi Worker entrypoint: `worker/postchiha_national/worker.mjs`
- Cloudflare edge Worker entrypoint: `worker/postchiha_edge/worker.mjs`
- Finalizer HTTP stream service: `server/postchiha_finalizer/cmd/postchiha-finalizer/main.go`
- Strict opaque route-id validation in Go and Worker code
- Removal of legacy client-side finalizer locator opt-in
- Updated env examples for national, edge, and finalizer deployments

## Privacy boundary
Finalizer locator is forbidden in:
- laptop config
- laptop-to-national headers/body
- outer envelope
- national Worker processing/logs
- national-to-edge headers/body

Finalizer locator is allowed only at Cloudflare edge via env/secrets, and at finalizer deployment configuration.

## Flow after patch
Laptop/Falafel sends a length-prefixed `OuterEnvelope` and stream body to national Worker. National validates headers, verifies the outer AEAD tag, consumes replay, and forwards the same stream body to one of the configured edge Worker URLs selected by route-id round-robin/weighting. Edge resolves the finalizer from env/secrets only and streams the request to `/stream` on the finalizer. Finalizer verifies outer, decrypts inner, applies destination policy, opens the target TCP connection, and streams bytes back through the same HTTP response path.

## Lightweight Worker design
Workers do not decrypt the inner payload and do not buffer user traffic. National buffers only the first envelope frame. Edge forwards request/response streams. No heartbeat bytes are injected into user streams because that would corrupt TLS/TCP payloads; liveness is handled through `/health`, stream pinning, connection timeouts, and wall-clock session limits.

## Multi-worker / load-balancing
National Worker supports `EDGE_ROUTES` with weighted arrays:

```json
{
  "de-primary": [
    {"url":"https://cf-edge-a.example.workers.dev/stream","weight":100},
    {"url":"https://cf-edge-b.example.workers.dev/stream","weight":100}
  ]
}
```

Selection is round-robin over weighted candidates. Retry is allowed only before a live 2xx edge stream is handed back.

## Tests run in this environment
- `npm test --prefix worker/postchiha_national` — PASS, 11/11
- `npm test --prefix worker/postchiha_edge` — PASS, 10/10

## Tests not run here
Go tests were not run because this container has Go 1.23.2 while the project requires Go 1.26. Run these on the operator WSL/CI host:

```bash
go clean -testcache
go test -v ./internal/config/... ./internal/postchiha/... ./server/postchiha_finalizer/cmd/postchiha-finalizer
go test ./...
go test -tags noxray ./...
```

## Remaining operational risks
- End-to-end deployment smoke is still required with real national Worker, Cloudflare edge Worker, and finalizer service.
- The finalizer reference service defaults to HTTP listen on `:8080`; production should put it behind TLS, private networking, or Cloudflare Tunnel.
- Cloudflare edge uses HTTP(S) fetch to the finalizer reference service. If raw TCP finalizer mode is required later, implement a separate `connect()` transport path.

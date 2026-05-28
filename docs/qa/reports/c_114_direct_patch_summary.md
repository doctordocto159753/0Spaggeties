# C-114 direct patch summary

This patch was applied directly by the CTO reviewer because the active agent was
not available in a strong enough environment.

## Patched items

- C-114-001: national Worker now validates routing-token timestamp and consumes
  replay before DNS/connect.
- C-114-002: national/postchiha dialers now reject late streams when the
  per-attempt timer already fired.
- C-114-003: postchiha is explicitly marked lab/fake-tested only in this release.

## Locally executed validation

```bash
npm test --prefix worker/national_server
```

Result: PASS, 41/41 tests.

## Not executed in this container

The Go suite was not executed because the project requires Go 1.26 and this
container cannot download the toolchain.

Required external validation:

```bash
go clean -testcache
go build ./...
go build -tags noxray ./...
go vet ./...
go test ./...
go test -tags noxray ./...
go test -timeout=10m -count=100 -v ./internal/national/... ./internal/postchiha/... ./internal/gateway/... ./internal/transport/...
CGO_ENABLED=1 go test -race -timeout=20m ./...
bash scripts/qa/fd_leak.sh
bash scripts/qa/resource_baseline.sh
```

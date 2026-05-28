# C-113-002 Shared access reference generator hardening — QA report

## Summary

`generate-client` and share-reality reuse `internal/share.WriteFriendBundles`: per-friend output directories use `SafeDirectory`; destination paths are containment-checked (`filepath.Clean`, `filepath.Rel`); `-force-overwrite` opt-in replaces existing dirs; dirs `0700`, files `0600`; stdout lists label, `SafeDirectory`, and hashes only (no raw UUIDs or configs).

## Files changed

- `internal/share/write_bundles.go` — containment, bundle writer
- `internal/share/write_bundles_test.go` — traversal, collision, overwrite, manifest/client shape
- `cmd/share-reality/main.go` — calls `WriteFriendBundles`
- `server/reality_server/shared_access/generate-client.go` — `-force-overwrite`, shared writer, safe logging

## Tests / checks

Required tests covered in `internal/share` (label traversal under root; `ali/1` vs `ali_1`; existing dir refusal; `-force`; `client.json` / manifest expectations).

Commands run:

- `go clean -testcache`
- `go test -v ./internal/share/... ./cmd/share-reality/...`
- `go test ./...`
- `go run ./server/reality_server/shared_access/generate-client.go` with ephemeral `-profile`/`-friends`/`-out` YAML (smoke; exit 0; bundles emitted under `SafeDirectory`)

## Result

PASS (generator smoke and Go suite on this workstation).

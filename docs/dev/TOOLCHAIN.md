# 0Spaggeties Toolchain Reproducibility

This document defines the exact local setup used to reproduce a green test run on Windows.

## Required Go version

- `go.mod` currently declares `go 1.26`.
- Use Go 1.26.x for baseline reproduction.
- Do not downgrade toolchain unless the full suite passes under the new version.

## GOTOOLCHAIN behavior

Recommended on clean machines:

```powershell
$env:GOTOOLCHAIN = "go1.26.0+auto"
```

or persistently:

```powershell
go env -w GOTOOLCHAIN=go1.26.0+auto
```

`+auto` allows patch-level resolution while pinning the major/minor baseline.

## Network/dependency requirements

- First run requires downloading Go module dependencies from the internet.
- If your environment blocks module downloads, pre-populate module cache (`GOMODCACHE`) first.

## Build tags

- Default tests/builds run without extra build tags.
- Optional diagnostic build tag: `noxray`.
- `noxray` is not production mode for Reality profile.

## Repro commands (Windows PowerShell)

Run from repository root:

```powershell
go version
go env GOTOOLCHAIN
go mod download
go test ./...
```

Additional targeted gates:

```powershell
go test ./tests/integration/...
go test ./tests/security/...
```

## Repro commands (Bash)

```bash
go version
go env GOTOOLCHAIN
go mod download
go test ./...
go test ./tests/integration/...
go test ./tests/security/...
```

## Notes

- Current baseline was validated on Windows with `go test ./...` passing.
- If behavior differs on a clean machine, capture:
  - `go version`
  - `go env`
  - failing package list
  - first failure stack/message

# 0Spaggeties Naming Compatibility Matrix

This document tracks remaining `falafel`/`Falafel` references after the user-facing rename to `0Spaggeties`.

## Internal Go module compatibility

These are intentionally preserved for now:

- `go.mod` module path `falafel`
- Go import paths like `falafel/internal/...`

Reason: repository/module migration is not complete yet; changing module path is a separate compatibility task.

## Wire protocol compatibility

These are intentionally preserved because remote components and tests depend on them:

- Headers: `X-Falafel-Route`, `X-Falafel-Key-ID`, `X-Falafel-Wire`, `Falafel-Routing`, `Falafel-Chain`, `Falafel-Edge-Route`
- HKDF/info labels and metric keys that include `falafel_*`

Reason: renaming wire/header/metric identifiers without coordinated server-side rollout can break interoperability.

## Historical archived docs/artifacts

These may still include `Falafel` as historical naming context:

- `docs/knowladge_base/*`
- legacy architecture/network contract notes
- historical QA logs under `scripts/qa/*.log`

Reason: these are archived references, not active user-facing product branding.

## Must-fix accidental user-facing references

- `cmd/falafel-gui` directory name remains as legacy command path; `cmd/0spaggeties-gui` is added as the preferred user-facing path.

## User-facing naming guard

Use this check in CI/local QA to catch regressions:

```bash
bash scripts/qa/check_user_facing_naming.sh
```

Equivalent direct grep command:

```bash
rg -n "(\\bFalafel\\b|falafel-support|%APPDATA%\\\\Falafel\\\\)" README.md README.fa.md CURRENT_LIMITATIONS.md docs/dev scripts deploy configs --glob "*.md" --glob "*.sh" --glob "*.ps1" --glob "*.yaml" --glob "*.yml"
```

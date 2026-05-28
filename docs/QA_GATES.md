# QA Gates

Release validation must run local tests plus resource gates. These scripts use fake/local environments by default and print `PASS` or `FAIL`.

## Commands

```bash
go test ./...
scripts/qa/race.sh
scripts/qa/soak.sh
scripts/qa/fd_census.sh
scripts/qa/resource_baseline.sh
scripts/qa/release_gate.sh
```

Windows:

```powershell
.\scripts\qa\race.ps1
.\scripts\qa\soak.ps1
.\scripts\qa\resource_baseline.ps1
.\scripts\qa\release_gate.ps1
```

## Pass criteria

- active sessions return to zero
- no goroutine, FD, handle, or heap growth trend
- no zombie listener after failed startup
- no stuck Privacy Core scheduler or cover loop after close
- shutdown completes within the configured grace period

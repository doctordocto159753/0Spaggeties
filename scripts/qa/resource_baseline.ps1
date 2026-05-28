$ErrorActionPreference = "Stop"
Write-Host "0Spaggeties resource baseline gate starting"
go test ./internal/privacycore ./internal/telebridge ./server/cdn_finalizer -count=1
Write-Host "PASS resource baseline gate"

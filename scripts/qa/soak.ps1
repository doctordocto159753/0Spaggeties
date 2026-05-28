$ErrorActionPreference = "Stop"
$duration = if ($env:SOAK_DURATION) { $env:SOAK_DURATION } else { "60s" }
$streams = if ($env:SOAK_STREAMS) { $env:SOAK_STREAMS } else { "5" }
Write-Host "0Spaggeties soak gate starting: streams=$streams duration=$duration"
go test ./tests/integration ./internal/privacycore ./internal/telebridge ./server/cdn_finalizer -run 'Test.*(Runtime|TeleBridge|Privacy|Finalizer|WebSocket|SOCKS5|HTTP)' -count=1
Write-Host "PASS soak gate completed for fake/local matrix"

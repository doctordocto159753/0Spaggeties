# GUI MVP

0Spaggeties includes a minimal local web GUI served by `cmd/0spaggeties-gui`.

## Architecture

- The GUI is a controller/observer only.
- It talks to `internal/gui`, `internal/app`, config validation, observability, and threat posture models.
- It does not implement network protocol logic.
- It binds only to `127.0.0.1` or `localhost`.
- A random local UI token is generated on each launch and required by JSON API requests.
- It does not auto-install certificates and does not auto-change system proxy.

## Run

```powershell
go run ./cmd/0spaggeties-gui -config "$env:APPDATA\0Spaggeties\config.yaml"
```

Options:

- `-addr 127.0.0.1:0`: local UI bind address.
- `-config <path>`: config path; defaults to `%APPDATA%\0Spaggeties\config.yaml` on Windows.
- `-open=true`: open the browser automatically.

## Pages

- Dashboard: runtime state, active profile, listener addresses, Privacy Core, traffic profile, DNS strategy, counters, last error.
- Profile selection: supported profiles, stability labels, beta/incomplete warnings.
- Base listener config: HTTP CONNECT, SOCKS5, auth mode, env-var fields, public bind warnings.
- Profile forms: focused fields for `cdn_finalizer`, TeleBridge, `mhr_bridge`, Postchiha, Reality.
- Threat warnings: backend `ThreatPosture` blocking/high/medium/info warnings.
- Logs/events: sanitized recent events with level filter and copy/clear view controls.

## API

- `GET /api/status`
- `GET /api/config`
- `POST /api/config`
- `POST /api/validate`
- `POST /api/start`
- `POST /api/stop`
- `POST /api/restart`
- `GET /api/events`
- `GET /api/profiles`
- `GET /api/threat-posture`
- `POST /api/diagnostics/run`

## Security posture

Secrets are represented by environment variable names. The UI and API sanitize events and diagnostics and do not expose route tokens, auth keys, raw target metadata, payloads, CA private keys, or raw ECH config lists.

The Start button is disabled when config validation fails or blocking threat warnings exist.

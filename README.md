# 0Spaggeties V0.3

`0Spaggeties` is a Falafel-centered modular transport runtime. It unifies local gateways, profile-specific transports, diagnostics, and a minimal local GUI while preserving the original Falafel runtime contracts: `transport.StreamDialer`, `transport.Pump`, HTTP CONNECT behavior, and profile isolation.

This project is not a claim of invisibility, guaranteed anonymity, or universal DPI bypass. Its security work is implemented as measurable controls: authenticated routing, replay protection, optional encrypted stream framing, endpoint/target DNS separation, active-probing hardening, fingerprint consistency checks, and explicit threat warnings.

## 1. Program Overview

0Spaggeties runs a local proxy gateway and forwards each accepted stream through one selected profile.

Core user flows:

- Run the local runtime from `cmd/relay`.
- Run the minimal localhost web GUI from `cmd/0spaggeties-gui`.
- Run TeleBridge as a standalone relay/client node from `cmd/telebridge-node`.
- Use profile configs under `configs/` as starting points.
- Keep secrets in environment variables, not in YAML.

User-facing identity:

- Product name: `0Spaggeties`
- Runtime logger/service name: `0spaggeties`
- Windows GUI config path: `%APPDATA%\0Spaggeties\config.yaml`
- Support bundle prefix: `0spaggeties-support-...zip`
- Internal Go module path: `falafel`, retained as an internal compatibility artifact.

## 2. Architecture

### Runtime

`internal/app` is the runtime controller. It loads config, validates profile selection, builds the active profile dialer, starts configured gateways, tracks status/events/diagnostics, and exports sanitized support bundles.

Runtime states include:

- `stopped`
- `starting`
- `ready`
- `degraded`
- `stopping`
- `failed`

`Runtime.Start` is readiness-gated: it returns success only after configured listeners have bound and reported readiness. If one listener fails after another has started, the gateway manager cancels and drains peers so no zombie listener remains.

### Gateway Layer

`internal/gateway` provides the local ingress layer:

- HTTP CONNECT listener.
- SOCKS5 listener.
- Both are optional and can run together.
- Both use the same active `transport.StreamDialer`.
- SOCKS5 returns success only after upstream `DialStream` succeeds.
- SOCKS5 UDP ASSOCIATE is rejected; UDP/443 and QUIC are disabled by default.

Gateway code is intentionally profile-neutral. It does not know about mhr, TeleBridge, Postchiha, Reality, or CDN-specific routing.

### Data Plane Contract

The central stream contract is:

```go
type StreamDialer interface {
    DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error)
}
```

Once a stream is established, `transport.Pump` remains the canonical full-duplex copy primitive. Profiles implement or wrap `StreamDialer`; gateways do not embed profile protocol logic.

### Profile Layer

Profiles are isolated behind runtime/factory boundaries:

- `national_server`
- `reality_server`
- `postchiha`
- `mhr_bridge`
- `cdn_finalizer`
- TeleBridge subsystem

Each profile owns its own transport semantics, auth model, policy enforcement, and diagnostics. The GUI is only a controller/observer and does not implement network protocols.

### Observability

Observability is centralized under `internal/observability`:

- Sanitized runtime events.
- Health/status snapshots.
- Metrics without raw targets/tokens/secrets as labels.
- Diagnostics registry.
- Fail-safe support bundle generation.

## 3. Engineering Details and Architectural Innovations

### Privacy Core

Privacy Core is an optional authenticated encrypted stream record layer for compatible stream paths.

Implemented properties:

- Wire version: `pc_v1`.
- AES-256-GCM frame encryption.
- HKDF-SHA256 per-session keys.
- Direction-separated send/receive keys and nonce salts.
- Frame sequence numbers, timestamps, tracking IDs, and replay guard.
- Authenticated `DATA`, `PAD`, `COVER`, `PING`, `PONG`, `CLOSE`, and `RESET` frames.
- Optional bounded jitter scheduler.
- Optional padding and cover traffic.
- Safe close/reset handling and serialized frame writes.

Integrated compatible paths:

- `cdn_finalizer`
- TeleBridge H2/WebSocket carriers

Not integrated into:

- Reality/Xray
- Postchiha envelope internals
- Apps Script `legacy_gas_json`
- `direct_google`

Privacy Core is disabled by default. It reduces avoidable protocol regularity for compatible streams; it does not prove traffic-analysis resistance.

### DNS Control Plane

0Spaggeties separates DNS into three planes:

- Endpoint DNS: resolves 0Spaggeties infrastructure endpoints such as CDN, finalizer, Worker, TeleBridge relay, and diagnostics endpoints.
- Target DNS: defaults to remote resolution; local gateways preserve user target domains and do not resolve them locally by default.
- Diagnostic DNS: explicit, bounded tests only.

DNS features include scoped aliases, pinned hosts, resolver rules, `expect_ips`, `skip_fallback`, endpoint/target domain strategy, and post-resolve private-IP rejection. DoH/DoT are disabled by default, and user target DNS is not locally resolved unless explicitly overridden.

### Signature and Fingerprint Strategy

The fingerprint layer reduces accidental inconsistent signatures:

- TLS verification remains enabled in production.
- ALPN is validated; `h3` is rejected while QUIC is disabled.
- HTTP/2 settings are checked for valid profile combinations.
- WebSocket carrier policy is validated.
- Route tokens are not placed in URLs.
- Target metadata is not sent in plaintext headers by default.
- Default outbound carrier headers do not include product-branded `User-Agent` values.

`chrome_like` is best-effort and not a browser indistinguishability claim. It requires explicit support and must not become a global default.

### ECH-Aware Endpoint Support

ECH support is conditional:

- ECH requires client support and provider/CDN/domain support.
- DNS HTTPS/SVCB records must publish a valid ECHConfigList, or the operator must configure a static ECHConfigList.
- 0Spaggeties can inject ECHConfigList into compatible TLS paths when available.
- 0Spaggeties cannot force ECH if infrastructure does not support it.
- ECH does not enable QUIC or HTTP/3.

On Windows, use endpoint-scoped system discovery when available, an explicit endpoint resolver, or static ECH config. See `docs/ECH_WINDOWS.md`.

### Active-Probing Defense

Unauthenticated stream endpoints use generic responses:

- Missing/invalid token does not reveal protocol internals.
- Wrong path can return generic 404/403 depending config.
- Optional uniform failure timing.
- Per-source invalid-attempt rate limiting.
- Sanitized logs and metrics.
- No pre-auth version banner.

### Endpoint and Key Rotation

Endpoint rotation tracks endpoint health and cooldown state. Auth or policy denial is not treated as endpoint failure. Network timeout can degrade/cool down an endpoint; TLS verification failure is a hard degradation.

Config-level keyrings support active key IDs, open-only old keys, seal/open new keys, expiry windows, and secret material loaded from environment variables. Support bundles expose key IDs only, never raw key material.

### GUI Threat Posture

The GUI backend calculates deterministic threat warnings:

- Blocking: insecure TLS in production, public SOCKS5 without auth, exposed target headers, unsupported mhr mode, local target DNS in secure mode.
- High: Privacy Core disabled, active probing disabled, local DNS allowed, missing key rotation in production.
- Medium/info: shaping disabled, cover disabled, custom traffic profile, ECH provider dependency.

The Start action is blocked when validation or blocking posture warnings fail.

## 4. Quick Start

### Requirements

- Go 1.26.x.
- Network access on first build/test to download modules.
- Environment variables for profile secrets.
- Xray dependencies for `reality_server` unless building diagnostics with `noxray`.

Recommended Windows toolchain:

```powershell
go env -w GOTOOLCHAIN=go1.26.0+auto
go mod download
go test ./...
```

### Run the Local Runtime

```powershell
go run ./cmd/relay -config configs/national_server.yaml
```

The runtime starts configured HTTP CONNECT/SOCKS5 listeners and waits for readiness before reporting success.

### Run the GUI

```powershell
go run ./cmd/0spaggeties-gui
```

The GUI binds to localhost, opens a browser by default, saves to `%APPDATA%\0Spaggeties\config.yaml` on Windows, and does not install certificates or change system proxy settings.

### Run Tests

```powershell
go test ./...
go test ./tests/integration/... ./tests/security/...
```

Release readiness requires additional soak/race/FD/resource gates. See `docs/RELEASE_SECURITY_GATE.md`.

## 5. Global Configuration Guide

A config file has these main sections:

```yaml
active_profile: national_server

runtime:
  readiness_timeout: 10s
  startup_grace: 5s

base:
  listen_host: 127.0.0.1
  listen_port: 10808
  public_bind_allowed: false
  http_connect:
    enabled: true
  socks5:
    enabled: false

privacy_core:
  enabled: false

dns:
  strategy: remote_by_default

profiles:
  national_server: {}
```

Important rules:

- Keep raw secrets out of YAML. Use env-var names such as `FALAFEL_MHR_AUTH_KEY`.
- At least one listener must be enabled.
- Public bind requires explicit `public_bind_allowed: true`.
- Public SOCKS5 without auth is a blocking threat warning.
- Target DNS remains remote by default.
- `privacy_core.required=true` requires both sides to support Privacy Core.
- Compatibility flags that expose target metadata are disabled by default and less private.

## 6. Profile Guides

### 6.1 `national_server`

#### Overview

`national_server` is the legacy Worker-backed stream profile. It keeps the Falafel-style model of local HTTP CONNECT/SOCKS5 gateway → profile dialer → HTTP/2 Worker stream.

#### Deployment Requirements

- One or more Worker/edge endpoints.
- Shared secret stored in an environment variable.
- Optional health URLs.
- Endpoint policy on the remote side; no remote component should be an open proxy.

#### Config

Start from `configs/national_server.yaml`.

Important fields:

- `profiles.national_server.base.secret_env`
- `profiles.national_server.base.workers[].edge_url`
- `profiles.national_server.base.workers[].health_url`
- `advanced.load_balancing.strategy`
- `advanced.transport.force_http2`

#### Step-by-Step Run

```powershell
$env:FALAFEL_NATIONAL_SECRET = "replace-with-secret"
go run ./cmd/relay -config configs/national_server.yaml
```

Configure your browser or app to use the local HTTP CONNECT listener, or enable SOCKS5 in `base.socks5`.

#### Operational Notes

- Use HTTPS Worker endpoints.
- Keep `public_bind_allowed: false` unless you intentionally expose the listener.
- Use health checks and failover for more than one Worker.

### 6.2 `reality_server`

#### Overview

`reality_server` preserves the embedded Xray/Reality lazy-start behavior. 0Spaggeties does not wrap Reality with Privacy Core and does not inject scanner, mhr, or Postchiha behavior into it.

#### Deployment Requirements

- A Reality/Xray server.
- UUID, public key, short ID, SNI, and port.
- Required secrets in environment variables.

#### Config

Start from `configs/reality_server.yaml`.

Important fields:

- `profiles.reality_server.base.server`
- `profiles.reality_server.base.port`
- `profiles.reality_server.base.uuid_env`
- `profiles.reality_server.base.public_key_env`
- `profiles.reality_server.base.short_id_env`
- `profiles.reality_server.base.sni`
- `profiles.reality_server.base.flow`

#### Step-by-Step Run

```powershell
$env:FALAFEL_REALITY_UUID = "uuid"
$env:FALAFEL_REALITY_PUBLIC_KEY = "public-key"
$env:FALAFEL_REALITY_SHORT_ID = "short-id"
go run ./cmd/relay -config configs/reality_server.yaml
```

#### Operational Notes

- Use the real SNI expected by the Reality deployment.
- The `noxray` build tag is diagnostic only, not production.
- Reality DNS remains profile-controlled; global DNS strategy is not forced into Xray.

### 6.3 `postchiha`

#### Overview

`postchiha` preserves the two-layer envelope semantics: an outer edge/national layer and an inner final-target layer. The client must not resolve or expose the inner target on the wrong side.

#### Deployment Requirements

- Postchi/national Worker endpoints.
- Edge Worker endpoints.
- Finalizer components if `finalizer_required` is true.
- Envelope/finalizer secrets through environment variables.

#### Config

Start from `configs/postchiha.yaml`.

Important fields:

- `postchi_secret_env`
- `postchi_workers[]`
- `edge_workers[]`
- `finalizer_required`
- `finalizer_secret_env`
- `edge_route_id`
- `advanced.envelope.outer_ttl`
- `advanced.envelope.inner_ttl`

#### Step-by-Step Run

```powershell
$env:FALAFEL_POSTCHI_SECRET = "replace-with-secret"
$env:FALAFEL_FINALIZER_SECRET = "replace-with-secret"
go run ./cmd/relay -config configs/postchiha.yaml
```

#### Operational Notes

- Do not flatten the two-layer envelope.
- Do not resolve the inner target on the client.
- Treat lab/fake-tested deployment notes separately from production certification.

### 6.4 `mhr_bridge`

#### Overview

`mhr_bridge` preserves the authentic mhr-cfw connection model:

- `google_ip`: TCP dial address for fronted GAS paths.
- `front_domain`: TLS SNI.
- `gas_host`: HTTP Host/Authority for Apps Script.
- `script_ids`: Apps Script deployments.
- SNI pool and script rotation/cooldown.
- Worker-assisted stream path.

Supported stream modes:

- `bootstrap_worker`
- `direct_worker`

Compatibility-only Apps Script mode:

- `legacy_gas_json`: bounded HTTP/HTTPS request/response only; not a transparent stream backend.

Unsupported:

- `direct_google`
- raw TCP over Apps Script
- `raw_tcp_via_gas`
- `full_duplex_gas`
- `stream_over_gas`

#### Deployment Requirements

For `bootstrap_worker`:

- Apps Script deployed from `apps-script/mhr_bridge/`.
- Script Properties:
  - `MHR_AUTH_KEY`
  - `MHR_TICKET_SECRET`
  - optional `MHR_ALLOWED_PORTS`
  - optional legacy request/response caps
- One or more Worker stream endpoints.
- Worker-side verification of `X-MHR-Bootstrap-Ticket`.

For `direct_worker`:

- Worker stream endpoint.
- Worker secret env var.
- Destination policy and replay protection server-side.

#### Config

Start from `configs/mhr_bridge.yaml`.

Important fields:

- `mode`
- `google_ip`
- `front_domain`
- `gas_host`
- `script_ids`
- `auth_key_env`
- `worker_secret_env`
- `worker_endpoints[]`
- `advanced.worker_strategy`
- `advanced.verify_ssl`
- `advanced.legacy_target_headers`

#### Step-by-Step Run: `bootstrap_worker`

```powershell
$env:FALAFEL_MHR_AUTH_KEY = "apps-script-auth-key"
$env:FALAFEL_MHR_WORKER_SECRET = "worker-secret"
go run ./cmd/relay -config configs/mhr_bridge.yaml
```

Deployment steps:

1. Create Apps Script project.
2. Copy `apps-script/mhr_bridge/Code.gs`.
3. Configure Script Properties.
4. Deploy as Web App.
5. Put deployment IDs into `script_ids`.
6. Deploy the Worker stream endpoint.
7. Ensure Worker verifies the HMAC ticket.
8. Run local runtime.

#### Step-by-Step Run: `direct_worker`

Change:

```yaml
profiles:
  mhr_bridge:
    base:
      mode: direct_worker
```

Set `worker_secret_env` and `worker_endpoints`, then run `cmd/relay`.

#### Operational Notes

- Never merge `google_ip`, `front_domain`, and `gas_host`.
- Apps Script does not carry raw TCP streams.
- `legacy_gas_json` is useful only for bounded HTTP/HTTPS request/response compatibility tooling.
- `advanced.legacy_target_headers: true` is less private and disabled by default.

### 6.5 `cdn_finalizer`

#### Overview

`cdn_finalizer` is an independent stream profile, not an mhr variant. The client sends an authenticated sealed route token to a finalizer/relay endpoint; the server verifies auth, replay, destination policy, and then dials the target.

#### Deployment Requirements

- One or more CDN/front/finalizer endpoints.
- Finalizer server binary from `server/cdn_finalizer`.
- Shared secret or config-level keyring through env vars.
- Destination policy on the finalizer.
- Optional Privacy Core support on both sides.

#### Config

Start from `configs/cdn_finalizer.yaml`.

Important fields:

- `secret_env`
- `finalizer_id`
- `endpoints[].dial_addr`
- `endpoints[].tls_server_name`
- `endpoints[].http_authority`
- `endpoints[].stream_path`
- `advanced.auth.key_id`
- `advanced.policy.allowed_ports`
- `advanced.compat.expose_target_headers`

#### Step-by-Step Run

Client:

```powershell
$env:FALAFEL_CDN_FINALIZER_SECRET = "replace-with-secret"
go run ./cmd/relay -config configs/cdn_finalizer.yaml
```

Server:

```powershell
go run ./server/cdn_finalizer/cmd/cdn-finalizer -config <server-config.yaml>
```

#### Operational Notes

- Target host/port are sealed in route metadata by default.
- Do not enable `expose_target_headers` except for explicit legacy interop.
- Public health is generic; admin health must be protected.
- Privacy Core is optional and disabled by default.

### 6.6 TeleBridge

#### Overview

TeleBridge is an independent opaque stream transport subsystem. It does not decode MTProto, does not become a Telegram client, and does not emulate Web Telegram. It forwards opaque streams through authenticated relay carriers.

Carriers:

- `h2_post`
- WebSocket fallback

Roles:

- `relay`
- `client`
- `hybrid` for development/testing only

#### Deployment Requirements

- TeleBridge relay endpoint.
- Auth secret/keyring env vars.
- Client-side local SOCKS5 listener for `role=client`.
- Relay-side destination policy.
- Optional Privacy Core on both client and relay.

#### Config

Example configs live under `deploy/telebridge/`.

Important fields:

- `role`
- client SOCKS5 host/port/auth.
- relay listen address.
- H2 endpoints.
- WebSocket fallback endpoints.
- auth key env/keyring.
- Privacy Core config.
- endpoint rotation settings.

#### Step-by-Step Run

Relay:

```powershell
go run ./cmd/telebridge-node -config deploy/telebridge/config.relay.example.yaml -role relay
```

Client:

```powershell
go run ./cmd/telebridge-node -config deploy/telebridge/config.client.example.yaml -role client
```

Then point a local application at the configured client SOCKS5 listener.

#### Operational Notes

- Route token is required before relay egress.
- Tokens and target metadata are not placed in URLs.
- WebSocket fallback rotates on network failure, not auth/policy denial.
- Privacy Core negotiation mismatch is rejected before target dial.

## 7. Important Operational Notes

- Keep secrets in env vars or secure storage handles.
- Do not bind gateways publicly unless you understand the exposure.
- Do not run public SOCKS5 without auth.
- Do not enable plaintext target metadata compatibility flags in production.
- Do not enable `verify_ssl: false`; production validation rejects it for mhr.
- Do not claim ECH unless provider/CDN/domain support is verified.
- Do not enable QUIC or h3; QUIC is not implemented in this build.
- Run release gates before security/privacy maturity claims.
- Use `CURRENT_LIMITATIONS.md` as the authoritative status file.

## 8. Repository Map

- `cmd/relay`: CLI runtime entry.
- `cmd/0spaggeties-gui`: local web GUI.
- `cmd/telebridge-node`: standalone TeleBridge node.
- `cmd/share-reality`: Reality sharing helper.
- `internal/app`: runtime/controller.
- `internal/gateway`: HTTP CONNECT and SOCKS5.
- `internal/transport`: stream contracts and pump.
- `internal/privacycore`: optional encrypted stream record layer.
- `internal/dnsstrategy`: DNS control plane.
- `internal/fingerprint`: TLS/ALPN/HTTP2/header/WebSocket policy.
- `internal/ech`: ECH config discovery/static loading/TLS injection helpers.
- `internal/{national,reality,postchiha,mhrbridge,cdnfinalizer,telebridge}`: profile implementations.
- `server/cdn_finalizer`: standalone finalizer server.
- `apps-script/mhr_bridge`: Apps Script artifact for mhr compatibility.
- `tests/integration`: cross-module integration tests.
- `tests/security`: security-focused tests.

## 9. Documentation Index

- `CURRENT_LIMITATIONS.md`
- `docs/dev/TOOLCHAIN.md`
- `docs/RUNTIME_READINESS.md`
- `docs/GUI_MVP.md`
- `docs/PRIVACY_CORE.md`
- `docs/TRAFFIC_PROFILES.md`
- `docs/DNS_STRATEGY.md`
- `docs/SIGNATURE_FINGERPRINT_STRATEGY.md`
- `docs/ECH_GUIDE.md`
- `docs/ECH_IMPLEMENTATION.md`
- `docs/ECH_WINDOWS.md`
- `docs/ACTIVE_PROBING_DEFENSE.md`
- `docs/REPLAY_BACKENDS.md`
- `docs/TELEBRIDGE_WEBSOCKET.md`
- `docs/mhr_bridge/BOOTSTRAP_TICKET_SPEC.md`
- `docs/mhr_bridge/LEGACY_GAS_JSON.md`
- `docs/mhr_bridge/RAW_TCP_LIMITATION.md`
- `docs/SECURE_ALIGNMENT.md`
- `docs/THREAT_MODEL.md`
- `docs/RELEASE_SECURITY_GATE.md`

## 10. Current Limitations

- Apps Script cannot carry raw TCP.
- `legacy_gas_json` is request/response only.
- `direct_google` is not operational.
- ECH is provider/CDN/domain dependent.
- QUIC is not implemented.
- Adaptive shaping is opt-in and bounded; it is not adaptive evasion.
- Production readiness requires operator-run soak/race/FD/resource gates.
- 0Spaggeties reduces avoidable leakage and inconsistent signatures; it does not guarantee invisibility, anonymity, or complete DPI resistance.

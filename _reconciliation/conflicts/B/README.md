# Falafel v1

Falafel is a local-first laptop proxy with three supported runtime
profiles:

- `national_server` — private, Worker-relayed laptop profile that selects
  Workers through a Go-side `WorkerPool` (failover / round-robin /
  weighted / health-aware) and opens an HTTP/2 stream to the chosen Worker.
- `reality_server` — embedded Xray-core REALITY profile. The only profile
  that may be shared with friends. Friends use standard V2Ray/Xray clients
  with per-friend configs produced by `cmd/share-reality`.
- `postchiha` — private multi-hop/lab profile (national postchi worker → edge
  worker → finalizer). Laptop-side dialer, envelopes, replay checks and fake
  integration tests are present, but the server-side worker/finalizer artefacts
  in this release are reference artefacts, not a certified production chain.
  Do not present `postchiha` as production-ready until executable server-side
  components and end-to-end deployment tests are added.

The `local` and `foreign_server` profiles are no longer supported and
are rejected at config-validation time with an actionable message.

## Repository layout

| Path                              | Purpose                                    |
| --------------------------------- | ------------------------------------------ |
| `cmd/relay/`                      | Main laptop runner                         |
| `cmd/share-reality/`              | Per-friend REALITY config generator        |
| `internal/config/`                | Typed config + base/advanced + defaults    |
| `internal/secrets/`               | Secret wrapper + env loader + redaction    |
| `internal/logging/`               | Structured logger with key/value redaction |
| `internal/transport/`             | `StreamDialer` interface + full-duplex pump |
| `internal/gateway/`               | Inbound HTTP CONNECT gateway               |
| `internal/worker/`                | `WorkerPool` with strategies and scoring   |
| `internal/xray/`                  | Xray-core JSON builder + engine wrapper    |
| `internal/reality/`               | `reality_server` dialer                    |
| `internal/national/`              | `national_server` dialer                   |
| `internal/postchiha/`             | Postchiha envelopes, replay cache, dialer  |
| `internal/share/`                 | Library that powers `cmd/share-reality`    |
| `configs/`                        | Canonical YAML per profile                 |
| `worker/national_server/`         | Cloudflare Worker artefacts                |
| `worker/postchiha_national/`      | National postchi worker artefacts          |
| `worker/postchiha_edge/`          | Edge worker artefacts                      |
| `server/reality_server/`          | REALITY VPS artefacts                      |
| `server/reality_server/shared_access/` | Per-friend bundles (gitignored)       |
| `server/postchiha_finalizer/`     | Foreign VPS finalizer artefacts            |

## Engineering principles

- Secrets are never stored in YAML or source code. Every secret field
  carries an environment-variable name; the raw value is loaded once at
  startup via `internal/secrets`.
- Defaults live in `internal/config/defaults.go`. No other package may
  hardcode equivalents.
- The gateway only depends on `transport.StreamDialer`. All
  profile-specific machinery (Workers, Xray, envelopes) lives behind
  that interface.
- Active streams are full-duplex with half-close support; there is no
  short absolute timeout that would kill long-lived tunnels. Retries are
  bounded to the pre-stream phase.
- The `noxray` build tag exists only for diagnostics. Production REALITY
  always builds with embedded Xray.

## Running

```
# 1. Set the environment variables referenced by your YAML config.
export FALAFEL_NATIONAL_SECRET=...    # for national_server
export FALAFEL_REALITY_UUID=...       # for reality_server
export FALAFEL_REALITY_PUBLIC_KEY=...
export FALAFEL_REALITY_SHORT_ID=...
export FALAFEL_POSTCHI_SECRET=...     # for postchiha lab/fake-tested profile
export FALAFEL_FINALIZER_SECRET=...

# 2. Build.
go build -o falafel ./cmd/relay

# 3. Run with the profile you want.
./falafel -config configs/national_server.yaml
./falafel -config configs/reality_server.yaml
./falafel -config configs/postchiha.yaml  # lab/fake-tested only in this release
```

## Issuing REALITY configs to friends

```
go build -o share-reality ./cmd/share-reality

cat > friends.yaml <<EOF
server:
  server: reality.example.com
  port: 443
  sni: www.microsoft.com
  public_key: YOUR_PUBLIC_KEY_BASE64
  short_id: YOUR_SHORT_ID
  flow: xtls-rprx-vision
  fingerprint: chrome
friends:
  - label: alice
  - label: bob
EOF

./share-reality -input friends.yaml -output server/reality_server/shared_access/
```

The generator never reads or writes the REALITY private key. It writes
one directory per friend with `client.json`, `vless.uri`,
`server-patch.json`, and a hash-only `manifest.json`.

## Testing

```
go test ./...
```

Recommended Chapter 13 test modes:

```
# unit + package-local tests
go test ./... -short

# integration (fake local endpoints)
go test ./tests/integration/...

# security gates
go test ./tests/security/...

# full local gate
go test ./...
```

The default test flow remains hermetic: no real Apps Script, Cloudflare
Worker, CDN, Telegram, or Xray services are required for the above commands.

# reality_server network contract

`reality_server` is the only shareable Falafel profile. It uses embedded Xray-core for local laptop execution and standard Xray/V2Ray-compatible REALITY configs for friends.

## Topologies

Local Falafel:

```text
local application
  -> Falafel local gateway
  -> embedded Xray-core outbound
  -> REALITY VPS
  -> final destination
```

Friend access:

```text
friend's V2Ray/Xray client
  -> REALITY VPS
  -> final destination
```

Friends never connect to the developer laptop. They do not use `national_server` or `postchiha`.

## Endpoint identity (audit — differs from HTTP Worker profiles)

The approved REALITY path is **VLESS over TCP** with **XTLS-Vision** and **REALITY** (`security: reality`). There is **no** HTTP `Host` header and **no** HTTP/2 `:authority` in this outbound shape. Identity roles are **not** the same as `national_server` / `postchiha` HTTP hops; see `docs/network/endpoint_identity_separation_contract.md` for the full split.

Mapping from **Falafel base config** to **Xray outbound** (laptop and shared friend clients must preserve this separation):

| Falafel field | Xray role | Must map only to |
| --- | --- | --- |
| `base.server` | TCP dial destination | Outbound `vnext.address` |
| `base.port` | TCP port | Outbound `vnext.port` |
| `base.sni` | TLS ServerName / REALITY serverName | `streamSettings.realitySettings.serverName` |

Rules:

1. `base.server` sets **only** `vnext.address`. It is the REALITY VPS address (hostname or IP), not the user’s browsing target.
2. `base.port` sets **only** `vnext.port`.
3. `base.sni` sets **only** `realitySettings.serverName` (REALITY SNI / serverName). It must **not** be copied from user destination or `final_target`.
4. **`final_target`** is the user-requested destination inside the proxy flow **after** the tunnel is up. It must **never** be written into `vnext.address`, `vnext.port`, or `realitySettings.serverName` in Falafel, in embedded Xray JSON, or in shared-access outputs.
5. Production TLS must not use `InsecureSkipVerify` to merge or bypass address vs SNI semantics.

Shared-access generated configs (`client.json`, VLESS URI, subscription fragments) must keep the same mapping: dial address/port vs REALITY `serverName`, with per-friend UUID and keys only in approved outbound fields.

**`privateKey` / REALITY server private key material must never appear** in laptop client JSON, friend bundles, VLESS URIs, QR text, or subscription lines—**only** public key (and standard client fields) where required by REALITY.

## Laptop-side embedded Xray behavior

Production builds use embedded Xray-core. The `noxray` build tag is diagnostic-only and must not be treated as a production transport.

Falafel responsibilities:

- load `base.server`, `base.port`, and `base.sni` as **separate** inputs to the Xray builder (never derive one from another or from user destinations)
- load UUID, public key, short ID, and related sensitive fields from env-backed secret references
- build a standards-compatible Xray outbound config
- hand local gateway streams to Xray without Falafel envelopes
- surface Xray startup and dial errors with redaction
- stop Xray cleanly during Falafel shutdown

Falafel must not:

- run a scanner
- run a tester
- probe CIDR ranges
- call `BestIP()`
- substitute a hidden endpoint
- implement Go-side load balancing for REALITY
- add Falafel routing tokens or postchiha envelopes

Base mode uses exactly one configured endpoint.

### Embedded config smoke (critical readiness)

A **runtime smoke** step (operator-defined: local smoke job or CI gate) must verify that the **embedded Xray** path can **start** successfully using a production-equivalent generated client config shape (same field mapping as live, with test secrets/endpoints). This proves wiring and validity of the builder; it does not replace VPS or path-quality monitoring.

## VPS-side Xray behavior

The VPS runs a normal Xray REALITY inbound compatible with standard clients.

Server requirements:

- protocol: VLESS over TCP with REALITY security unless intentionally changed in an approved template
- per-user client UUIDs
- server private key remains only on the VPS/operator secret store
- public key and short ID may appear in client configs as required by REALITY
- destination and SNI settings are explicit in the server artifact
- access logs must not contain raw UUIDs, generated import links, or private keys
- revocation is per user by removing or disabling that user's client entry

The server must not require Falafel custom code for friends.

## Compatibility matrix

| Client | Supported | Notes |
| --- | --- | --- |
| Falafel laptop app | yes | uses embedded Xray-core |
| Xray-core client | yes | standard generated JSON |
| V2Ray-compatible clients with REALITY/VLESS support | yes | importability must be tested per target client class |
| Mobile Xray/V2Ray apps | yes, when they support REALITY | generated configs only |
| Raw Falafel custom envelope clients | no | not part of this profile |
| national_server clients | no | separate private profile |
| postchiha clients | no | separate private profile |

## Friend sharing scope

Friend sharing exists only in `reality_server`.

Rules:

- each friend receives separate credentials
- UUIDs are unique per friend and **must** be validated (format and uniqueness) at generation time
- generated client JSON and VLESS URI are secret outputs
- generated configs are delivered out of band
- local manifests store hashes, not raw UUIDs, unless an explicit encrypted store is introduced
- revoke must affect only the intended friend
- the laptop must not become a public relay or shared hub

### Shared-access cohort (~30 friends — operational)

For cohorts on the order of **~30 trusted friends**, operators and tooling **must**:

- Use **collision-safe** friend **labels** (normalize or reject ambiguous labels per generator rules; document convention).
- Enforce **per-user revoke** without affecting other users’ UUID rows.
- **Never silently overwrite** an existing on-disk friend bundle: regeneration for the same label must **fail** or require an explicit operator action (documented), so audit trails and manifests stay consistent.
- Produce **unique UUIDs** per friend in every `client.json` and derived export; duplicate detection is mandatory.

`national_server` and `postchiha` **must not** be shared with this cohort; friends use **standard** Xray/V2Ray REALITY configs only.

See `docs/network/critical_30_user_readiness_contract.md` for the consolidated readiness table.

## Credential lifecycle

1. Operator defines server metadata and friend labels.
2. Generator creates or accepts a unique UUID per friend.
3. Generator writes client config, VLESS URI, server-side patch, QR-ready text where supported, and hash-only manifest.
4. Operator applies server-side patch to Xray config.
5. Friend imports generated config into a compatible client.
6. Rotation creates a new UUID and patch for that friend.
7. Revocation removes or disables only that friend's UUID on the server.

The generator must reject duplicate UUIDs and must not log generated credentials.

## Xray balancer advanced mode

Advanced mode may use Xray's own balancer only when:

- `advanced.enabled` is true
- `xray_balancer.enabled` is true
- every endpoint is explicitly configured
- no endpoint is discovered, scanned, or substituted
- behavior remains expressible as standard Xray config

Falafel still must not implement its own REALITY endpoint selection.

## Server artifact expectations

`server/reality_server/` contains operator-side templates:

- `xray-server.example.json`
- `env.example`
- optional scripts or docs that do not embed secrets

`server/reality_server/shared_access/` contains generated per-friend bundles and must remain gitignored for real outputs.

## Failure modes

- `endpoint_identity_config_invalid`: outbound JSON would mix user destination into `vnext` or `realitySettings.serverName`, or omit required separation between `base.server`, `base.port`, and `base.sni`.
- `xray_start_failed`: embedded Xray could not start.
- `xray_embedded_smoke_failed`: smoke/start check failed for production-equivalent embedded config (critical readiness).
- `xray_config_invalid`: generated Xray JSON is invalid.
- `reality_handshake_failed`: Xray reports REALITY/VLESS setup failure.
- `endpoint_unreachable`: configured endpoint cannot be reached.
- `credential_revoked`: server rejects a removed or disabled UUID.
- `friend_config_invalid`: generated client config fails schema/import validation.
- `friend_label_collision`: non-unique or disallowed label for collision-safe policy.
- `friend_bundle_overwrite_refused` / `friend_bundle_exists`: generator refuses to clobber existing output without explicit override.
- `server_private_key_in_client_output`: **release blocker** — raw server `privateKey` leaked into client or friend artifacts.

All errors must redact UUIDs, short IDs, public-key-plus-endpoint combinations, generated links, and private keys.

## Non-goals

- No scanner, tester, CIDR probing, BestIP, backup IP, or hidden endpoint discovery.
- No Falafel custom envelopes.
- No postchiha chain.
- No friend access through the laptop.
- No custom mobile app in this roadmap.
- No reusing `base.server` or `base.sni` as HTTP `:authority` / `Host` — they are out of scope for this REALITY profile.
- No collapsing VPS dial address and REALITY `serverName` into a single undocumented config field.

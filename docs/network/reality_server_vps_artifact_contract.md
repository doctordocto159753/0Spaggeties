# reality_server VPS artifact contract

This contract defines the required server-side artifacts for the REALITY VPS and shared-access generator.

## Artifact directory

Required path:

```text
server/reality_server/
```

Required files:

- `xray-server.example.json`: standards-compatible Xray REALITY server template
- `env.example`: names of required environment variables, no values
- README or operator guide explaining deployment and revocation

Generated friend bundles belong under:

```text
server/reality_server/shared_access/
```

Real generated bundles must not be committed.

## Xray server template requirements

The template must include:

- VLESS inbound
- REALITY security settings
- explicit listen address and port
- per-client UUID list
- server private key placeholder, not a real key
- short ID placeholder
- destination/SNI settings
- logging configuration with safe defaults

The template must not include:

- real private key
- real friend UUID
- generated import URI
- operator-only secret values
- scanner or tester settings
- Falafel envelope settings

## Environment variables

`env.example` declares names only. Expected variables include:

- `FALAFEL_REALITY_PRIVATE_KEY`
- `FALAFEL_REALITY_SHORT_ID`
- optional server listen and log variables if scripts consume them

Client-side Falafel config references:

- `FALAFEL_REALITY_UUID`
- `FALAFEL_REALITY_PUBLIC_KEY`
- `FALAFEL_REALITY_SHORT_ID`

Private key values must never appear in generated client output.

## Shared-access generator requirements

The generator must accept:

- server hostname or IP
- port
- SNI/serverName
- public key
- short ID
- flow, default `xtls-rprx-vision`
- fingerprint, default `chrome`
- optional spiderX
- friend label
- UUID, generated if absent

The generator must output per friend:

- `client.json`
- `vless.uri` where supported
- QR-ready text where supported
- optional subscription entry
- `server-patch.json`
- revoke instructions
- local manifest with hashes only

Required manifest fields:

- `Label`
- `UUIDHash`
- `CreatedAt`
- `RevokedAt`
- `ConfigHash`

The manifest must not store raw UUIDs unless an encrypted storage feature is explicitly added.

## Per-friend client list

Every friend maps to exactly one active client UUID unless rotation is in progress. Duplicate UUIDs are invalid. Duplicate labels should be rejected or require explicit overwrite mode.

Adding a friend must add only that friend's client entry to the server patch. Revoking a friend must remove or disable only that friend's entry.

## Rotation and revoke procedure

Rotation:

1. Generate a new UUID for the friend.
2. Produce a new client config and server patch.
3. Apply the server patch.
4. Mark the previous UUID hash as revoked in the manifest.

Revoke:

1. Locate friend by label and UUID hash.
2. Produce a server patch removing or disabling that UUID.
3. Apply and reload Xray.
4. Mark `RevokedAt`.
5. Do not alter other friend entries.

## Healthcheck guidance

The server artifact may include operator guidance for checking:

- Xray process is running
- configured port is listening
- config validates with Xray tooling
- logs do not expose secrets

Healthchecks must not print client UUIDs, private keys, or generated import links.

## Test expectations

Tests must prove:

- Xray JSON template parses after placeholders are filled by test values
- generated client JSON is valid JSON
- generated VLESS URI includes the required public fields
- private key never appears in client output
- duplicate UUID prevention works
- revoke patch touches only the intended user
- generated manifest stores hashes instead of raw UUIDs

## Non-goals

- VPS provisioning is outside Falafel.
- Certificate/key rotation automation is outside v1 unless separately approved.
- REALITY endpoint discovery is forbidden.
- Friends do not receive Falafel custom configs.

# Key Rotation

0Spaggeties uses key IDs and key usage rules for route-token key rotation.

- Active key seals new tokens.
- Old keys may be configured for `open` only.
- Expired keys are rejected.
- Unknown key IDs are rejected.
- Operators must not rotate secrets by replacing environment variable material under the same key ID.
- Support bundles expose key IDs only, never raw key material.

The existing `internal/auth` keyring provides old-open/new-seal behavior. Privacy Core P1 keeps a single active key ID in runtime integrations; multi-key Privacy Core receive-side keyrings are a future compatibility extension.

## Product wiring status

- TeleBridge `auth.active_key_id` plus `auth.keys[]` is loaded from environment variables and used by the client and relay auth codecs.
- `cdn_finalizer` `auth.active_key_id` plus `auth.keys[]` is loaded from environment variables and used by client and server auth codecs.
- Legacy single-key `key_id`/`key_env` config remains supported for migration.
- Support bundles must show key IDs only and redact/drop key environment variable names and material.

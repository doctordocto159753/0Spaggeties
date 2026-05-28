# Active Probing Defense

`cdn_finalizer` and TeleBridge relay now apply generic unauthenticated failure behavior.

Implemented controls:

- missing token returns a generic response
- invalid token returns a generic response
- wrong path can return a generic response
- unauthenticated failures do not expose protocol version strings
- invalid attempts are rate-limited per source
- logs and metrics must count auth failures without token, payload, or target labels
- `active_probe_defense.enabled: false` is now honored explicitly for test or controlled deployments; production configs should leave it enabled.

These controls reduce active probing signal. They do not make endpoints indistinguishable from arbitrary web infrastructure.

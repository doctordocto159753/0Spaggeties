# ECH Diagnostics

Diagnostics:

- `ech.check-domain`
- `ech.check-dns-https-svcb`
- `ech.show-effective-config`
- `ech.check-provider-support`
- `ech.test-tls-config`
- `ech.test-connection`
- `ech.check-profile-support`

Output may include endpoint domain, profile, enabled/required state, discovery method, support status, reason, fallback behavior, and operator warnings.

Output must not include raw ECHConfigList values, raw DNS record values, route tokens, secrets, or user target hostnames.

Common statuses:

- `supported`: an ECHConfigList was found or statically configured.
- `fallback_without_ech`: ECH is enabled but unavailable and fallback is allowed.
- `blocked_required_unsupported`: ECH is required but endpoint support was not verified.
- `disabled`: ECH is disabled.

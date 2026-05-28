# Config Defaults

Defaults are applied centrally in `internal/config.ApplyDefaults`.

Rules:

- Explicit false must not be silently converted to true for security-sensitive opt-outs.
- If a protection is mandatory in production, validation must reject the disabled value with a clear error.
- Effective config is the runtime input; GUI posture and diagnostics must reflect effective values.

Recent cleanup:

- Runtime readiness defaults are `readiness_timeout: 10s` and `startup_grace: 5s`.
- ECH static config can be explicitly disabled with `ech.discovery.allow_static_config: false`.
- mhr `legacy_gas_json` defaults apply only to bounded request/response compatibility, not transparent gateway streaming.

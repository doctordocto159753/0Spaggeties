# Effective Config Values

0Spaggeties distinguishes raw user config from effective runtime config.

Effective values are produced after:

1. strict YAML decoding,
2. default application,
3. validation,
4. profile-specific normalization.

Security-sensitive examples:

- `active_probe_defense.enabled=false` must be explicit and is not silently overridden.
- `privacy_core.timing.bypass_control_frames=false` remains false when explicitly configured.
- `ech.discovery.allow_static_config=false` blocks static ECH config rather than being reset to true.
- `mhr_bridge.advanced.verify_ssl=false` is rejected in production config.

Support bundles and GUI APIs must expose sanitized effective posture, not raw secrets or unsafe caller-provided sanitized files.

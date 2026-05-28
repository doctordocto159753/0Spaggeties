# Privacy Core Traffic Profiles

Traffic profiles are workload-aware shaping presets. They are not impersonation claims.

## Profiles

- `low_latency`: minimal shaping for interactive apps; no default per-frame 30–70ms jitter.
- `browsing`: moderate bounded padding and low jitter for bursty browsing-like workloads.
- `telegram_like`: conservative idle-tolerant shaping; no aggressive padding.
- `bulk`: block-size-oriented padding and no per-frame jitter for downloads/uploads.
- `ai_chat`: small-to-medium frame coalescing and low jitter for streaming text.
- `custom`: operator-controlled shaping with validation and GUI warnings.

## Tradeoffs

- Padding increases bandwidth.
- Jitter increases latency.
- Cover traffic increases overhead and must remain bounded.
- Disabled Privacy Core means traffic profiles have no effect.

## Override mode

`traffic_profile_mode` controls how presets interact with explicit user settings:

- `preset_with_overrides` is the default. The preset supplies safe numeric bounds, but explicit user enable/disable choices for timing, padding, and cover are preserved where compatible.
- `preset` is strict. The preset may force compatible shaping fields and the GUI reports a warning that profile settings override user choices.
- `custom` is required for `traffic_profile: custom` and must include explicit valid shaping fields.

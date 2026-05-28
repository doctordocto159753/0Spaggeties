# Adaptive Shaping

Adaptive shaping is an optional controller on top of Privacy Core traffic profiles. It is disabled by default.

## Rules

- No behavior changes when disabled.
- Bounds are always enforced.
- Congestion can reduce cover probability.
- Low-latency traffic never receives aggressive cover or padding.
- The controller is deterministic for stable inputs and stops on context cancellation.
- Decisions are logged only as safe summaries.

## Config

```yaml
privacy_core:
  adaptive_shaping:
    enabled: false
    min_update_interval: 5s
    max_jitter: 100ms
    max_padding_overhead: 0.20
    reduce_cover_on_congestion: true
    preserve_low_latency: true
    max_cover_probability: 0.05
```

This is not adaptive evasion and does not claim traffic-analysis resistance. It only adjusts already-bounded jitter, padding, cover, and coalescing decisions.

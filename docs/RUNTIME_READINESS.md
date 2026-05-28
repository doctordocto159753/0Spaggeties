# Runtime Readiness

0Spaggeties runtime startup is readiness-gated.

- `starting`: config loaded, dialer built, and services launching.
- `ready`: required listeners have successfully bound and reported readiness.
- `failed`: startup failed or a critical service exited.
- `stopping`/`stopped`: shutdown is in progress or completed.

`internal/app.Runtime.Start` waits for all configured gateway listeners to bind before returning success. If one listener fails after another has started, the gateway manager cancels and drains peers before `Start` returns an error.

Config:

```yaml
runtime:
  readiness_timeout: 10s
  startup_grace: 5s
```

The GUI and CLI should treat a successful `Start` return as listener-ready, not merely goroutine-started.

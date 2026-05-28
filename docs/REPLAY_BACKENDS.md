# Replay Backends

0Spaggeties uses replay protection for route tokens and Privacy Core frame/session checks. Single-process memory replay is sufficient for local/dev and single-node deployments, but multi-finalizer or multi-relay deployments need a shared backend.

## Backends

- `memory`: default, concurrency-safe, process-local, TTL-based.
- `redis`: shared backend interface and fail-closed configuration surface; production deployments should use this once a Redis client adapter is configured.
- `noop_dev_only`: development-only and rejected outside dev mode.

## Config

```yaml
replay:
  backend: memory
  namespace: 0spaggeties
  fail_closed: true
  ttl: 2m
  redis:
    addr: ""
    db: 0
    key_prefix: "0s:replay:"
    username_env: ""
    password_env: ""
    tls: false
```

Namespaces must include profile, purpose, audience/finalizer ID, key ID, and token/frame type. Logs and metrics use hashed replay identifiers and never include raw tokens or tracking IDs.

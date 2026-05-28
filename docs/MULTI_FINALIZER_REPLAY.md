# Multi-Finalizer Replay

Multi-node deployments must share replay state across finalizers/relays that accept the same audience and key IDs. Without shared state, a token rejected by one node can still be accepted by another node.

## Current P2 behavior

- `cdn_finalizer` and TeleBridge can receive a shared replay backend through config/runtime wiring.
- In-memory replay remains the default for single-node deployments.
- Redis config is fail-closed by default; the concrete production Redis adapter is an operator integration point.
- Privacy Core still keeps per-stream frame replay locally; distributed frame replay should be enabled only for deployments that intentionally share Privacy Core sessions across nodes.

## Release expectation

Production multi-node deployments must document the backend used, namespace format, fail-closed behavior, and TTL. `noop_dev_only` is never acceptable for production.

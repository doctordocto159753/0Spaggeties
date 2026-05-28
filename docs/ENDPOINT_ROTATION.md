# Endpoint Rotation

P1 adds a generic endpoint rotation foundation and keeps profile-local behavior.

## States

- `unknown`
- `healthy`
- `degraded`
- `cooldown`
- `unhealthy`
- `retired`

## Classification

- Network timeout: temporary degradation.
- TLS verification failure: hard degradation.
- HTTP 429 or quota: cooldown.
- Auth failure: config/security error, not endpoint flakiness.
- Policy denial: user/config error, not endpoint flakiness.
- Replay rejection: security metric, not endpoint health failure.

Endpoint rotation must not happen mid-stream. A selected endpoint is sticky for a session; new sessions may select another endpoint.

## Product wiring status

- TeleBridge `h2_post` endpoint selection uses the health-aware provider backed by the generic endpoint pool.
- TeleBridge WebSocket fallback also uses the health-aware provider when multiple fallback endpoints are configured.
- Auth and policy failures are classified as non-endpoint-health failures and do not cause cooldown.
- `cdn_finalizer` keeps its existing profile-local endpoint pool in P1.1; the generic `internal/endpoint` pool remains the shared model for future convergence.

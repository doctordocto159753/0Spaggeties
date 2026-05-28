# postchiha artifact contract

This contract defines required artifacts for the postchiha chain. Falafel is not a deployment manager; these artifacts are templates and test fixtures for operators and developers.

## worker/postchiha_national/

Purpose:

- first hop after the laptop
- validates only the outer envelope
- forwards to the selected edge

Required files:

- `README.md`
- worker implementation template
- env example with names only
- deployment manifest example if the platform requires one
- tests or documented test commands

Required config fields:

- `FALAFEL_POSTCHI_SECRET` or equivalent env var name
- replay cache TTL
- replay cache size
- allowed clock skew
- upstream edge URL allowlist when supported
- health endpoint path

Healthcheck:

- `GET /health`
- returns HTTP 200 when the Worker can accept new streams
- must not validate secrets in the response
- cache disabled

Logging:

- allowed: `chain_id`, `trace_id`, Worker name, edge hint, envelope version, error class, bytes in/out
- forbidden: target host, target port, raw inner payload, raw secret, MAC, authorization header

Test expectations:

- valid outer envelope accepted
- stale, future, duplicate, malformed, unsupported, and bad-MAC envelopes rejected
- inner payload remains opaque
- edge substitution is impossible

Non-goals:

- no target dialing
- no inner decryption
- no endpoint discovery

## worker/postchiha_edge/

Purpose:

- second hop in the chain
- forwards from national Worker to finalizer
- enforces platform capability metadata

Required files:

- `README.md`
- edge implementation template
- env example with names only
- platform deployment examples for supported platforms
- capability fixture examples

Required config fields:

- edge name
- platform
- finalizer URL or finalizer route name
- capability metadata
- optional outer validation key reference
- health endpoint path

Healthcheck:

- `GET /health`
- returns availability and optional degraded status
- must not expose finalizer secret or inner metadata

Logging:

- allowed: `chain_id`, `trace_id`, edge name, platform, role, finalizer route, capability decision, bytes in/out
- forbidden: target host, target port in finalizer mode, raw inner payload, raw secrets

Test expectations:

- stateful stream rejected when `allow_stateful_tunnel` is false
- short-duration platforms are not selected for stateful tunnels by default
- finalizer forwarding preserves streaming behavior
- direct-edge mode is unavailable unless advanced mode and policy enforcement are enabled

Non-goals:

- no default direct destination dialing
- no finalizer discovery
- no stateful periodic reconnect hacks

## server/postchiha_finalizer/

Purpose:

- final hop on foreign VPS
- decrypts inner payload
- enforces destination policy
- dials final destination

Required files:

- `README.md`
- finalizer server implementation or template
- `env.example`
- `policy.example.json`
- service unit or run example where applicable
- tests or documented test commands

Required config fields:

- `FALAFEL_FINALIZER_SECRET` or equivalent env var name
- destination policy path
- replay cache TTL
- replay cache size
- allowed clock skew
- listen address and port
- health endpoint path

Healthcheck:

- `GET /health`
- validates process readiness
- must not decrypt sample payloads or expose secrets

Logging:

- allowed: `chain_id`, `trace_id`, finalizer name, policy result class, port class, bytes in/out, error class
- restricted: target host and IP may appear only in explicitly enabled debug logs with redaction policy approval
- forbidden: raw inner payload, raw secret, UUIDs, generated configs, MACs

Test expectations:

- valid inner payload decrypts and dials a local test destination
- destination policy blocks private, loopback, link-local, metadata, multicast, and denied ports
- DNS rebinding defense works
- inner replay rejection works
- half-close and backpressure are preserved

Non-goals:

- no friend access
- no Worker selection
- no public config generation

## Shared artifact rules

All postchiha artifacts:

- store env var names, not secret values
- must be runnable in hermetic tests without real domains
- must expose health endpoints that do not leak secrets
- must use structured logs with redaction
- must not contain scanners, testers, CIDR probing, or hidden endpoint substitution
- must document platform limits honestly

## Directory ownership

Required directories:

- `worker/postchiha_national/`
- `worker/postchiha_edge/`
- `server/postchiha_finalizer/`

Developers may add files inside these directories, but must not move the canonical artifact locations without updating this contract and README references.

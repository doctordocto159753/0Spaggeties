# Traceability and observability contract

This contract defines safe tracing, metrics, logging, error classes, and redaction rules for all profiles.

## Identifiers

`trace_id`:

- generated per inbound stream at the local gateway
- propagated to all downstream components where possible
- safe to log
- not derived from secrets or target metadata

`chain_id`:

- generated per selected multi-hop path
- required for postchiha
- optional for single-hop profiles
- safe to log

`stream_id`:

- local process identifier for one stream
- safe to log
- must not encode target host, port, UUID, or secret material

`tracking_id`:

- envelope or routing metadata identifier
- may be logged only as a redacted or hashed value unless classified safe by the envelope implementation

## Endpoint identity in observability

For `national_server` and HTTP/TLS `postchiha` hops, logs and metrics may correlate streams to endpoints **without** leaking secrets or conflating roles:

- Prefer stable **hashes** (or salted hashes in diagnostic-only mode) for `dial_addr`, `tls_server_name`, and `http_authority` when values are sensitive or operator-identifying.
- `stream_path` may be logged as a literal path when it is not secret (e.g. `/stream`).
- Never log `final_target`, user hostnames from the gateway, decrypted routing tokens, or inner payloads at intermediate-hop log levels.
- Never log a single merged "effective domain" that hides whether a field was dial vs SNI vs authority.

For `reality_server`, observability must **not** invent HTTP Host/:authority fields. Prefer:

- `reality_vnext_address_hash` for the TCP dial address
- `reality_server_name_hash` for `realitySettings.serverName` / `base.sni`
- never log user destination as either of the above

## Required stream events

Implementations should emit structured events for:

- gateway accepted stream
- profile selected
- candidate selected
- upstream attempt started
- stream established
- half-close received
- stream completed
- stream failed
- health probe result
- state change
- replay rejected
- destination policy denied

## Safe metrics

Allowed metrics:

- active streams
- total streams
- stream duration
- bytes in
- bytes out
- setup latency
- per-hop latency
- health probe latency
- retry count before establishment
- error class count
- replay rejection count
- policy denial count
- connection limit rejections

Forbidden metric labels:

- raw target host
- raw target IP
- raw UUID
- raw short ID
- raw public/private keys
- raw tokens
- generated import links
- envelope MACs
- authorization headers

If destination-level analysis is required, use a stable salted hash only in an explicitly enabled diagnostic mode.

## Per-hop latency

For `national_server`, measure:

- gateway accept to Worker attempt start
- Worker setup latency
- time to stream establishment
- full stream duration

For `reality_server`, measure:

- gateway accept to Xray handoff
- Xray startup readiness
- stream duration when available without exposing Xray internals unsafely

For `postchiha`, measure:

- gateway to national Worker setup
- national Worker to edge setup
- edge to finalizer setup
- finalizer policy decision latency
- finalizer dial latency
- total time to stream establishment
- full stream duration

Latency values must remain useful when a hop fails before establishment.

## Error class taxonomy

General:

- `config_invalid`
- `endpoint_identity_config_invalid`
- `secret_missing`
- `secret_invalid`
- `bind_denied`
- `connection_limit_exceeded`
- `stream_setup_timeout`
- `idle_timeout`
- `mid_stream_reset`
- `shutdown_cancelled`
- `tls_handshake_failed`
- `tls_certificate_verification_failed`

Worker pool:

- `worker_unreachable`
- `worker_rejected`
- `worker_unhealthy`
- `all_workers_unavailable`
- `health_probe_failed`

Reality:

- `endpoint_identity_config_invalid`
- `xray_start_failed`
- `xray_config_invalid`
- `reality_handshake_failed`
- `endpoint_unreachable`
- `credential_revoked`
- `friend_config_invalid`

Postchiha:

- `endpoint_identity_config_invalid`
- `postchi_worker_unavailable`
- `edge_unavailable`
- `edge_capability_mismatch`
- `finalizer_unavailable`
- `outer_replay_rejected`
- `inner_replay_rejected`
- `outer_envelope_invalid`
- `inner_payload_invalid`
- `destination_policy_denied`
- `all_paths_unavailable`

Policy and DNS:

- `dns_resolution_failed`
- `dns_rebinding_denied`
- `ip_range_denied`
- `port_denied`
- `policy_parse_failed`

Unknown errors must be wrapped into `internal_error` with a safe message.

## Redaction requirements

Always redact:

- REALITY UUIDs
- REALITY private keys
- REALITY public keys when combined with endpoint metadata
- short IDs
- edge secrets
- postchi secrets
- finalizer secrets
- SOCKS credentials
- routing tokens
- replay tokens
- envelope MACs
- authorization headers
- friend config outputs
- generated import links
- QR-ready text

Redaction must apply to logs, errors, panic recovery, test output, CLI output, and QA reports.

## Logging fields by profile

Common fields:

- `event`
- `profile`
- `trace_id`
- `stream_id`
- `duration_ms`
- `bytes_in`
- `bytes_out`
- `error_class`

`national_server` adds:

- `worker_name`
- `worker_state_at_selection`
- `strategy`
- `attempt`
- `hop`: `laptop_to_worker` when useful
- `dial_addr_hash` (or redacted class)
- `tls_server_name_hash`
- `http_authority_hash`
- `stream_path`

`reality_server` adds:

- `xray_mode`
- `reality_vnext_address_hash` when diagnostics require endpoint grouping (maps to `vnext.address` / `base.server`)
- `reality_server_name_hash` for REALITY `serverName` grouping (maps to `realitySettings.serverName` / `base.sni`)
- `friend_label_hash` only for generator/audit events

`postchiha` adds:

- `chain_id`
- `postchi_worker_name`
- `edge_name`
- `edge_platform`
- `edge_role`
- `finalizer_name`
- `envelope_version`
- `policy_result`
- optional per-leg: `national_leg_dial_addr_hash`, `national_leg_tls_server_name_hash`, `national_leg_http_authority_hash`
- optional per-leg: `edge_leg_*`, `edge_to_finalizer_leg_*` using the same naming pattern when multiple hops log in one event

## QA verification

QA must verify:

- every documented failure maps to an error class
- `national_server` and HTTP/TLS `postchiha` logs expose **separate** structured fields (or hashes) for dial vs SNI vs HTTP authority, not a single merged domain that hides roles
- logs for success and failure contain trace IDs
- postchiha hops preserve `chain_id`
- secret-like fixtures are redacted in logs and errors
- generated friend configs never appear in logs
- metrics do not use forbidden labels
- mid-stream failures are observable but do not trigger retry logs

## Non-goals

- Observability must not become endpoint discovery.
- Logs must not become an audit trail of user destinations by default.
- Metrics must not expose secrets through labels.

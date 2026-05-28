# Critical ~30-user readiness contract

Falafel **v1.1.2** operational readiness for roughly **30 concurrent trusted users** (friends on REALITY only, plus private operator use of `national_server` / `postchiha`). This is a **CTO critical-readiness** bar: safe scaling of identity, policy, and observability without weakening privacy or sharing boundaries.

**Hard rules (unchanged):**

- Friend sharing **only** on `reality_server`.
- **No** sharing `national_server` or `postchiha` with friends.
- **No** raw `privateKey` (or server REALITY private key material) in **any** client or friend-facing output.
- **No** weakening of finalizer / inner-payload privacy: `final_target` stays inner-only for postchiha in normal mode; Workers do not log decrypted targets.

## Requirements table

| ID | Requirement | Primary owner |
| --- | --- | --- |
| R-30-001 | Worker runtimes for HTTP/TLS profiles enforce `ALLOWED_PORTS`, bounded replay (`MAX_REPLAY_ENTRIES`, `REPLAY_WINDOW_MS`), max session (`MAX_SESSION_DURATION_MS`), blocked destination classes, no decrypted-target logging, streaming without full body buffer, `GET /health` => 200. | Ops + Worker template |
| R-30-002 | `national_server` laptop → Worker uses **HTTP/2** for production streaming unless a **documented** deployment exception proves HTTP/1.1 safe; TLS ALPN negotiation is **testable**. | Network + QA |
| R-30-003 | Endpoint identity separation (`dial_addr`, `tls_server_name`, `http_authority`, …) remains **mandatory** per `endpoint_identity_separation_contract.md`. | Network + Dev |
| R-30-004 | Worker destination/policy enforcement is **part** of the national-server profile contract, not optional prose. | Network + Ops |
| R-30-005 | Postchiha national/edge Workers **inherit** Worker hardening; **no** final-target resolution on national/edge except **direct-edge** advanced mode; direct-edge applies **same** destination policy intent as finalizer. | Network + Ops |
| R-30-006 | Shared-access (~30 friends): **collision-safe** friend labels, strict **UUID** validation, **per-user** revoke, **no silent overwrite** of existing friend bundles on disk. | Go tooling + Ops |
| R-30-007 | Each friend receives a **unique** UUID in generated configs; generator rejects duplicates. | Go tooling + QA |
| R-30-008 | **Xray smoke:** embedded (laptop) REALITY config from the same shape as production **starts** Xray successfully in a defined smoke step (operator or CI as agreed)—proves config wiring, not live VPS quality. | QA + Ops |
| R-30-009 | No raw server private key in client JSON, VLESS URI, QR text, or subscription entries. | Go tooling + QA |

## Impacted profiles

| Profile | Impact |
| --- | --- |
| `national_server` | HTTP/2 + ALPN testability; Worker hardening + policy required; health and streaming bounds. |
| `postchiha` | National + edge Workers inherit hardening; resolution/policy rules for direct-edge; inner-only final target. |
| `reality_server` | ~30-friend shared-access discipline; unique UUIDs; no privateKey in outputs; Xray smoke for embedded config. |

## Operational dependencies

- **Environment:** Workers deployed with required env vars (`ALLOWED_PORTS`, `MAX_REPLAY_ENTRIES`, `REPLAY_WINDOW_MS`, `MAX_SESSION_DURATION_MS`, plus existing secrets).
- **TLS certificates** aligned with `tls_server_name` and HTTP routing authority where split.
- **Operator runbook:** revoke procedure per friend; label uniqueness convention; backup of `shared_access` manifest (hash-only storage as designed).
- **Capacity:** ~30 REALITY users implies VPS inbound limits, UUID list size, and monitoring—not defined numerically here but must be sized by ops.

## Acceptance criteria

1. `docs/network/worker_runtime_hardening_contract.md` is referenced from national and postchiha contracts.
2. National contract states HTTP/2 production default and ALPN testability.
3. Postchiha contracts state Worker hardening inheritance, no intermediate resolution except documented direct-edge, and finalizer-equivalent policy for direct-edge.
4. Reality contract states shared-access rules for multi-friend cohort and embedded Xray smoke expectation.
5. No document suggests friends use `national_server` or `postchiha`.

## Non-goals

- Product marketing SLAs or guaranteed bandwidth.
- Automated multi-tenant billing.
- Mobile app.
- Relaxing destination policy to “allow everything” for convenience.

## Failure modes

| Mode | Meaning |
| --- | --- |
| `worker_policy_denied` | Worker rejected port, IP class, or hostname policy. |
| `worker_replay_rejected` | Replay window or cache bound violated. |
| `worker_session_limit` | `MAX_SESSION_DURATION_MS` or platform limit force-closed session. |
| `friend_label_collision` | Generator or operator input has non-unique label where collision-safe policy applies. |
| `friend_uuid_duplicate` | Duplicate UUID in input or generation. |
| `bundle_overwrite_refused` | Generator refuses to overwrite existing friend bundle without explicit flag (if ever added). |
| `xray_embedded_start_failed` | Smoke/build proves embedded config does not start Xray. |
| `private_key_in_client_output` | Catastrophic generator bug—release blocker. |

## QA mapping

| Contract / topic | QA plan anchor (examples) |
| --- | --- |
| Worker env and policy | Extend Q-003 (national pool), Q-008–Q-011 (postchiha) with hardening env fixtures |
| HTTP/2 / ALPN | New or extend transport integration cases for national dialer |
| Shared-access ~30 users | Q-014 (shared-access), uniqueness and no-overwrite |
| Xray embedded smoke | Q-005 / Q-006 smoke step for embedded start |
| No privateKey in output | Q-007, Q-014 |
| Privacy (no target log on Workers) | Q-007, Q-009, traceability contract |

Exact test case IDs are maintained under `docs/qa/`; this table is the **network ↔ QA** trace for v1.1.2 readiness.

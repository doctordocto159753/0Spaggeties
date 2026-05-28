# C-113-005 Worker DNS rebinding / SSRF defense — QA report

## Summary

National Worker (`worker/national_server`) resolves hostname targets via Cloudflare DNS-over-HTTPS (`https://cloudflare-dns.com/dns-query`). All returned A/AAAA addresses are validated; mixing public and forbidden/private/link-local/multicast space fails closed. `cloudflare:sockets` `connect` uses the chosen validated IP literal, not the original hostname token. Literal IPv4/IPv6 are classified without DNS. Optional `ALLOWED_TARGET_DOMAINS` (CSV; `*.suffix` supported) restricts hostnames beyond IP safety.

## Resolver / policy design

- **Module**: `worker/national_server/target_resolve.mjs`
- **Entry**: `resolveAuthorizedConnectHost(host, env, { fetchDns })`
- **`national_handler.mjs`**: resolves before replay consumption; `resolveConnectHost`/`fetchDns` injectable for tests

## DNS rebinding

Hostnames never connect blindly: DOH resolves, every answer validated, connection host is deterministic sorted public IPv4 or IPv6.

## Scope / gaps

- `worker/postchiha_national` and `worker/postchiha_edge` remain documentation-only stubs in-repo; enforcement is documented for operators mirroring national Worker policy.
- **Go alignment**: `postchiha.advanced.direct_edge.worker_destination_policy_acknowledged: true` is required when `direct_edge.enabled` (certifies Workers enforce destination policy).

## Files changed

- `worker/national_server/target_resolve.mjs`, `target_resolve.test.mjs`
- `worker/national_server/national_handler.mjs`, `package.json`, `env.example`
- `internal/config/config.go`, `validation.go`, `config_test.go`

## Tests

- `npm install` (no new deps; none required)
- `npm test` in `worker/national_server` — **PASS** (34 tests including policy cases for literals, DNS fail/nx/no-answer, mixed RR, allowlist, public-only success)

## Runtime limitations

- Relies on remote DOH at build-time Cloudflare endpoint; if `fetch` is unavailable or DOH blocked, hostname targets fail closed.
- `ALLOWED_TARGET_CIDRS` not implemented (optional future; default remains strict IP validation only).

## Remaining risks

Operator misconfiguration (empty allowlist with overly broad expectations), DNS cache poisoning at resolver (mitigated by using Cloudflare DOH as configured), and rare IPv6 classification edge cases in `ipv6TextForbidden` heuristics.

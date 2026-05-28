# Endpoint identity separation contract

This document is normative for Falafel v1.1.1+. A single domain-like string must not silently stand in for TCP dial target, TLS ServerName (SNI), and HTTP `:authority` / `Host`. See profile sections for mapping.

Friend sharing remains only on `reality_server`. No new profiles are introduced. Finalizer privacy boundaries are unchanged: in normal postchiha mode only the finalizer may see `final_target`.

## Terminology table

| Term | Definition |
| --- | --- |
| `dial_addr` | TCP destination used to open the socket: `hostname:port` or `ip:port`. Resolved for connect only; not interchangeable with SNI or HTTP authority. |
| `tls_server_name` | TLS ClientHello Server Name Indication (SNI) and the name used for server certificate verification (unless a distinct verify hook is explicitly documented). |
| `http_authority` | Value sent as HTTP/1.1 `Host` and HTTP/2 `:authority` for Worker/edge routing. |
| `stream_path` | HTTP path for stream establishment (e.g. `/stream`). Must not be overloaded with host identity. |
| `health_url` | Full URL for health probes (scheme, authority, path). Not inferred from a single “domain” constant. |
| `final_target` | User-requested destination (host/port or equivalent). **Only** inside the encrypted routing token or postchiha inner payload. Must never appear as `dial_addr`, `tls_server_name`, `http_authority`, or in REALITY `vnext.address` / `serverName`. |

## Profile-by-profile mapping

### national_server (laptop → Worker)

Each Worker pool entry is config-driven with at minimum:

- `dial_addr`
- `tls_server_name`
- `http_authority`
- `stream_path`
- `health_url`

Falafel constructs the streaming request as: connect to `dial_addr`, perform TLS with SNI/verify name `tls_server_name`, send request to `https://` (implicit from transport) with `:authority` (and `Host`) = `http_authority` and path = `stream_path`. Health checks use `health_url` exactly.

Defaults may set `tls_server_name == http_authority`, but the fields remain distinct in schema and code paths.

### postchiha

Applied per HTTP/TLS hop:

| Hop | Client | Dial / TLS / HTTP |
| --- | --- | --- |
| Laptop → national postchi Worker | Falafel | `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, `health_url` on each postchi Worker entry |
| National → edge Worker | National postchi Worker | Same separation on national’s upstream config: `dial_addr`, `tls_server_name`, `http_authority`, `stream_path` (and national’s upstream `health_url` if used) |
| Edge → finalizer | Edge Worker | Same separation for edge → finalizer when that leg uses HTTP/TLS |

Visibility (unchanged from privacy model):

- National postchi Worker: **outer envelope only**; no `final_target`.
- Edge Worker: **outer metadata only** in default/finalizer mode; no inner decryption. If **direct-edge** advanced mode is explicitly enabled and documented, the edge may receive policy-approved dial metadata without breaking the “no inner payload” rule for normal mode.
- Finalizer (normal mode): **only** component that decrypts inner payload and sees `final_target`.

### reality_server (audit / config mapping)

Model differs: there is **no** HTTP `Host` / `:authority` in the approved VLESS-TCP-XTLS-Vision-REALITY profile.

| Config field | Maps only to |
| --- | --- |
| `base.server` | Xray outbound `vnext.address` (TCP dial host or IP) |
| `base.port` | Xray outbound `vnext.port` |
| `base.sni` | `streamSettings.realitySettings.serverName` (TLS SNI / REALITY serverName) |

`final_target` is the user’s destination carried inside the Xray proxy stream after the REALITY tunnel is established; it must **not** be copied into `vnext.address` or `serverName`.

Shared-access generated client configs must preserve the same separation: address/port vs REALITY `serverName`, never user destination in those fields.

## Allowed examples

**national_server / postchiha (conceptual):**

```yaml
dial_addr: "198.51.100.10:443"
tls_server_name: "edge.worker.example"
http_authority: "edge.worker.example"
stream_path: "/stream"
health_url: "https://edge.worker.example/health"
```

TLS verifies the cert for `edge.worker.example` while the TCP connection targets an IP.

**Different authority (explicit only):**

```yaml
dial_addr: "203.0.113.5:8443"
tls_server_name: "cert.name.example"
http_authority: "route.worker.example"
stream_path: "/stream"
health_url: "https://route.worker.example/health"
```

Requires documentation that the operator intentionally split cert name from routing authority.

**reality_server:**

```yaml
server: "203.0.113.50"
port: 443
sni: "www.microsoft.com"
```

Xray dials `203.0.113.50:443` with REALITY `serverName` = `www.microsoft.com`. User’s browsing target is never `server` or `sni`.

## Forbidden examples

- **cfDomain-style single field** driving dial, SNI, and Host without separate config keys.
- Setting `tls_server_name` or `http_authority` from `final_target`, user hostname, or decrypted routing metadata.
- Production `InsecureSkipVerify` to paper over dial vs SNI mismatch.
- Using `final_target` as REALITY `vnext.address` or `serverName` in laptop or shared-access configs.

## Testable acceptance criteria

1. Config validation rejects Worker/postchi hop entries missing any of `dial_addr`, `tls_server_name`, `http_authority`, `stream_path`, or `health_url` (or rejects use of legacy-only `edge_url` without resolving to explicit fields).
2. With `dial_addr` set to a literal IP, TLS handshake uses `tls_server_name` for SNI and certificate verification in production builds.
3. Packet/trace tests or unit tests assert HTTP/2 `:authority` equals configured `http_authority`, not `dial_addr` when they differ.
4. `final_target` never appears in TLS or HTTP client headers for national/postchi hops in code paths covered by tests.
5. REALITY builder tests: `base.server` / `base.port` / `base.sni` map only to `vnext` and `realitySettings.serverName`; fixtures with a user destination do not populate those keys.
6. Shared-access output tests: generated JSON has correct field separation; no user destination in address/serverName fields.

## Non-goals

- Defining Cloudflare-specific APIs or mandatory edge vendors.
- Automatic discovery of `dial_addr` from DNS without explicit config.
- Relaxing finalizer-only visibility of `final_target` in normal postchiha mode.

## Migration notes (legacy `cfDomain`-style config)

Operators may have used one hostname for:

- Worker public hostname,
- TLS cert name,
- and HTTP routing.

**Migration:**

1. Split the legacy name into explicit fields: usually `dial_addr` = that hostname with port (or a fixed IP if routing requires it), `tls_server_name` = certificate CN/SAN used by clients, `http_authority` = the name the Worker expects on `:authority` / `Host`.
2. Set `stream_path` to the real stream path (no default magic hostname).
3. Set `health_url` to a full URL; do not rely on concatenating a single domain + `/health` unless that URL is explicitly configured.
4. Remove any code or config that derives all three from one `cfDomain` or `edge_url` without parsing into the fields above.
5. `edge_url`, if retained as a shorthand for operators, must expand **only** into the explicit fields during load and must not be the sole runtime representation.

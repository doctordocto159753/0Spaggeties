# ECH Implementation

0Spaggeties can configure Go client TLS with `tls.Config.EncryptedClientHelloConfigList` for compatible infrastructure endpoints.

## Implemented

- Static operator-provided `ECHConfigList` through `ech.static.ech_config_list_base64`.
- DNS HTTPS/SVCB discovery plumbing for endpoint-scope domains.
- TTL cache for discovered ECH config lists.
- TLS config injection for fingerprint-aware TeleBridge H2 and WebSocket carriers.
- TLS config injection for `cdn_finalizer` endpoint HTTP clients.
- `require` and `fallback_without_ech` policy enforcement before outbound dialing when config is unavailable.
- ECH rejection classification for Go `tls.ECHRejectionError`.

## Not implemented

- QUIC and HTTP/3 remain disabled.
- ECH is not applied to Reality/Xray, legacy Apps Script paths, or user target domains.
- 0Spaggeties does not fake ECH and does not disable TLS verification.

ECH protects parts of the TLS ClientHello only when the endpoint provider/CDN/domain supports ECH and publishes a valid config.

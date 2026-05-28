# TLS Fingerprint Policy

P1 keeps stdlib TLS as the baseline and validates profile-local TLS choices.

- TLS verification is enabled by default.
- `allow_insecure_tls=true` is rejected in production validation.
- `chrome_like` requires an explicit uTLS adapter; without that adapter it fails clearly.
- Profile-controlled SNI is preserved. `mhr_bridge` must keep `google_ip` as dial address, `front_domain` as TLS SNI, and `gas_host` as HTTP Host/Authority.
- `cdn_finalizer` preserves separated `dial_addr`, `tls_server_name`, and `http_authority`.
- TLS ServerName must never overwrite HTTP Host/Authority.

ECH is deferred to P2 and depends on provider, CDN, and domain support.

# ECH on Windows

ECH DNS HTTPS/SVCB discovery is endpoint-scoped and never runs for user target domains.

On Windows, portable system HTTPS/SVCB resolver discovery may not be available in this build. Operators should use one of:

- `ech.discovery.resolver.mode: explicit` with an endpoint DNS resolver address.
- `ech.discovery.method: static` with `ech.static.ech_config_list_base64`.
- ECH disabled with explicit fallback warning.

Example:

```yaml
ech:
  enabled: true
  discovery:
    method: dns_https_svcb
    resolver:
      mode: explicit
      address: "1.1.1.1:53"
      network: udp
      timeout: 5s
```

ECH still requires provider/CDN/domain support and valid DNS HTTPS/SVCB ECH records.

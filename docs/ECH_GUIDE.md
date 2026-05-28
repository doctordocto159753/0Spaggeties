# ECH Guide

ECH support in 0Spaggeties is posture, diagnostics, and deployment guidance. It is not a local-only switch.

## Requirements

- The endpoint provider, CDN, or domain control panel must support ECH.
- DNS HTTPS/SVCB records must publish usable ECH configuration where the provider requires it.
- TLS verification stays enabled; 0Spaggeties does not disable verification to simulate ECH.
- If the provider/CDN/domain does not support ECH, 0Spaggeties cannot force real ECH.

## Config

```yaml
ech:
  enabled: false
  require: false
  mode: provider_supported
  verify_dns_config: true
  fallback_without_ech: true
  diagnostics:
    check_https_svcb: true
    check_provider_support: true
```

`require=true` means the connection must fail if diagnostics report unsupported ECH. `fallback_without_ech=true` allows a warning and normal TLS fallback.

## Diagnostics

- `ech.check-domain`
- `ech.check-dns-https-svcb`
- `ech.check-provider-support`
- `ech.check-effective-posture`

ECH can reduce ClientHello/SNI metadata exposure only on compatible infrastructure. It does not replace Privacy Core, DNS Control Plane, route-token auth, replay protection, destination policy, or active-probing defense.

# ECH Operator Guide

Before setting `ech.require=true`:

1. Enable ECH in the provider, CDN, or domain control panel where available.
2. Verify DNS HTTPS/SVCB records publish an `ech` parameter.
3. Run `ech.check-domain` or `ech.check-dns-https-svcb`.
4. Confirm the endpoint profile uses the intended SNI and HTTP Host/Authority.
5. Keep TLS verification enabled.

If the provider does not support ECH, leave `ech.require=false`. With `fallback_without_ech=true`, 0Spaggeties can continue without ECH and will warn that fallback occurred.

On Windows, configure an explicit endpoint resolver or static ECHConfigList if system HTTPS/SVCB resolver discovery is unavailable. See `docs/ECH_WINDOWS.md`.

ECH does not hide endpoint IP addresses, packet sizes, timings, route-token authentication behavior, or active-probing surface.

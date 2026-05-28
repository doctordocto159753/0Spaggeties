# ECH Provider Setup

ECH requires provider-side support.

## CDN/domain checklist

- Enable ECH in the CDN/domain/provider control panel if the provider offers it.
- Confirm HTTPS/SVCB records contain an `ech` parameter.
- Confirm the endpoint SNI matches the ECH-capable public name.
- Keep the HTTP Host/Authority value profile-controlled; do not merge it with user targets.
- Do not enable QUIC or h3 as part of ECH setup in this build.

If the provider does not publish a valid ECHConfigList, 0Spaggeties cannot force real ECH. Use fallback with a warning or choose an ECH-capable endpoint.

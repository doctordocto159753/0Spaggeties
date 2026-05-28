# ECH Limitations

- ECH is provider/CDN/domain dependent and requires operator-side control-panel support.
- DNS HTTPS/SVCB ECH records must be correct where required.
- 0Spaggeties does not fake ECH and does not claim ECH works on every provider.
- `require=true` is safe only after diagnostics confirm endpoint support.
- ECH does not make traffic invisible and does not hide packet sizes, timing, endpoint IPs, or authenticated stream behavior.
- ECH is not a replacement for Privacy Core, DNS remote target resolution, route-token auth, replay protection, or active-probing defense.

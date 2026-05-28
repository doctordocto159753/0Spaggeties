# DNS Strategy

`0Spaggeties` implements a scoped DNS control plane inspired by V2Ray/Xray ideas: hosts, pinned IPs, resolver rules, `expect_ips`, `skip_fallback`, and domain strategy.

## Planes

- Endpoint DNS resolves only `0Spaggeties` infrastructure endpoints such as CDN/finalizer, TeleBridge relay, Worker, and diagnostics endpoints.
- Target DNS defaults to remote resolution. The gateway preserves user target domains and does not locally resolve them by default.
- Diagnostic DNS is explicit, bounded, and used only for actions such as endpoint checks and mhr separation diagnostics.

## Defaults

- Target DNS: remote by default.
- DoH/DoT: disabled by default.
- UDP/443 and QUIC: disabled/rejected by default.
- Sniffing: not enabled by default.
- IPv4-only preference unless explicitly configured otherwise.

This strategy reduces local DNS leaks and local resolver dependency. It does not guarantee full invisibility in environments with strict FQDN/IP/port allowlists or continuous traffic monitoring.


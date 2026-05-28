# DNS Leak Policy

Default policy blocks local resolution of user targets on the client.

Implemented controls:

- Endpoint and target DNS scopes are separate.
- Host aliases and pins are scoped and do not silently rewrite user targets.
- Target DNS defaults to remote resolution for stream profiles.
- Post-resolve policy rejects private, loopback, link-local, and multicast addresses where configured.
- Raw target hosts are not valid metric labels.

Operators can opt into local target resolution only by changing explicit config. That weakens the default privacy posture and must be treated as a deployment decision.


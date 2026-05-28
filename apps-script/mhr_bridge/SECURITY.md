# Security Notes

- Store `MHR_AUTH_KEY` and `MHR_TICKET_SECRET` only in Script Properties.
- Do not hardcode secrets in `Code.gs`.
- Do not log auth keys, ticket secrets, raw tickets, or verbose target metadata.
- The ticket TTL is intentionally short. Default: 30 seconds.
- The script rejects private, loopback, link-local, localhost, IPv6 literal, and invalid targets before issuing a ticket.
- `legacy_gas_json` is request/response only and is bounded by method, scheme, body size, response size, target policy, and generic errors.
- `raw_tcp_bootstrap` is delegation only. The script returns a signed descriptor and does not carry raw TCP.
- The script is not a raw TCP relay and is not a full-duplex stream engine.
- Worker-side verification is mandatory before trusting a ticket.

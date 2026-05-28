# mhr_bridge legacy_gas_json

`legacy_gas_json` is a bounded Apps Script HTTP/HTTPS request/response compatibility path.

It is not a transparent stream transport. 0Spaggeties does not route HTTP CONNECT or SOCKS5 raw streams through this mode.

## Contract

The client sends `mode: "legacy_gas_json"` with a `request` object containing method, URL, safe headers, optional `body_base64`, and optional timeout.

The Apps Script performs one `UrlFetchApp.fetch` request and returns status, sanitized headers, base64url body bytes, and a `truncated` flag.

## Limits

- Only `http` and `https` schemes are valid.
- Private, loopback, link-local, localhost, metadata, invalid, and oversized targets are rejected where Apps Script can validate them.
- Request and response body sizes are bounded by Script Properties.
- Hop-by-hop headers are stripped.
- Errors are generic by default.

## Runtime status

The Apps Script artifact and fake GAS test server implement this contract. The main 0Spaggeties gateway still rejects `mode: legacy_gas_json` for transparent TCP because Apps Script cannot carry arbitrary full-duplex streams.

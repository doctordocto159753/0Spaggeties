# postchiha_national worker

National postchi workers are the first hop in the postchiha chain. They
**only** validate the outer envelope; the inner payload (which contains
the final target) is opaque to them.

## Responsibilities

- Accept a POST request whose body starts with a length-prefixed
  OuterEnvelope (see `internal/postchiha/envelope.go` for the format).
- Verify the outer AEAD tag using `FALAFEL_POSTCHI_SECRET`.
- Check the timestamp, expiry, and replay cache.
- Read the opaque `Falafel-Edge-Route` header **only** as a handle; do not treat
  it as a URL, host, or port. Map it to downstream edge configuration using
  deployment-side bindings, not values from the laptop.
- Forward the request to the edge endpoint named in `edge_hint`.
- Stream the response back without inspecting the inner ciphertext.

## HTTP headers (laptop → national)

- **Required:** `Falafel-Edge-Route` — opaque route id (must match `edge_route_id` YAML / `OuterEnvelope.edge_route_id` after verify).
- **Forbidden:** **`Falafel-Finalizer`**, **`Finalizer-Host`**, **`Finalizer-IP`**, **`Finalizer-Port`**, **`Finalizer-URL`**, related **`Finalizer-*`** locators, and **`X-Finalizer-*`** (see **`postchi_inbound.mjs`** export **`FORBIDDEN_FINALIZER_LOCATOR_HEADERS`**).

## In-repo reference modules

Composable helpers tests cover; compose into your Worker entrypoint alongside envelope AEAD verification.

| File | Role |
|------|------|
| `postchi_inbound.mjs` | Header guardrail for inbound laptop requests |
| `national_forward.mjs` | Allowlisted national→edge `fetch()` header map (+ tests proving smuggled locators are stripped) |
| `postchi_envelope_surface.mjs` | Lightweight outer JSON sanity checks |

## Forbidden

- Reading the inner payload.
- Logging the target host or port (there is none visible).
- Storing replay cache entries beyond the configured TTL.
- Discovering or substituting edge endpoints. The client picks the edge.

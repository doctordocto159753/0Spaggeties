# postchiha_edge worker

Edge workers are the second hop in the postchiha chain. They forward
upstream from a national postchi worker to the finalizer (or, in
advanced direct-edge mode only, to the final destination).

## Responsibilities

- Accept a POST request whose body starts with a length-prefixed
  OuterEnvelope.
- Forward upstream using opaque `edge_route_id` together with `Falafel-Edge-Route`,
  resolving locators **only** from **`FINALIZER_ROUTES`** (JSON per opaque route id)
  or the fallback trio **`FINALIZER_HOST`** / **`FINALIZER_PORT`** /
  **`FINALIZER_TLS_SERVER_NAME`** — never HTTP-provided locator strings.
- Honor capability metadata: stateful long-lived streams must not run
  on platforms whose `max_stream_duration` is short.

## Forbidden

- Reading the inner ciphertext.
- Logging the target host or port (there is none visible).
- Discovering or substituting finalizers from locator headers supplied by callers.

## Reference modules (`node:test`)

| File | Role |
|------|------|
| `postchi_finalizer_env.mjs` | Resolve **`FINALIZER_*`** bindings into `{ host, port, tlsServerName? }` (+ missing-binding negative tests). |
| `postchi_edge_inbound.mjs` | Reject client **`Finalizer-*`** header steering on edge ingress. |
| `postchi_edge_log.mjs` | SHA256 fingerprints for structured logs (**no raw host** in fingerprints). |
| `postchi_route.mjs` | Re-exports resolver for drop-in helpers. |

See **`env.example`** for **`FINALIZER_ROUTES`** sample JSON.

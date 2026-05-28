# postchiha_finalizer

The finalizer is the foreign VPS that decrypts the inner payload and
opens the actual outbound socket. It is the only postchiha component
that ever sees the destination.

## Responsibilities

- Receive the OuterEnvelope from the edge.
- Decrypt the inner payload using `FALAFEL_FINALIZER_SECRET`.
- Enforce destination policy (allowed ports, no private IPs).
- Open the TCP outbound and stream data in both directions.

## Forbidden

- Logging the target host or port.
- Persisting the inner payload to disk.
- Sharing the finalizer secret with workers, edges, or friends.

## Files

- `env.example` — operator environment variables (names only).
- `policy.example.json` — example destination policy.

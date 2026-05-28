# C-114-001 - national_server routing token timestamp validation

- Owner: CTO direct patch
- Status: PASS at static/Node-test level in this environment

## Root cause

The national Worker decrypted `Falafel-Routing` and checked `tid`, `target_host`
and `target_port`, but did not validate the embedded `ts` timestamp. ReplayGuard
was based on consume time only, so a captured but previously unseen token could be
accepted later after isolate restart/cache loss.

## Fix

Updated `worker/national_server/national_handler.mjs` to require and validate
`meta.ts` before DNS resolution or connect:

- `meta.ts` must be a safe integer Unix seconds timestamp.
- token age must be within `REPLAY_WINDOW_MS`.
- future skew must be within `ALLOWED_CLOCK_SKEW_MS`.
- default `ALLOWED_CLOCK_SKEW_MS` is `10000`.
- replay `tid` is consumed before DNS resolution/connect.
- invalid timestamp/replay/DNS/policy failures return generic `404 Not Found`.

Updated `worker/national_server/env.example` to document
`ALLOWED_CLOCK_SKEW_MS=10000`.

## Tests added

`worker/national_server/national_fetch.test.mjs` now covers:

- valid current `ts` passes.
- missing `ts` rejected before DNS.
- non-integer `ts` rejected before DNS.
- expired `ts` rejected before DNS.
- future `ts` beyond `ALLOWED_CLOCK_SKEW_MS` rejected.
- future `ts` within skew accepted.
- replay duplicate rejected before DNS.
- same token after DNS failure is not reusable.

## Commands run here

```bash
npm test --prefix worker/national_server
```

Result: PASS, 41/41 Node tests.

## Limitations

Go regression was not executed in this environment because the project requires
Go 1.26 and this container cannot fetch the toolchain. Run the full Go suite in
the project CI/WSL environment.

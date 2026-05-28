# TeleBridge Runbook

## Deploy relay

1. Set `TELEBRIDGE_AUTH_KEY` in env or systemd environment file.
2. Use `deploy/telebridge/config.relay.example.yaml` as base config.
3. Start `telebridge-node` in relay role.

## Health check

- `GET /health` on relay listen address.

## Auth failure interpretation

- `401 Unauthorized`: missing/invalid/expired token or key mismatch.

## Replay failure interpretation

- `409 Conflict`: nonce replay detected.

## Policy failure interpretation

- `403 Forbidden`: disallowed destination/port/private/loopback target.

## Key rotation

1. Deploy new key to client and relay env.
2. Update `key_id` in configs.
3. Restart relay then clients.

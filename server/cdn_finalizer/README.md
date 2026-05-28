# cdn_finalizer server

Minimal Chapter 8 MVP finalizer service.

## Run

```bash
export FALAFEL_CDN_FINALIZER_SECRET=change-me
go run ./server/cdn_finalizer/cmd/cdn-finalizer -config ./server/cdn_finalizer/config.example.yaml
```

## Endpoints

- `POST /stream` authenticated stream relay
- `GET /health` safe health payload

The server rejects missing/invalid/replayed tokens and enforces destination policy before egress.

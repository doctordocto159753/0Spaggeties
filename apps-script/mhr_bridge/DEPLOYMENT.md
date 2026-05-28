# Deployment

1. Create a new Google Apps Script project.
2. Copy `Code.gs` into the Apps Script editor.
3. Copy `appsscript.json` through Project Settings → Show manifest file.
4. Set Script Properties:
   - `MHR_AUTH_KEY`
   - `MHR_TICKET_SECRET`
   - optional `MHR_ALLOWED_PORTS`
   - optional `MHR_TICKET_TTL_SECONDS`
   - optional `MHR_LEGACY_ALLOWED_METHODS`
   - optional `MHR_LEGACY_MAX_BODY_BYTES`
   - optional `MHR_LEGACY_MAX_RESPONSE_BYTES`
   - optional `MHR_LEGACY_ALLOWED_SCHEMES`
5. Deploy as Web App:
   - Execute as: deploying user.
   - Who has access: anyone, or the least permissive access that still allows your deployment.
6. Copy the deployment ID from the Web App URL.
7. Put the deployment ID in `configs/mhr_bridge.yaml` under:

```yaml
profiles:
  mhr_bridge:
    base:
      mode: bootstrap_worker
      script_ids:
        - AKfycbx-your-deployment-id
```

For `legacy_gas_json`, use the Apps Script endpoint only from explicit request/response diagnostics or compatibility tooling. Do not configure it as a transparent TCP stream backend.

For `raw_tcp_bootstrap`, the script returns a delegation ticket for `telebridge` or `worker_stream`. It does not carry raw TCP bytes.

Multiple deployment IDs may be listed. 0Spaggeties rotates scripts and cools down scripts after quota/rate errors.

## Troubleshooting

- `403`/`forbidden`: check Script Properties and target policy.
- Empty ticket: ensure `MHR_TICKET_SECRET` is set.
- Quota/rate issues: deploy multiple script IDs and configure cooldowns.
- Worker rejection: ensure the Worker verifies the ticket format in `docs/mhr_bridge/BOOTSTRAP_TICKET_SPEC.md`.

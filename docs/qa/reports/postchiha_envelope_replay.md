# QE-007 - Postchiha envelope replay

- Owner: QA Engineer
- Scope: two-envelope privacy boundary, replay rejection, tamper rejection, expiry/future timestamp rejection.
- Evidence:
  - `scripts/qa/qa-run-20260512-213134.log` (`TestEnvelope_*`)
  - `internal/postchiha/envelope_test.go`

## Result

- Status: PASS
- Outer envelope fields do not expose target metadata.
- Tampered envelopes rejected (`ErrEnvelope` path).
- Replays rejected by cache logic.
- Expired and future-skew envelopes rejected.
- Inner payload cannot be opened with wrong key.

## Blockers

- None observed.

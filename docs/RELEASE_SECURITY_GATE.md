# Release Security Gate

A build must not claim privacy/security maturity unless these gates are complete:

- P0, P1, P1.1, P1.2, and P2 tests pass.
- Privacy Core enabled integration tests pass.
- DNS leak tests pass.
- Active probing tests pass.
- Support bundle redaction tests pass.
- Key rotation tests pass.
- Multi-node replay tests pass or are explicitly documented as not configured.
- Soak/race/FD/resource gates pass or are explicitly marked not run.
- ECH documentation is complete.
- Threat model is complete.
- `apps-script/mhr_bridge` deployment artifact is included when releasing mhr_bridge `bootstrap_worker` support.
- Unsupported privacy/security claims are absent from README, release notes, and support docs.

The release gate scripts report `PASS`, `FAIL`, and `NOT RUN` items. A `NOT RUN` soak/race/FD gate blocks production claims unless release notes state it clearly.

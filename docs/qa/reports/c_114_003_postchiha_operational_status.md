# C-114-003 - postchiha operational status

- Owner: CTO direct patch
- Verdict: PASS_MARKED_LAB_ONLY

## Finding

The laptop-side `postchiha` implementation, envelope model, replay checks and
fake tests exist. However, this release does not include certified executable
server-side deployment components for the full chain:

- `worker/postchiha_national/`
- `worker/postchiha_edge/`
- `server/postchiha_finalizer/`

The current artefacts are reference/README/env artefacts. They are not enough to
claim production-ready end-to-end postchiha deployment.

## Decision applied

This release now documents `postchiha` as a private lab/fake-tested profile, not
a certified production profile.

Updated:

- `README.md`
- `configs/postchiha.yaml`

## Required future work for production postchiha

Before production certification, implement and test executable server-side
components:

1. national postchi Worker
2. edge Worker
3. finalizer service
4. fake and real end-to-end chain tests
5. finalizer destination policy enforcement in the deployed service

## Release impact

This is not a blocker for the approved friend-sharing model because friends use
only `reality_server`. It is a blocker only for any claim that `postchiha` is
production-ready end-to-end.

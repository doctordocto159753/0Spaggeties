# Q-010 - Postchiha multi-hop route test plan

Owner: QA Engineer

Goal: prove postchiha selects an explicit path, pins streams to that path, preserves privacy boundaries, and handles route failures predictably.

## Q-010-TC-001 - Successful default chain

- Test case ID: `Q-010-TC-001`
- Setup: run fake local gateway, national Worker, edge Worker, finalizer, and echo destination.
- Input config: one enabled national Worker, one compatible Cloudflare-like edge, `finalizer_required: true`.
- Expected result: stream flows local to finalizer to destination and back.
- Pass/fail criteria: pass if echo succeeds through all hops and finalizer is reached; fail if direct-edge is used.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: fake HTTP streaming Workers, fake finalizer, local echo server.

## Q-010-TC-002 - Path pinning after establishment

- Test case ID: `Q-010-TC-002`
- Setup: two national Workers and two edges; selected path establishes, then health changes make another path healthier.
- Input config: health-aware strategy with fake health updates.
- Expected result: established stream remains on original national Worker and edge.
- Pass/fail criteria: pass if alternate path receives no live stream bytes; fail if stream migrates.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: controllable health checker, byte-counting fake Workers.

## Q-010-TC-003 - Intermediate hops cannot see target

- Test case ID: `Q-010-TC-003`
- Setup: instrument national and edge fakes to inspect all visible request fields.
- Input config: target `private-target.example:443` sealed in inner payload.
- Expected result: national and edge observe only outer metadata and opaque inner bytes.
- Pass/fail criteria: pass if target string and port do not appear in headers, logs, or outer fields; fail if visible before finalizer.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: inspecting Worker fakes, memory log sink.

## Q-010-TC-004 - Direct-edge blocked by default

- Test case ID: `Q-010-TC-004`
- Setup: run route builder with no finalizer block and direct-edge desired.
- Input config: base postchiha config.
- Expected result: validation or route construction rejects direct-edge mode.
- Pass/fail criteria: pass if route fails before stream establishment; fail if edge dials destination by default.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake route builder.

## Q-010-TC-005 - Edge capability route rejection

- Test case ID: `Q-010-TC-005`
- Setup: route selector with one Vercel-like edge.
- Input config: `supports_long_stream: false`, `max_stream_duration: 20s`, `allow_stateful_tunnel: false`.
- Expected result: stateful stream selection fails with `edge_capability_mismatch`.
- Pass/fail criteria: pass if stream is not sent to incompatible edge; fail if stateful route is selected.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake selector clock and static edge capability fixtures.

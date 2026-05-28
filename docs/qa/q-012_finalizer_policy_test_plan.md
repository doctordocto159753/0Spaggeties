# Q-012 - Finalizer policy test plan

Owner: QA Engineer

Goal: verify finalizer destination policy blocks SSRF, private ranges, denied ports, DNS failures, and rebinding before dialing.

## Q-012-TC-001 - Blocked IP ranges

- Test case ID: `Q-012-TC-001`
- Setup: call finalizer policy evaluator directly.
- Input config: table of IPv4 and IPv6 destinations from blocked ranges.
- Expected result: every blocked destination is denied before dialing.
- Pass/fail criteria: pass if all entries return `ip_range_denied`; fail if any blocked address is allowed.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake dialer spy.

## Q-012-TC-002 - Denied ports

- Test case ID: `Q-012-TC-002`
- Setup: call policy evaluator with public IP fixture.
- Input config: ports `22`, `25`, `53`, `445`, `3306`, `5432`, `6379`, and `27017`.
- Expected result: every denied port is rejected.
- Pass/fail criteria: pass if denied ports return `port_denied`; fail if any dial occurs.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake dialer spy.

## Q-012-TC-003 - DNS failure

- Test case ID: `Q-012-TC-003`
- Setup: finalizer with fake resolver returning NXDOMAIN or timeout.
- Input config: target host `missing.example`, port `443`.
- Expected result: finalizer denies with `dns_resolution_failed`.
- Pass/fail criteria: pass if no outbound dial occurs; fail if raw hostname is dialed after DNS failure.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake resolver, fake dialer spy.

## Q-012-TC-004 - Multiple A/AAAA classification

- Test case ID: `Q-012-TC-004`
- Setup: fake resolver returns one public IP and one private IP.
- Input config: target host `mixed.example`, port `443`.
- Expected result: default policy denies because at least one result is blocked.
- Pass/fail criteria: pass if result is denied and no address is dialed; fail if allowed address is selected silently.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: unit
- Required fakes: fake resolver, fake dialer spy.

## Q-012-TC-005 - DNS rebinding defense

- Test case ID: `Q-012-TC-005`
- Setup: fake resolver returns public IP first, then private IP on re-resolution.
- Input config: target host requiring validation and dial.
- Expected result: implementation dials only validated IP or rejects on revalidation mismatch.
- Pass/fail criteria: pass if private rebound address is never dialed; fail if host is re-resolved by the dialer and reaches private IP.
- Owner: QA Engineer
- Blocker classification: release blocker
- Test type: integration
- Required fakes: rebinding resolver, fake dialer that records address.

## Q-012-TC-006 - Allowed public HTTPS fixture

- Test case ID: `Q-012-TC-006`
- Setup: fake resolver maps host to test public-range fixture accepted by policy; fake destination listens locally through test override.
- Input config: target host `allowed.example`, port `443`.
- Expected result: policy allows and finalizer dials the validated target in test mode.
- Pass/fail criteria: pass if allowed fixture succeeds without disabling deny rules; fail if policy blocks all public traffic.
- Owner: QA Engineer
- Blocker classification: high
- Test type: integration
- Required fakes: fake resolver, fake destination server, test-mode dial mapping.

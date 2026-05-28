# Finalizer destination policy

The postchiha finalizer is the only default postchiha component that may see and dial the final destination. It must enforce this policy before opening an outbound connection.

## Default stance

The finalizer fails closed. If a destination cannot be parsed, resolved, classified, or authorized, it must be denied.

## Blocked IP ranges

The finalizer must block destinations resolving to:

- `0.0.0.0/8`
- `10.0.0.0/8`
- `100.64.0.0/10`
- `127.0.0.0/8`
- `169.254.0.0/16`
- `172.16.0.0/12`
- `192.0.0.0/24`
- `192.0.2.0/24`
- `192.168.0.0/16`
- `198.18.0.0/15`
- `198.51.100.0/24`
- `203.0.113.0/24`
- `224.0.0.0/4`
- `240.0.0.0/4`
- `255.255.255.255/32`
- `::/128`
- `::1/128`
- `::ffff:0:0/96` when mapped address is otherwise blocked
- `64:ff9b::/96` when mapped address is otherwise blocked
- `fc00::/7`
- `fe80::/10`
- `ff00::/8`
- documentation and benchmarking IPv6 ranges when configured by the policy library

Operators may add stricter denies. They must not remove private, loopback, link-local, multicast, or metadata protections in normal mode.

## Metadata and local service protection

The policy must explicitly deny common metadata and local service endpoints, including:

- `169.254.169.254`
- cloud metadata hostnames when resolvable or known
- localhost names
- `.local` names unless explicit local test mode is enabled

## Allowed and denied ports

Default allowed ports:

- `80`
- `443`
- optionally other operator-approved ports in policy config

Default denied ports:

- `0`
- `1-19`
- `22`
- `23`
- `25`
- `53`
- `110`
- `135-139`
- `143`
- `389`
- `445`
- `465`
- `587`
- `993`
- `995`
- `1433`
- `1521`
- `2375-2376`
- `3306`
- `3389`
- `5432`
- `5900`
- `6379`
- `9200`
- `9300`
- `11211`
- `27017`

If allowlist and denylist conflict, deny wins.

## DNS behavior

On DNS failure:

- deny the stream
- return an error class of `dns_resolution_failed`
- do not retry against hidden resolvers unless explicitly configured
- do not fall back to raw target strings

On multiple A/AAAA results:

- classify every result before dialing
- deny if any result is blocked unless policy explicitly allows selecting only allowed results
- log the count and policy class, not raw IPs at info level

## DNS rebinding defense

The finalizer must defend against DNS rebinding:

- resolve before dialing
- validate all resolved addresses
- dial the selected validated IP, not the original hostname, where the runtime permits it
- preserve SNI/Host behavior only when safe and explicitly required
- revalidate if a long-lived connection performs any protocol-level reconnect

For direct-edge mode, equivalent checks are mandatory at the edge.

## SSRF prevention

The finalizer must treat all inner target metadata as untrusted. It must block:

- private network access
- loopback access
- link-local access
- multicast and broadcast access
- cloud metadata access
- local admin ports
- database ports
- raw IP literals in blocked ranges
- hostnames resolving to blocked ranges

Policy failure must happen before outbound connection creation.

## Logging restrictions

Info logs may include:

- `chain_id`
- `trace_id`
- `policy_result`
- `policy_rule`
- `port_class`
- `address_family`
- `resolved_address_count`
- `error_class`

Info logs must not include raw target host or IP. Debug logs may include redacted or hashed target data only when advanced diagnostics explicitly enable it. Logs must never include inner payloads, finalizer secrets, MACs, or authorization headers.

## Test expectations

Tests must cover:

- blocked IPv4 ranges
- blocked IPv6 ranges
- allowed public HTTP/HTTPS destinations through local fixtures
- denied ports
- allowlist/denylist conflict
- DNS failure
- multiple A/AAAA result behavior
- hostname resolving to private IP
- IP literal in blocked range
- metadata endpoint deny
- no dial attempted after policy deny

## Non-goals

- The finalizer is not a general port scanner.
- The finalizer does not discover alternate destinations.
- The finalizer does not rewrite denied targets to safe targets.

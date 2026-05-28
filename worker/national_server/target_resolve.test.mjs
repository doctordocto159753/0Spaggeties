import assert from 'node:assert/strict';
import test from 'node:test';
import {
  hostnameMatchesDomainAllowlist,
  ipv4Forbidden,
  ipv6TextForbidden,
  parseAllowedTargetDomains,
  parseIPv4Dotted,
  resolveAuthorizedConnectHost,
} from './target_resolve.mjs';

test('literal private IPv4 rejected', () => {
  for (const ip of [
    '10.0.0.1',
    '172.16.0.1',
    '192.168.1.1',
    '169.254.1.1',
    '224.0.0.1',
    '0.0.0.0',
    '127.0.0.1',
    '255.255.255.255',
  ]) {
    const p = parseIPv4Dotted(ip);
    assert.ok(p);
    assert.equal(ipv4Forbidden(p), true, ip);
  }
});

test('literal IPv6 link-local multicast unspecified rejected', () => {
  assert.equal(ipv6TextForbidden('::'), true);
  assert.equal(ipv6TextForbidden('::1'), true);
  assert.equal(ipv6TextForbidden('[::1]'), true);
  assert.equal(ipv6TextForbidden('fe80::1'), true);
  assert.equal(ipv6TextForbidden('ff02::1'), true);
});

test('public IPv6 literal not forbidden (global unicast heuristics)', () => {
  assert.equal(ipv6TextForbidden('2001:db8::1'), false);
});

async function mockFetchFactory(responses) {
  const q = [...responses];
  return async (u) => {
    const hit = q.shift();
    if (typeof hit === 'function') return hit(u);
    assert.ok(hit);
    return {
      ok: true,
      json: async () => hit,
    };
  };
}

test('DNS failure rejected', async () => {
  const fetchDns = await mockFetchFactory([
    { Status: 2, Answer: [] },
    { Status: 0, Answer: [] },
  ]);
  const r = await resolveAuthorizedConnectHost('example.com', {}, { fetchDns });
  assert.equal(r.ok, false);
});

test('DNS no answer rejected', async () => {
  const empty = { Status: 0, Answer: [] };
  const fetchDns = await mockFetchFactory([empty, empty]);
  const r = await resolveAuthorizedConnectHost('nope.example', {}, { fetchDns });
  assert.equal(r.ok, false);
});

test('DNS nxdomain rejected', async () => {
  const nx = { Status: 3, Answer: [] };
  const fetchDns = await mockFetchFactory([nx, nx]);
  const r = await resolveAuthorizedConnectHost('missing.example', {}, { fetchDns });
  assert.equal(r.ok, false);
});

test('hostname resolving only to public IPv4 picks sorted first', async () => {
  const ansA = {
    Status: 0,
    Answer: [
      { type: 1, data: '198.51.100.42' },
      { type: 1, data: '198.51.100.43' },
    ],
  };
  const ansAAAA = { Status: 0, Answer: [] };
  const fetchDns = await mockFetchFactory([ansA, ansAAAA]);
  const r = await resolveAuthorizedConnectHost('multi.example.com', {}, { fetchDns });
  assert.equal(r.ok, true);
  assert.equal(r.connectHostname, '198.51.100.42');
});

test('hostname with private RR rejected mixed public private', async () => {
  const ansA = {
    Status: 0,
    Answer: [
      { type: 1, data: '198.51.100.42' },
      { type: 1, data: '10.0.0.1' },
    ],
  };
  const ansAAAA = { Status: 0, Answer: [] };
  const fetchDns = await mockFetchFactory([ansA, ansAAAA]);
  const r = await resolveAuthorizedConnectHost('evil.example.com', {}, { fetchDns });
  assert.equal(r.ok, false);
});

test('hostname only private IPs rejected', async () => {
  const ansA = {
    Status: 0,
    Answer: [{ type: 1, data: '10.0.0.2' }],
  };
  const ansAAAA = { Status: 0, Answer: [] };
  const fetchDns = await mockFetchFactory([ansA, ansAAAA]);
  const r = await resolveAuthorizedConnectHost('priv.example.com', {}, { fetchDns });
  assert.equal(r.ok, false);
});

test('allowed domain required when ALLOWED_TARGET_DOMAINS set', async () => {
  const ansA = {
    Status: 0,
    Answer: [{ type: 1, data: '198.51.100.42' }],
  };
  const ansAAAA = { Status: 0, Answer: [] };
  const fetchDns = await mockFetchFactory([ansA, ansAAAA]);
  const blocked = await resolveAuthorizedConnectHost(
    'other.com',
    { ALLOWED_TARGET_DOMAINS: '*.ok.example' },
    { fetchDns },
  );
  assert.equal(blocked.ok, false);
  const fetchDns2 = await mockFetchFactory([ansA, ansAAAA]);
  const ok = await resolveAuthorizedConnectHost(
    'x.ok.example',
    { ALLOWED_TARGET_DOMAINS: '*.ok.example' },
    { fetchDns: fetchDns2 },
  );
  assert.equal(ok.ok, true);
});

test('localhost-like names rejected without DNS', async () => {
  const fetchDns = async () => assert.fail('fetch must not run');
  for (const h of ['localhost', 'x.localhost', 'evil.local']) {
    const r = await resolveAuthorizedConnectHost(h, {}, { fetchDns });
    assert.equal(r.ok, false);
  }
});

test('parseAllowedTargetDomains CSV', () => {
  assert.deepEqual(
    parseAllowedTargetDomains({ ALLOWED_TARGET_DOMAINS: ' A.B , *.c.d ' }).sort(),
    ['a.b', '*.c.d'].sort(),
  );
});

test('hostnameMatchesDomainAllowlist wildcard', () => {
  assert.equal(hostnameMatchesDomainAllowlist('foo.bar', ['*.bar']), true);
  assert.equal(hostnameMatchesDomainAllowlist('evil.com', ['*.bar']), false);
});

test('literal public IPv4 requires no DNS', async () => {
  const fetchDns = async () => assert.fail('unexpected');
  const r = await resolveAuthorizedConnectHost(
    '198.51.100.58',
    {},
    { fetchDns },
  );
  assert.equal(r.ok, true);
  assert.equal(r.connectHostname, '198.51.100.58');
});

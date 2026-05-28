import assert from 'node:assert/strict';
import test from 'node:test';
import { allowedPortsFromEnv, isForbiddenTargetHost, parseAllowedPortsString } from './nat_policy.mjs';

test('parseAllowedPortsString respects CSV', () => {
  const s = parseAllowedPortsString('80, 443 ,8080');
  assert.ok(s.has(80));
  assert.ok(s.has(443));
  assert.ok(s.has(8080));
});

test('allowedPortsFromEnv prefers env.ALLOWED_PORTS over globalCsv', () => {
  const s = allowedPortsFromEnv({ ALLOWED_PORTS: '995,993' }, '80,443');
  assert.deepEqual([...s].sort((a, b) => a - b), [993, 995]);
});

test('allowedPortsFromEnv falls back when env empty', () => {
  const s = allowedPortsFromEnv({ ALLOWED_PORTS: '' }, '10443');
  assert.ok(s.has(10443));
});

test('private and loopback IPv4 are forbidden', () => {
  assert.equal(isForbiddenTargetHost('127.0.0.1'), true);
  assert.equal(isForbiddenTargetHost('10.0.0.1'), true);
  assert.equal(isForbiddenTargetHost('172.16.0.1'), true);
  assert.equal(isForbiddenTargetHost('192.168.1.2'), true);
  assert.equal(isForbiddenTargetHost('169.254.0.1'), true);
  assert.equal(isForbiddenTargetHost('224.0.0.1'), true);
});

test('public IPv4 is allowed', () => {
  assert.equal(isForbiddenTargetHost('203.0.113.59'), false);
});

test('localhost-like hostnames are forbidden', () => {
  assert.equal(isForbiddenTargetHost('localhost'), true);
  assert.equal(isForbiddenTargetHost('LOCALHOST'), true);
  assert.equal(isForbiddenTargetHost('app.local'), true);
});

test('IPv6 / colon / bracket forms are forbidden (fail-closed)', () => {
  assert.equal(isForbiddenTargetHost('::1'), true);
  assert.equal(isForbiddenTargetHost('[::1]'), true);
  assert.equal(isForbiddenTargetHost('evil:8443'), true);
});

test('empty host is forbidden', () => {
  assert.equal(isForbiddenTargetHost(''), true);
  assert.equal(isForbiddenTargetHost('   '), true);
});

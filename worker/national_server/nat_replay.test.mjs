import assert from 'node:assert/strict';
import test from 'node:test';
import { ReplayGuard } from './nat_replay.mjs';

test('duplicate tid within window rejected', () => {
  const g = new ReplayGuard({ windowMs: 10_000, maxEntries: 100 });
  assert.equal(g.tryConsume('a', 0).ok, true);
  assert.equal(g.tryConsume('a', 100).ok, false);
});

test('tid may be reused after window expires', () => {
  const g = new ReplayGuard({ windowMs: 1000, maxEntries: 100 });
  assert.equal(g.tryConsume('x', 0).ok, true);
  assert.equal(g.tryConsume('x', 2000).ok, true);
});

test('expired entries are purged before insert', () => {
  const g = new ReplayGuard({ windowMs: 1000, maxEntries: 2 });
  assert.equal(g.tryConsume('a', 0).ok, true);
  assert.equal(g.tryConsume('b', 100).ok, true);
  assert.equal(g.tryConsume('c', 200).ok, false);
  assert.equal(g.tryConsume('c', 3000).ok, true);
});

test('when at capacity after purge, fail closed without evicting in-window entries', () => {
  const g = new ReplayGuard({ windowMs: 10_000, maxEntries: 2 });
  assert.equal(g.tryConsume('a', 0).ok, true);
  assert.equal(g.tryConsume('b', 0).ok, true);
  const r = g.tryConsume('c', 0);
  assert.equal(r.ok, false);
  assert.equal(r.reason, 'full');
  assert.equal(g.map.size, 2);
});

test('malformed tid rejected', () => {
  const g = new ReplayGuard({ windowMs: 1000, maxEntries: 10 });
  assert.equal(g.tryConsume('', 0).ok, false);
});

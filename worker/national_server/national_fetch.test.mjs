import assert from 'node:assert/strict';
import test from 'node:test';
import {
  createNationalFetch,
  resetNationalWorkerTestState,
  sealRoutingTokenForTest,
} from './national_handler.mjs';

function mockCtx() {
  const pending = [];
  return {
    waitUntil(p) {
      pending.push(p);
    },
    flush() {
      return Promise.allSettled(pending);
    },
  };
}

function nowUnix() {
  return Math.floor(Date.now() / 1000);
}

/** Pending until `close()` matches real Workers TCP sockets enough for watchdog timers */
function mockSocket(closeTracker) {
  let settleClosed;
  const closed = new Promise((r) => {
    settleClosed = r;
  });
  const socket = {
    readable: new ReadableStream(),
    writable: new WritableStream(),
    closed,
    close() {
      closeTracker.calls++;
      settleClosed();
    },
  };
  return socket;
}

test('GET /health returns 200 ok', async () => {
  resetNationalWorkerTestState();
  const fetch = createNationalFetch({
    connect: () => {
      throw new Error('connect should not run');
    },
  });
  const res = await fetch(new Request('https://w/health', { method: 'GET' }), {}, mockCtx());
  assert.equal(res.status, 200);
  const text = await res.text();
  assert.equal(text, 'ok');
});

test('malformed routing token returns generic 404', async () => {
  resetNationalWorkerTestState();
  const fetch = createNationalFetch({
    connect: () => mockSocket({ calls: 0 }),
  });
  const res = await fetch(
    new Request('https://w/r', {
      method: 'POST',
      headers: { 'Falafel-Routing': 'not-valid-base64!!!' },
    }),
    { FALAFEL_NATIONAL_SECRET: 'secret' },
    mockCtx(),
  );
  assert.equal(res.status, 404);
  assert.match((await res.text()).toLowerCase(), /not found/);
});

test('env ALLOWED_PORTS honored; blocked port returns 404', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 't1',
    ts: nowUnix(),
    target_host: '203.0.113.10',
    target_port: 8443,
  });
  const fetch = createNationalFetch({
    connect: () => {
      throw new Error('connect should not run');
    },
  });
  const env = {
    FALAFEL_NATIONAL_SECRET: secret,
    ALLOWED_PORTS: '443',
  };
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    mockCtx(),
  );
  assert.equal(res.status, 404);
});

test('valid port in allow-list reaches connect', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 't2',
    ts: nowUnix(),
    target_host: '203.0.113.10',
    target_port: 8443,
  });
  let saw = false;
  const tracker = { calls: 0 };
  let sock;
  const fetch = createNationalFetch({
    connect: () => {
      saw = true;
      sock = mockSocket(tracker);
      return sock;
    },
  });
  const env = {
    FALAFEL_NATIONAL_SECRET: secret,
    ALLOWED_PORTS: '8443',
    MAX_SESSION_DURATION_MS: '5000',
  };
  const ctx = mockCtx();
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    ctx,
  );
  assert.equal(res.status, 200);
  assert.equal(saw, true);
  sock.close();
  await ctx.flush();
});

test('replay duplicate tid returns 404', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'same-tid',
    ts: nowUnix(),
    target_host: '203.0.113.10',
    target_port: 9000,
  });
  let sock;
  const fetch = createNationalFetch({
    connect: () => {
      sock = mockSocket({ calls: 0 });
      return sock;
    },
  });
  const env = {
    FALAFEL_NATIONAL_SECRET: secret,
    ALLOWED_PORTS: '9000',
    MAX_SESSION_DURATION_MS: '5000',
  };
  const ctx1 = mockCtx();
  const r1 = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    ctx1,
  );
  assert.equal(r1.status, 200);
  sock.close();
  await ctx1.flush();
  const r2 = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    mockCtx(),
  );
  assert.equal(r2.status, 404);
});

test('private IPv4 target returns 404', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 't-priv',
    ts: nowUnix(),
    target_host: '10.0.0.5',
    target_port: 443,
  });
  const fetch = createNationalFetch({
    connect: () => {
      throw new Error('connect should not run');
    },
  });
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    { FALAFEL_NATIONAL_SECRET: secret, ALLOWED_PORTS: '443' },
    mockCtx(),
  );
  assert.equal(res.status, 404);
});

test('missing routing timestamp is rejected before DNS resolution', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'no-ts',
    target_host: 'public.example',
    target_port: 443,
  });
  let dnsCalls = 0;
  const fetch = createNationalFetch({
    connect: () => {
      throw new Error('connect should not run');
    },
    resolveConnectHost: async () => {
      dnsCalls++;
      return { ok: true, connectHostname: '203.0.113.10' };
    },
  });
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    { FALAFEL_NATIONAL_SECRET: secret, ALLOWED_PORTS: '443' },
    mockCtx(),
  );
  assert.equal(res.status, 404);
  assert.equal(dnsCalls, 0);
});

test('non-integer routing timestamp is rejected before DNS resolution', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'bad-ts',
    ts: 'not-an-int',
    target_host: 'public.example',
    target_port: 443,
  });
  let dnsCalls = 0;
  const fetch = createNationalFetch({
    connect: () => {
      throw new Error('connect should not run');
    },
    resolveConnectHost: async () => {
      dnsCalls++;
      return { ok: true, connectHostname: '203.0.113.10' };
    },
  });
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    { FALAFEL_NATIONAL_SECRET: secret, ALLOWED_PORTS: '443' },
    mockCtx(),
  );
  assert.equal(res.status, 404);
  assert.equal(dnsCalls, 0);
});

test('expired routing timestamp is rejected before DNS resolution', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'old-ts',
    ts: nowUnix() - 60,
    target_host: 'public.example',
    target_port: 443,
  });
  let dnsCalls = 0;
  const fetch = createNationalFetch({
    connect: () => {
      throw new Error('connect should not run');
    },
    resolveConnectHost: async () => {
      dnsCalls++;
      return { ok: true, connectHostname: '203.0.113.10' };
    },
  });
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    {
      FALAFEL_NATIONAL_SECRET: secret,
      ALLOWED_PORTS: '443',
      REPLAY_WINDOW_MS: '1000',
    },
    mockCtx(),
  );
  assert.equal(res.status, 404);
  assert.equal(dnsCalls, 0);
});

test('future routing timestamp beyond allowed skew is rejected', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'future-ts',
    ts: nowUnix() + 120,
    target_host: 'public.example',
    target_port: 443,
  });
  let dnsCalls = 0;
  const fetch = createNationalFetch({
    connect: () => {
      throw new Error('connect should not run');
    },
    resolveConnectHost: async () => {
      dnsCalls++;
      return { ok: true, connectHostname: '203.0.113.10' };
    },
  });
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    {
      FALAFEL_NATIONAL_SECRET: secret,
      ALLOWED_PORTS: '443',
      ALLOWED_CLOCK_SKEW_MS: '1000',
    },
    mockCtx(),
  );
  assert.equal(res.status, 404);
  assert.equal(dnsCalls, 0);
});

test('future routing timestamp within allowed skew reaches connect', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'future-ok',
    ts: nowUnix() + 1,
    target_host: '203.0.113.21',
    target_port: 443,
  });
  const tracker = { calls: 0 };
  let sock;
  const fetch = createNationalFetch({
    connect: () => {
      sock = mockSocket(tracker);
      return sock;
    },
  });
  const ctx = mockCtx();
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    {
      FALAFEL_NATIONAL_SECRET: secret,
      ALLOWED_PORTS: '443',
      ALLOWED_CLOCK_SKEW_MS: '5000',
      MAX_SESSION_DURATION_MS: '5000',
    },
    ctx,
  );
  assert.equal(res.status, 200);
  sock.close();
  await ctx.flush();
});

test('replay is consumed before DNS failure and cannot be reused', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'dns-fails-after-consume',
    ts: nowUnix(),
    target_host: 'public.example',
    target_port: 443,
  });
  let dnsCalls = 0;
  let connectCalls = 0;
  const fetch = createNationalFetch({
    connect: () => {
      connectCalls++;
      return mockSocket({ calls: 0 });
    },
    resolveConnectHost: async () => {
      dnsCalls++;
      if (dnsCalls === 1) return { ok: false };
      return { ok: true, connectHostname: '203.0.113.10' };
    },
  });
  const env = {
    FALAFEL_NATIONAL_SECRET: secret,
    ALLOWED_PORTS: '443',
    MAX_SESSION_DURATION_MS: '5000',
  };
  const r1 = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    mockCtx(),
  );
  assert.equal(r1.status, 404);
  const r2 = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    mockCtx(),
  );
  assert.equal(r2.status, 404);
  assert.equal(dnsCalls, 1, 'second request must be rejected by replay before DNS');
  assert.equal(connectCalls, 0);
});

test('replay duplicate is rejected before DNS resolution', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 'dup-before-dns',
    ts: nowUnix(),
    target_host: 'public.example',
    target_port: 443,
  });
  let dnsCalls = 0;
  let sock;
  const fetch = createNationalFetch({
    connect: () => {
      sock = mockSocket({ calls: 0 });
      return sock;
    },
    resolveConnectHost: async () => {
      dnsCalls++;
      return { ok: true, connectHostname: '203.0.113.10' };
    },
  });
  const env = {
    FALAFEL_NATIONAL_SECRET: secret,
    ALLOWED_PORTS: '443',
    MAX_SESSION_DURATION_MS: '5000',
  };
  const ctx1 = mockCtx();
  const r1 = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    ctx1,
  );
  assert.equal(r1.status, 200);
  sock.close();
  await ctx1.flush();
  const r2 = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    mockCtx(),
  );
  assert.equal(r2.status, 404);
  assert.equal(dnsCalls, 1, 'duplicate must stop before DNS');
});

test('session cap invokes socket.close after deadline', async () => {
  resetNationalWorkerTestState();
  const secret = 'test-secret-32chars-minimum!!';
  const token = await sealRoutingTokenForTest(secret, {
    tid: 't-sess',
    ts: nowUnix(),
    target_host: '203.0.113.99',
    target_port: 7000,
  });
  const tracker = { calls: 0 };
  const fetch = createNationalFetch({
    connect: () => mockSocket(tracker),
  });
  const env = {
    FALAFEL_NATIONAL_SECRET: secret,
    ALLOWED_PORTS: '7000',
    MAX_SESSION_DURATION_MS: '1005',
  };
  const ctx = mockCtx();
  const res = await fetch(
    new Request('https://w/r', { method: 'POST', headers: { 'Falafel-Routing': token } }),
    env,
    ctx,
  );
  assert.equal(res.status, 200);
  await new Promise((r) => setTimeout(r, 1200));
  assert.ok(tracker.calls >= 1, 'expected timer-driven socket.close');
  await ctx.flush();
});

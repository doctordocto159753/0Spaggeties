/**
 * Core Worker fetch logic — importable without cloudflare:sockets for Node tests.
 * @typedef {{ hostname: string, port: number }} ConnectOpts
 */

import { allowedPortsFromEnv } from './nat_policy.mjs';
import { resolveAuthorizedConnectHost } from './target_resolve.mjs';
import { ReplayGuard } from './nat_replay.mjs';

/** @type {string} */
let cachedSecret = '';
/** @type {Promise<CryptoKey>|null} */
let cachedKeyPromise = null;
/** @type {Set<number>|null} */
let cachedAllowedPorts = null;
/** @type {ReplayGuard|null} */
let replaySingleton = null;

/** Reset module caches between unit tests only. */
export function resetNationalWorkerTestState() {
  cachedSecret = '';
  cachedKeyPromise = null;
  cachedAllowedPorts = null;
  replaySingleton = null;
}

function ensureAllowedPorts(env, globalCsv) {
  if (!cachedAllowedPorts) {
    cachedAllowedPorts = allowedPortsFromEnv(env, globalCsv);
  }
  return cachedAllowedPorts;
}

function ensureReplay(env) {
  if (!replaySingleton) {
    const windowMs = parseInt(env?.REPLAY_WINDOW_MS ?? '120000', 10);
    const maxEntries = parseInt(env?.MAX_REPLAY_ENTRIES ?? '10000', 10);
    replaySingleton = new ReplayGuard({
      windowMs: Number.isFinite(windowMs) && windowMs >= 1000 ? windowMs : 120_000,
      maxEntries: Number.isFinite(maxEntries) && maxEntries >= 32 ? maxEntries : 10_000,
    });
  }
  return replaySingleton;
}

function replayWindowMsFromEnv(env) {
  const windowMs = parseInt(env?.REPLAY_WINDOW_MS ?? '120000', 10);
  return Number.isFinite(windowMs) && windowMs >= 1000 ? windowMs : 120_000;
}

function allowedClockSkewMsFromEnv(env) {
  const skewMs = parseInt(env?.ALLOWED_CLOCK_SKEW_MS ?? '10000', 10);
  return Number.isFinite(skewMs) && skewMs >= 0 && skewMs <= 300_000 ? skewMs : 10_000;
}

function validateTokenTimestamp(meta, env, now = Date.now()) {
  if (!Number.isSafeInteger(meta?.ts)) {
    return false;
  }
  const tokenMs = meta.ts * 1000;
  const windowMs = replayWindowMsFromEnv(env);
  const skewMs = allowedClockSkewMsFromEnv(env);
  if (now - tokenMs > windowMs) {
    return false;
  }
  if (tokenMs - now > skewMs) {
    return false;
  }
  return true;
}

async function importKey(secret) {
  const enc = new TextEncoder();
  const keyMaterial = await crypto.subtle.digest('SHA-256', enc.encode(secret));
  return crypto.subtle.importKey('raw', keyMaterial, { name: 'AES-GCM' }, false, ['decrypt']);
}

async function cryptoKeyFor(secret) {
  if (secret !== cachedSecret) {
    cachedSecret = secret;
    cachedKeyPromise = null;
  }
  if (!cachedKeyPromise) {
    cachedKeyPromise = importKey(secret);
  }
  return cachedKeyPromise;
}

async function decryptToken(b64, key) {
  try {
    const raw = atob(b64);
    const buf = new Uint8Array(raw.length);
    for (let i = 0; i < raw.length; i++) buf[i] = raw.charCodeAt(i);
    const iv = buf.slice(0, 12);
    const ct = buf.slice(12);
    const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, key, ct);
    return JSON.parse(new TextDecoder().decode(plain));
  } catch (_) {
    return null;
  }
}

/** Test helper: AES-GCM token compatible with decryptToken */
export async function sealRoutingTokenForTest(secret, metaObj) {
  const enc = new TextEncoder();
  const keyMaterial = await crypto.subtle.digest('SHA-256', enc.encode(secret));
  const key = await crypto.subtle.importKey('raw', keyMaterial, { name: 'AES-GCM' }, false, ['encrypt']);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const ct = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv },
    key,
    enc.encode(JSON.stringify(metaObj)),
  );
  const merged = new Uint8Array(iv.length + ct.byteLength);
  merged.set(iv, 0);
  merged.set(new Uint8Array(ct), iv.length);
  let bin = '';
  for (let i = 0; i < merged.length; i++) bin += String.fromCharCode(merged[i]);
  return btoa(bin);
}

/**
 * @param {{
 *   connect: (o: ConnectOpts) => unknown,
 *   globalCsv?: string,
 *   fetchDns?: typeof fetch,
 *   resolveConnectHost?: (host: string, env: unknown) => Promise<{ ok: boolean, connectHostname?: string }>,
 * }} deps
 */
export function createNationalFetch(deps) {
  const legacyCsv = deps.globalCsv;
  const fetchDns = deps.fetchDns;
  const resolveHook =
    deps.resolveConnectHost ??
    ((host, env) =>
      resolveAuthorizedConnectHost(host, env, {
        fetchDns: fetchDns ?? globalThis.fetch,
      }));

  /**
   * @param {ConnectOpts} o
   */
  function doConnect(o) {
    return deps.connect(o);
  }

  return async function nationalFetch(request, env, ctx) {
    const url = new URL(request.url);
    if (request.method === 'GET' && url.pathname === '/health') {
      return new Response('ok', { status: 200 });
    }
    if (request.method !== 'POST') {
      return new Response('Not Found', { status: 404 });
    }
    const token = request.headers.get('Falafel-Routing');
    if (!token || !env.FALAFEL_NATIONAL_SECRET) {
      return new Response('Not Found', { status: 404 });
    }

    const key = await cryptoKeyFor(env.FALAFEL_NATIONAL_SECRET);
    const meta = await decryptToken(token, key);
    if (!meta || !meta.tid || !meta.target_host || meta.target_port == null) {
      return new Response('Not Found', { status: 404 });
    }

    const globalFallback = legacyCsv ?? globalThis?.ALLOWED_PORTS_RAW;
    const allowed = ensureAllowedPorts(env, globalFallback);
    const port = parseInt(meta.target_port, 10);
    if (!Number.isInteger(port) || !allowed.has(port)) {
      return new Response('Not Found', { status: 404 });
    }

    if (!validateTokenTimestamp(meta, env)) {
      return new Response('Not Found', { status: 404 });
    }

    const replay = ensureReplay(env);
    const rep = replay.tryConsume(String(meta.tid));
    if (!rep.ok) {
      return new Response('Not Found', { status: 404 });
    }

    const rt = await resolveHook(String(meta.target_host), env);
    if (!rt?.ok || !rt.connectHostname) {
      return new Response('Not Found', { status: 404 });
    }

    const sessionMs = parseInt(env?.MAX_SESSION_DURATION_MS ?? '600000', 10);
    const cap =
      Number.isFinite(sessionMs) && sessionMs > 1000 && sessionMs < 86_400_000
        ? sessionMs
        : 600_000;

    let socket;
    try {
      socket = doConnect({ hostname: rt.connectHostname, port });
    } catch (_) {
      return new Response('Not Found', { status: 404 });
    }

    const ac = new AbortController();
    const killer = setTimeout(() => {
      try {
        socket?.close?.();
      } catch (_) {}
      ac.abort();
    }, cap);

    if (request.body) {
      const pipe = request.body.pipeTo(socket.writable, { signal: ac.signal }).catch(() => {});
      ctx.waitUntil(pipe.finally(() => clearTimeout(killer)));
    }

    ctx.waitUntil(
      socket.closed.finally(() => {
        clearTimeout(killer);
        try {
          ac.abort();
        } catch (_) {}
      }),
    );

    return new Response(socket.readable, {
      status: 200,
      headers: { 'Content-Type': 'application/octet-stream', 'Cache-Control': 'no-store' },
    });
  };
}

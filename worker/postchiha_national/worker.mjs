import { assertPostchiInboundHeaders } from "./postchi_inbound.mjs";
import { buildNationalToEdgeHeaders } from "./national_forward.mjs";
import { readEnvelopeAndRebuildBody, verifyOuterEnvelope } from "./crypto_envelope.mjs";

const counters = new Map();
const replay = new Map();

function nowMs() { return Date.now(); }

function purgeReplay(limit) {
  const t = nowMs();
  for (const [k, exp] of replay) if (exp <= t) replay.delete(k);
  while (replay.size > limit) replay.delete(replay.keys().next().value);
}

function consumeReplay(trackingID, expUnix, env) {
  const limit = Number.parseInt(env.REPLAY_CACHE_SIZE || "10000", 10) || 10000;
  purgeReplay(limit);
  const key = String(trackingID || "");
  if (!key) throw new Error("missing tracking id");
  if (replay.has(key)) throw new Error("replay");
  replay.set(key, Number(expUnix) * 1000);
}

function envFirst(env, keys) {
  for (const k of keys) {
    const v = env[k];
    if (v != null && String(v).trim() !== "") return String(v).trim();
  }
  return "";
}

function parseEdgeRoutes(env) {
  const raw = envFirst(env, ["EDGE_ROUTES", "edge_routes"]);
  if (raw) {
    const parsed = JSON.parse(raw);
    if (parsed == null || typeof parsed !== "object" || Array.isArray(parsed)) {
      throw new Error("EDGE_ROUTES must be an object");
    }
    return parsed;
  }
  const url = envFirst(env, ["EDGE_URL", "edge_url"]);
  if (url) return { default: [{ url, weight: 1 }] };
  const urls = envFirst(env, ["EDGE_URLS", "edge_urls"]);
  if (urls) return { default: urls.split(",").map((u) => ({ url: u.trim(), weight: 1 })).filter((e) => e.url) };
  throw new Error("EDGE_ROUTES or EDGE_URL required");
}

function normalizeCandidates(routeID, env) {
  const routes = parseEdgeRoutes(env);
  let entry = routes[routeID] ?? routes.default;
  if (entry == null) throw new Error("edge route not configured");
  if (typeof entry === "string") entry = [{ url: entry, weight: 1 }];
  if (!Array.isArray(entry)) entry = [entry];
  const expanded = [];
  for (const item of entry) {
    const url = typeof item === "string" ? item : String(item.url ?? "").trim();
    if (!url || !/^https:\/\//i.test(url)) throw new Error("edge URL must be https");
    const weight = Math.max(1, Math.min(100, Number.parseInt(String(item.weight ?? 1), 10) || 1));
    for (let i = 0; i < weight; i++) expanded.push(url);
  }
  if (expanded.length === 0) throw new Error("no edge candidates");
  return expanded;
}

function orderCandidates(routeID, env) {
  const candidates = normalizeCandidates(routeID, env);
  const n = counters.get(routeID) ?? 0;
  counters.set(routeID, n + 1);
  const start = n % candidates.length;
  return candidates.slice(start).concat(candidates.slice(0, start));
}

function genericError() { return new Response("not found", { status: 404 }); }

async function forwardToEdge(request, env, edgeRoute, rebuiltBody) {
  const headers = buildNationalToEdgeHeaders(request.headers);
  const ordered = orderCandidates(edgeRoute, env);
  let lastErr;
  for (const url of ordered) {
    try {
      const controller = new AbortController();
      const connectMs = Number.parseInt(env.EDGE_CONNECT_TIMEOUT_MS || "10000", 10) || 10000;
      const timer = setTimeout(() => controller.abort(), connectMs);
      const resp = await fetch(url, {
        method: "POST",
        headers,
        body: rebuiltBody,
        signal: controller.signal,
      });
      clearTimeout(timer);
      if (resp.status >= 200 && resp.status < 300) {
        return new Response(resp.body, {
          status: resp.status,
          headers: {
            "Content-Type": "application/octet-stream",
            "Cache-Control": "no-store",
            "X-Falafel-Route": edgeRoute,
          },
        });
      }
      lastErr = new Error(`edge status ${resp.status}`);
      // Do not retry after a response body stream has been handed back. Here
      // it has not been handed back because status was non-2xx.
    } catch (e) {
      lastErr = e;
    }
  }
  throw lastErr ?? new Error("edge unavailable");
}

async function handleStream(request, env) {
  const { edgeRoute } = assertPostchiInboundHeaders(request.headers);
  const { env: envelope, body } = await readEnvelopeAndRebuildBody(request.body);
  if (envelope.edge_route_id !== edgeRoute) throw new Error("edge route mismatch");
  await verifyOuterEnvelope(envelope, env.POSTCHI_OUTER_SECRET || env.FALAFEL_POSTCHI_SECRET || "");
  consumeReplay(envelope.tracking_id, envelope.exp, env);
  return forwardToEdge(request, env, edgeRoute, body);
}

export default {
  async fetch(request, env, ctx) {
    const url = new URL(request.url);
    if (request.method === "GET" && url.pathname === "/health") {
      return new Response("ok", { status: 200, headers: { "Cache-Control": "no-store" } });
    }
    if (request.method !== "POST" || url.pathname !== "/stream") {
      return genericError();
    }
    try {
      return await handleStream(request, env);
    } catch (e) {
      // Keep wire errors generic. Do not log targets, finalizer locators, or envelope internals.
      if (env.DEBUG_SAFE === "1") console.warn("postchi national rejected", String(e?.message || e));
      return genericError();
    }
  },
};

export const __test = { orderCandidates, consumeReplay, replay };

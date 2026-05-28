import { assertEdgeInboundNoClientLocatorHeaders } from "./postchi_edge_inbound.mjs";
import { resolveFinalizerEndpoint, buildFinalizerHTTPSOrigin } from "./postchi_finalizer_env.mjs";
import { finalizerBindFingerprint } from "./postchi_edge_log.mjs";
import { assertOpaqueRouteId } from "./route_id.mjs";

function genericError() { return new Response("not found", { status: 404 }); }

function forwardHeaders(inbound, edgeRoute) {
  const out = new Headers();
  for (const name of ["content-type", "cache-control", "falafel-envelope-version", "falafel-chain", "falafel-edge-route"]) {
    const v = inbound.get(name);
    if (v != null && String(v).trim() !== "") out.set(name, String(v).trim());
  }
  out.set("Falafel-Edge-Route", edgeRoute);
  return out;
}

async function handleStream(request, env) {
  assertEdgeInboundNoClientLocatorHeaders(request.headers);
  const edgeRoute = assertOpaqueRouteId(request.headers.get("Falafel-Edge-Route") || request.headers.get("falafel-edge-route") || "");
  const ep = resolveFinalizerEndpoint(edgeRoute, env);
  const url = buildFinalizerHTTPSOrigin(ep, env);
  const { logPrefix } = finalizerBindFingerprint(ep.host, ep.port, ep.tlsServerName || "");
  if (env.DEBUG_SAFE === "1") console.log("postchi edge route", edgeRoute, logPrefix);

  const controller = new AbortController();
  const connectMs = Number.parseInt(env.FINALIZER_CONNECT_TIMEOUT_MS || "10000", 10) || 10000;
  const timer = setTimeout(() => controller.abort(), connectMs);
  let resp;
  try {
    resp = await fetch(url, {
      method: "POST",
      headers: forwardHeaders(request.headers, edgeRoute),
      body: request.body,
      signal: controller.signal,
    });
  } finally {
    clearTimeout(timer);
  }
  if (resp.status < 200 || resp.status >= 300) {
    return genericError();
  }
  return new Response(resp.body, {
    status: 200,
    headers: {
      "Content-Type": "application/octet-stream",
      "Cache-Control": "no-store",
      "X-Falafel-Edge-Route": edgeRoute,
    },
  });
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
      if (env.DEBUG_SAFE === "1") console.warn("postchi edge rejected", String(e?.message || e));
      return genericError();
    }
  },
};

export const __test = { forwardHeaders };

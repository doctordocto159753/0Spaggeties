import { assertOpaqueRouteId } from "./route_id.mjs";
/**
 * Resolve finalizer (next-hop) connection details strictly from Workers env/secrets.
 * Laptop YAML must never embed host/port/SNI for this hop.
 */

/**
 * @param {Record<string, string | undefined>} env
 * @param {string[]} keys first match wins (uppercase canonical)
 */
function envFirst(env, keys) {
  for (const k of keys) {
    const v = env[k];
    if (v != null && String(v).trim() !== "") {
      return String(v).trim();
    }
  }
  return "";
}

/**
 * @typedef {{ host: string, port: number, tlsServerName?: string }} FinalizerEndpoint
 */

/**
 * @param {unknown} n
 * @returns {number}
 */
function parsePort(n) {
  const p = typeof n === "number" ? n : Number.parseInt(String(n), 10);
  if (!Number.isFinite(p) || p <= 0 || p > 65535) {
    throw new Error("FINALIZER_PORT invalid");
  }
  return p;
}

/**
 * @param {string} edgeRouteOpaqueId
 * @param {Record<string, string | undefined>} env
 * @returns {FinalizerEndpoint}
 */
export function resolveFinalizerEndpoint(edgeRouteOpaqueId, env) {
  const id = assertOpaqueRouteId(edgeRouteOpaqueId);

  const routesRaw = envFirst(env, ["FINALIZER_ROUTES", "finalizer_routes"]);
  if (routesRaw) {
    let routes;
    try {
      routes = JSON.parse(routesRaw);
    } catch {
      throw new Error("FINALIZER_ROUTES must be valid JSON");
    }
    if (routes == null || typeof routes !== "object" || Array.isArray(routes)) {
      throw new Error("FINALIZER_ROUTES must be a JSON object");
    }
    const ent = routes[id];
    if (ent == null || typeof ent !== "object" || Array.isArray(ent)) {
      throw new Error("FINALIZER_ROUTES missing entry for route id");
    }
    const e = /** @type {Record<string, unknown>} */ (ent);
    const host = typeof e.host === "string" ? e.host.trim() : "";
    if (!host) {
      throw new Error("FINALIZER_ROUTES entry requires host");
    }
    const port = parsePort(e.port ?? e.finalizer_port);
    const tls =
      typeof e.tls_server_name === "string"
        ? e.tls_server_name.trim()
        : typeof e.sni === "string"
          ? String(e.sni).trim()
          : "";
    return tls ? { host, port, tlsServerName: tls } : { host, port };
  }

  const host = envFirst(env, ["FINALIZER_HOST", "finalizer_host"]);
  const portRaw = envFirst(env, ["FINALIZER_PORT", "finalizer_port"]);
  const sni = envFirst(env, ["FINALIZER_TLS_SERVER_NAME", "finalizer_tls_server_name"]);

  if (!host) {
    throw new Error("FINALIZER_HOST required when FINALIZER_ROUTES is not set");
  }
  if (!portRaw) {
    throw new Error("FINALIZER_PORT required when FINALIZER_ROUTES is not set");
  }
  let port;
  try {
    port = parsePort(portRaw);
  } catch {
    throw new Error("FINALIZER_PORT invalid");
  }
  const ep = /** @type {FinalizerEndpoint} */ ({ host, port });
  if (sni) {
    ep.tlsServerName = sni;
  }
  return ep;
}

/**
 * @param {FinalizerEndpoint} ep
 * @param {Record<string, string | undefined>} [env]
 */
export function buildFinalizerHTTPSOrigin(ep, env = {}) {
  const scheme = envFirst(env, ["FINALIZER_SCHEME", "finalizer_scheme"]) || "https";
  if (scheme !== "https" && scheme !== "http") {
    throw new Error("FINALIZER_SCHEME invalid");
  }
  const path = envFirst(env, ["FINALIZER_STREAM_PATH", "finalizer_stream_path"]) || "/stream";
  if (!path.startsWith("/")) {
    throw new Error("FINALIZER_STREAM_PATH must start with /");
  }
  return `${scheme}://${ep.host}:${ep.port}${path}`;
}

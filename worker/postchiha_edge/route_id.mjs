const ROUTE_RE = /^[A-Za-z][A-Za-z0-9_-]{1,63}$/;
const LOCATOR_WORDS = ["finalizer", "upstream", "origin", "host", "port", "http", "https"];

/**
 * Route IDs are opaque labels, not hostnames, IPs, URLs, or ports.
 * Keep in sync with internal/postchiha/route.go and internal/config validation.
 * @param {string} route
 * @returns {string}
 */
export function assertOpaqueRouteId(route) {
  const r = String(route ?? "").trim();
  if (!r) {
    throw new Error("missing edge route id");
  }
  if (!ROUTE_RE.test(r)) {
    throw new Error("invalid edge route id shape");
  }
  if (/[.:/\\]/.test(r)) {
    throw new Error("edge route id must not resemble a locator");
  }
  const lc = r.toLowerCase();
  for (const word of LOCATOR_WORDS) {
    if (lc.includes(word)) {
      throw new Error("edge route id must be opaque");
    }
  }
  return r;
}

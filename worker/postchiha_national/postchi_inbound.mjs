import { assertOpaqueRouteId } from "./route_id.mjs";
/** @typedef {{ get(name: string): string | null; forEach?(fn: (value: string, key: string) => void): void }} HeaderLike */

/** Header names that must never carry a finalizer locator on laptop→national or national→edge segments. */
export const FORBIDDEN_FINALIZER_LOCATOR_HEADERS = Object.freeze([
  "falafel-finalizer",
  "finalizer-host",
  "finalizer-ip",
  "finalizer-port",
  "finalizer-url",
  "finalizer-tls-server-name",
  "finalizer-sni",
]);

const FORBIDDEN_SET = new Set(FORBIDDEN_FINALIZER_LOCATOR_HEADERS);

/**
 * @param {string} lc lowercased header name
 * @returns {boolean}
 */
function isForbiddenHeaderName(lc) {
  if (FORBIDDEN_SET.has(lc)) {
    return true;
  }
  if (lc.startsWith("x-finalizer-")) {
    return true;
  }
  // extension points that smuggle locators (e.g. x-proxy-finalizer-host)
  if (/^x-[\w-]*finalizer(-|$)/.test(lc)) {
    return true;
  }
  return false;
}

/**
 * Ensures laptop→national traffic carries no finalizer locator headers.
 * When `forEach` is available (Fetch API Headers), every present header is scanned.
 * @param {HeaderLike} headers
 * @returns {{ edgeRoute: string }}
 */
export function assertPostchiInboundHeaders(headers) {
  if (typeof headers.forEach === "function") {
    headers.forEach((value, key) => {
      if (String(value ?? "").trim() === "") {
        return;
      }
      const lc = String(key).trim().toLowerCase();
      if (isForbiddenHeaderName(lc)) {
        throw new Error("forbidden inbound header: finalizer locator must not reach national worker");
      }
    });
  } else {
    for (const name of FORBIDDEN_SET) {
      if ((headers.get(name) ?? "").trim() !== "") {
        throw new Error("forbidden inbound header: finalizer locator must not reach national worker");
      }
    }
  }
  const edgeRoute = assertOpaqueRouteId(headers.get("falafel-edge-route") ?? "");
  return { edgeRoute };
}

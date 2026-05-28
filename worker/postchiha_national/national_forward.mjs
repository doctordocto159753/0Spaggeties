import { assertPostchiInboundHeaders } from "./postchi_inbound.mjs";

/**
 * Headers the national Worker may propagate toward edge. Everything else is dropped
 * so client-supplied smuggled locators cannot be forwarded by accident.
 * @type {readonly string[]}
 */
export const NATIONAL_TO_EDGE_HEADER_ALLOWLIST = Object.freeze([
  "content-type",
  "cache-control",
  "falafel-envelope-version",
  "falafel-chain",
  "falafel-edge-route",
]);

const ALLOW = new Set(NATIONAL_TO_EDGE_HEADER_ALLOWLIST);

/**
 * Builds headers for national→edge `fetch()` after validating the inbound laptop request.
 * @param {import("./postchi_inbound.mjs").HeaderLike} inbound
 * @returns {Record<string, string>}
 */
export function buildNationalToEdgeHeaders(inbound) {
  const { edgeRoute } = assertPostchiInboundHeaders(inbound);
  /** @type {Record<string, string>} */
  const out = {};
  if (typeof inbound.forEach === "function") {
    inbound.forEach((value, key) => {
      const lc = String(key).trim().toLowerCase();
      if (!ALLOW.has(lc)) {
        return;
      }
      const v = String(value ?? "").trim();
      if (v !== "") {
        out[lc] = v;
      }
    });
  } else {
    for (const name of ALLOW) {
      const v = inbound.get(name);
      if (v != null && String(v).trim() !== "") {
        out[name] = String(v).trim();
      }
    }
  }
  out["falafel-edge-route"] = edgeRoute;
  return out;
}

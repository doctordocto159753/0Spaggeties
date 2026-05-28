import { FORBIDDEN_FINALIZER_LOCATOR_HEADERS } from "../postchiha_national/postchi_inbound.mjs";

/** @typedef {{ get(name: string): string | null; forEach?(fn: (value: string, key: string) => void): void }} HeaderLike */

const FORBIDDEN_SET = new Set(FORBIDDEN_FINALIZER_LOCATOR_HEADERS.map((s) => s.toLowerCase()));

/**
 * Edge must reject any client-supplied attempt to steer the outbound hop via headers.
 * @param {HeaderLike} headers incoming request.headers
 */
export function assertEdgeInboundNoClientLocatorHeaders(headers) {
  if (typeof headers.forEach !== "function") {
    throw new Error("edge guard requires iterable headers (Fetch API Headers)");
  }
  headers.forEach((value, key) => {
    if (String(value ?? "").trim() === "") {
      return;
    }
    const lc = String(key).trim().toLowerCase();
    if (FORBIDDEN_SET.has(lc)) {
      throw new Error("forbidden edge inbound header resembling finalizer locator");
    }
    if (lc.startsWith("finalizer-") || lc.includes("finalizer-host") || lc.includes("finalizer-port")) {
      throw new Error("forbidden edge inbound header resembling finalizer locator");
    }
  });
}

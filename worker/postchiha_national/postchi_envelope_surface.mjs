/**
 * Lightweight structural guard: national should not need the inner key, but it can
 * reject obviously wrong outer JSON before AEAD verification in the full Worker.
 *
 * @param {unknown} obj
 */
export function assertOuterEnvelopeSurfaceNoLocatorFields(obj) {
  if (obj == null || typeof obj !== "object" || Array.isArray(obj)) {
    throw new Error("outer envelope must be a JSON object");
  }
  for (const k of Object.keys(obj)) {
    const kl = k.toLowerCase();
    if (kl.includes("finalizer")) {
      throw new Error("outer envelope must not surface finalizer-related field names");
    }
  }
  const o = /** @type {Record<string, unknown>} */ (obj);
  if (o.v !== 2) {
    throw new Error("unsupported outer envelope version");
  }
  const rid = o.edge_route_id;
  if (typeof rid !== "string" || rid.trim() === "") {
    throw new Error("outer envelope requires non-empty edge_route_id");
  }
}

/**
 * Parses the first JSON object after a 4-byte big-endian length prefix (Falafel postchi framing).
 * @param {Uint8Array} buf
 */
export function parseLengthPrefixedOuterJson(buf) {
  if (buf.length < 4) {
    throw new Error("buffer too short for length prefix");
  }
  const len = (buf[0] << 24) | (buf[1] << 16) | (buf[2] << 8) | buf[3];
  if (len <= 0 || 4 + len > buf.length) {
    throw new Error("invalid outer envelope length");
  }
  const jsonBytes = buf.subarray(4, 4 + len);
  const text = new TextDecoder("utf-8", { fatal: true }).decode(jsonBytes);
  return JSON.parse(text);
}

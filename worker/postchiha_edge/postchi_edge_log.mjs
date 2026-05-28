import { createHash } from "node:crypto";

/**
 * Emit only stable hashes/fingerprints for logs — never emit raw FINALIZER_HOST in messages.
 *
 * @param {string} host
 * @param {number} port
 * @param {string} [tlsServerName]
 */
export function finalizerBindFingerprint(host, port, tlsServerName = "") {
  const h = createHash("sha256");
  h.update("v1|");
  h.update(String(host));
  h.update("|");
  h.update(String(port));
  h.update("|");
  h.update(String(tlsServerName));
  const hex = h.digest("hex");
  return { fingerprint: `sha256:${hex.slice(0, 40)}`, logPrefix: `finalizer_bind_fpr=${hex.slice(0, 16)}` };
}

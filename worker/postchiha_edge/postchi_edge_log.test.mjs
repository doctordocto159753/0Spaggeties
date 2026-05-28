import test from "node:test";
import assert from "node:assert/strict";
import { finalizerBindFingerprint } from "./postchi_edge_log.mjs";

test("log fingerprint does not embed raw host substring for typical host", () => {
  const secretHost = "fz-prod.internal.example";
  const { logPrefix, fingerprint } = finalizerBindFingerprint(secretHost, 443, "sni.example");
  assert.ok(fingerprint.startsWith("sha256:"));
  assert.ok(!logPrefix.includes(secretHost));
  assert.ok(!fingerprint.includes(secretHost));
});

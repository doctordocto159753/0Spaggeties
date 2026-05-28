import test from "node:test";
import assert from "node:assert/strict";
import { buildNationalToEdgeHeaders } from "./national_forward.mjs";

/** @param {Record<string, string>} m */
function hdr(m) {
  return {
    get(name) {
      const k = name.toLowerCase();
      for (const [key, val] of Object.entries(m)) {
        if (key.toLowerCase() === k) {
          return val;
        }
      }
      return null;
    },
    forEach(fn) {
      for (const [key, val] of Object.entries(m)) {
        fn(val, key);
      }
    },
  };
}

test("national to edge headers are allowlisted and omit smuggled locators", () => {
  const out = buildNationalToEdgeHeaders(
    hdr({
      "Falafel-Edge-Route": "r1",
      "Falafel-Envelope-Version": "2",
      "Falafel-Chain": "cf-primary",
      "Content-Type": "application/octet-stream",
      "X-Evil": "evil",
      "X-Forwarded-Host": "attacker.example",
    }),
  );
  assert.equal(out["falafel-edge-route"], "r1");
  assert.equal(out["falafel-envelope-version"], "2");
  assert.equal(out["falafel-chain"], "cf-primary");
  assert.equal(out["content-type"], "application/octet-stream");
  assert.equal(out["x-evil"], undefined);
});

test("national to edge rejects when inbound violated before forward", () => {
  assert.throws(
    () =>
      buildNationalToEdgeHeaders(
        hdr({
          "Falafel-Edge-Route": "r1",
          "Finalizer-Port": "443",
        }),
      ),
    /forbidden/,
  );
});

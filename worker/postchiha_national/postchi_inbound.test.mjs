import test from "node:test";
import assert from "node:assert/strict";
import { assertPostchiInboundHeaders } from "./postchi_inbound.mjs";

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

test("accepts opaque edge route without finalizer header", () => {
  const out = assertPostchiInboundHeaders(hdr({ "Falafel-Edge-Route": "opaque-route-1" }));
  assert.equal(out.edgeRoute, "opaque-route-1");
});

test("rejects legacy finalizer locator header", () => {
  assert.throws(
    () =>
      assertPostchiInboundHeaders(
        hdr({
          "Falafel-Edge-Route": "r1",
          "Falafel-Finalizer": "10.0.0.1:443",
        }),
      ),
    /forbidden/,
  );
});

test("rejects Finalizer-Host style locator headers", () => {
  assert.throws(
    () =>
      assertPostchiInboundHeaders(
        hdr({
          "Falafel-Edge-Route": "r1",
          "Finalizer-Host": "evil.example.com",
        }),
      ),
    /forbidden/,
  );
});

test("rejects x-finalizer-host extension header", () => {
  assert.throws(
    () =>
      assertPostchiInboundHeaders(
        hdr({
          "Falafel-Edge-Route": "r1",
          "X-Finalizer-Host": "evil.example.com",
        }),
      ),
    /forbidden/,
  );
});

test("requires Falafel-Edge-Route", () => {
  assert.throws(() => assertPostchiInboundHeaders(hdr({})), /missing/);
});

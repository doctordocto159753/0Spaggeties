import test from "node:test";
import assert from "node:assert/strict";
import {
  assertOuterEnvelopeSurfaceNoLocatorFields,
  parseLengthPrefixedOuterJson,
} from "./postchi_envelope_surface.mjs";

test("reject outer envelope JSON that surfaces finalizer field names", () => {
  assert.throws(
    () => assertOuterEnvelopeSurfaceNoLocatorFields({ v: 2, edge_route_id: "r", finalizer_host: "x" }),
    /finalizer/,
  );
});

test("parse length prefixed sample matches surface rules", () => {
  const inner = '{"v":2,"edge_route_id":"de-primary","chain_id":"c","nonce":"QQ==","inner":"AQ=="}';
  const enc = new TextEncoder().encode(inner);
  const buf = new Uint8Array(4 + enc.length);
  buf[0] = (enc.length >> 24) & 255;
  buf[1] = (enc.length >> 16) & 255;
  buf[2] = (enc.length >> 8) & 255;
  buf[3] = enc.length & 255;
  buf.set(enc, 4);
  const obj = parseLengthPrefixedOuterJson(buf);
  assertOuterEnvelopeSurfaceNoLocatorFields(obj);
});

import test from "node:test";
import assert from "node:assert/strict";
import { assertEdgeInboundNoClientLocatorHeaders } from "./postchi_edge_inbound.mjs";

test("reject client supplied Finalizer-Host on edge", () => {
  const h = new Headers();
  h.set("Finalizer-Host", "evil");
  assert.throws(() => assertEdgeInboundNoClientLocatorHeaders(h), /forbidden/);
});

test("accept request with only safe metadata", () => {
  const h = new Headers();
  h.set("Falafel-Edge-Route", "r1");
  h.set("Content-Type", "application/octet-stream");
  assert.doesNotThrow(() => assertEdgeInboundNoClientLocatorHeaders(h));
});

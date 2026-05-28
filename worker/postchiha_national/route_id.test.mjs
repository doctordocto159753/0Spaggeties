import test from "node:test";
import assert from "node:assert/strict";
import { assertOpaqueRouteId } from "./route_id.mjs";

test("accepts opaque route ids", () => {
  assert.equal(assertOpaqueRouteId("de-primary"), "de-primary");
  assert.equal(assertOpaqueRouteId("r1"), "r1");
  assert.equal(assertOpaqueRouteId("route_01"), "route_01");
});

test("rejects locator-like route ids", () => {
  for (const bad of ["178.162.253.217", "finalizer.example.com", "https://x", "x:443", "finalizer-route", "host1"]) {
    assert.throws(() => assertOpaqueRouteId(bad), /edge route id/);
  }
});

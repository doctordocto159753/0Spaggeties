import test from "node:test";
import assert from "node:assert/strict";
import { resolveFinalizerEndpoint, buildFinalizerHTTPSOrigin } from "./postchi_finalizer_env.mjs";

test("FINALIZER_ROUTES selects per opaque id with tls_server_name", () => {
  const ep = resolveFinalizerEndpoint("r1", {
    FINALIZER_ROUTES: JSON.stringify({
      r1: { host: "fz.example", port: 443, tls_server_name: "fz.example" },
    }),
  });
  assert.equal(ep.host, "fz.example");
  assert.equal(ep.port, 443);
  assert.equal(ep.tlsServerName, "fz.example");
});

test("GLOBAL FINALIZER_HOST / FINALIZER_PORT used when routes absent", () => {
  const ep = resolveFinalizerEndpoint("ignored-id", {
    FINALIZER_HOST: "fz2.example",
    FINALIZER_PORT: "8443",
  });
  assert.equal(ep.host, "fz2.example");
  assert.equal(ep.port, 8443);
});

test("FAIL closed when FINALIZER_HOST set but FINALIZER_PORT missing", () => {
  assert.throws(
    () =>
      resolveFinalizerEndpoint("rt", {
        FINALIZER_HOST: "h.example",
      }),
    /FINALIZER_PORT required/,
  );
});

test("FAIL closed when FINALIZER_ROUTES missing route entry", () => {
  assert.throws(
    () =>
      resolveFinalizerEndpoint("missing", {
        FINALIZER_ROUTES: JSON.stringify({ other: { host: "x", port: 443 } }),
      }),
    /missing entry/,
  );
});

test("buildFinalizerHTTPSOrigin never embeds request headers", () => {
  const u = buildFinalizerHTTPSOrigin({ host: "fz.example", port: 443 });
  assert.equal(u, "https://fz.example:443/stream");
});

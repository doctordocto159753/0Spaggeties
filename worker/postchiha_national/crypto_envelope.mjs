import { assertOuterEnvelopeSurfaceNoLocatorFields } from "./postchi_envelope_surface.mjs";

const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder();

function b64ToBytes(s) {
  if (typeof s !== "string") throw new Error("expected base64 string");
  const bin = atob(s);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function u64be(n) {
  const out = new Uint8Array(8);
  const v = BigInt(n);
  for (let i = 7; i >= 0; i--) out[7 - i] = Number((v >> BigInt(i * 8)) & 255n);
  return out;
}

function concat(parts) {
  const total = parts.reduce((n, p) => n + p.length, 0);
  const out = new Uint8Array(total);
  let off = 0;
  for (const p of parts) { out.set(p, off); off += p.length; }
  return out;
}

function utf8(s) { return textEncoder.encode(String(s ?? "")); }

function outerAAD(env, innerBytes) {
  return concat([
    Uint8Array.of(Number(env.v ?? env.Version ?? 0)),
    u64be(env.ts),
    u64be(env.exp),
    utf8(env.chain_id), Uint8Array.of(0),
    utf8(env.tracking_id), Uint8Array.of(0),
    utf8(env.edge_hint ?? ""), Uint8Array.of(0),
    utf8(env.edge_route_id ?? ""), Uint8Array.of(0),
    innerBytes,
  ]);
}

async function importAESGCMKey(secret) {
  const digest = await crypto.subtle.digest("SHA-256", textEncoder.encode(secret));
  return crypto.subtle.importKey("raw", digest, "AES-GCM", false, ["decrypt"]);
}

/** @param {Uint8Array} buf */
export function parseFrame(buf) {
  if (buf.length < 4) throw new Error("missing envelope frame");
  const n = (buf[0] << 24) | (buf[1] << 16) | (buf[2] << 8) | buf[3];
  if (n <= 0 || n > 1024 * 1024) throw new Error("invalid envelope frame length");
  if (buf.length < 4 + n) throw new Error("partial envelope frame");
  const body = buf.slice(4, 4 + n);
  const env = JSON.parse(textDecoder.decode(body));
  assertOuterEnvelopeSurfaceNoLocatorFields(env);
  return { env, frameLength: n, frameBytes: buf.slice(0, 4 + n) };
}

/**
 * Reads the first length-prefixed envelope from a request body while preserving
 * the rest of the stream for forwarding.
 * @param {ReadableStream<Uint8Array>} body
 */
export async function readEnvelopeAndRebuildBody(body) {
  if (!body) throw new Error("request body required");
  const reader = body.getReader();
  const chunks = [];
  let total = 0;
  let frame;
  while (!frame) {
    const { value, done } = await reader.read();
    if (done) throw new Error("body ended before envelope frame");
    const chunk = value instanceof Uint8Array ? value : new Uint8Array(value);
    chunks.push(chunk);
    total += chunk.length;
    if (total > 1024 * 1024 + 4) throw new Error("envelope frame too large");
    const joined = concat(chunks);
    if (joined.length >= 4) {
      const n = (joined[0] << 24) | (joined[1] << 16) | (joined[2] << 8) | joined[3];
      if (n <= 0 || n > 1024 * 1024) throw new Error("invalid envelope frame length");
      if (joined.length >= 4 + n) {
        frame = parseFrame(joined);
        const leftover = joined.slice(4 + n);
        const rebuilt = new ReadableStream({
          async start(controller) {
            controller.enqueue(frame.frameBytes);
            if (leftover.length) controller.enqueue(leftover);
            try {
              for (;;) {
                const { value, done } = await reader.read();
                if (done) break;
                controller.enqueue(value instanceof Uint8Array ? value : new Uint8Array(value));
              }
              controller.close();
            } catch (e) {
              controller.error(e);
            } finally {
              reader.releaseLock();
            }
          },
          cancel(reason) {
            return reader.cancel(reason);
          },
        });
        return { env: frame.env, body: rebuilt };
      }
    }
  }
  throw new Error("unreachable");
}

/**
 * Verifies the Go-generated OuterEnvelope AEAD tag without decrypting inner.
 * @param {Record<string, any>} env
 * @param {string} secret
 */
export async function verifyOuterEnvelope(env, secret) {
  if (!secret || String(secret).trim() === "") throw new Error("outer secret required");
  if (!env || env.v !== 2) throw new Error("bad envelope version");
  assertOuterEnvelopeSurfaceNoLocatorFields(env);
  const now = Math.floor(Date.now() / 1000);
  const skew = Number.parseInt(String(globalThis.FALAFEL_ALLOWED_SKEW_SECONDS ?? "10"), 10);
  if (!Number.isSafeInteger(env.ts) || !Number.isSafeInteger(env.exp)) throw new Error("bad envelope time");
  if (env.ts > now + (Number.isFinite(skew) ? skew : 10)) throw new Error("future envelope");
  if (env.exp <= now) throw new Error("expired envelope");
  const nonce = b64ToBytes(env.nonce);
  const inner = b64ToBytes(env.inner);
  const tag = b64ToBytes(env.outer_tag);
  const key = await importAESGCMKey(String(secret));
  const aad = outerAAD(env, inner);
  const plain = new Uint8Array(await crypto.subtle.decrypt({ name: "AES-GCM", iv: nonce, additionalData: aad, tagLength: 128 }, key, tag));
  if (plain.length !== 1 || plain[0] !== 0) throw new Error("bad outer tag");
  return true;
}

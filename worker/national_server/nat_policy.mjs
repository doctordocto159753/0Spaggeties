/**
 * Pure helper module (no Workers globals). Imported by worker.example.js and tests.
 */

const LOCALHOST_NAMES = new Set([
  'localhost',
  'local',
]);

/**
 * Parses ALLOWED_PORTS from env-style string ("80,443") into a Set.
 */
export function parseAllowedPortsString(raw, fallbackCsv = '80,443') {
  const s = typeof raw === 'string' && raw.trim() !== '' ? raw.trim() : fallbackCsv;
  const set = new Set();
  for (const seg of s.split(',')) {
    const n = parseInt(seg.trim(), 10);
    if (Number.isInteger(n) && n > 0 && n <= 65535) {
      set.add(n);
    }
  }
  return set;
}

/** Port allow-list from Workers env wrapper. Prefer env.ALLOWED_PORTS. */
export function allowedPortsFromEnv(env, globalCsv) {
  const raw =
    (env && typeof env.ALLOWED_PORTS === 'string' ? env.ALLOWED_PORTS.trim() : '') ||
    globalCsv ||
    '80,443';
  const set = parseAllowedPortsString(raw, '80,443');
  return set.size > 0 ? set : new Set([80, 443]);
}

function ipv4Parts(host) {
  const m =
    /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (!m) {
    return null;
  }
  const p = [+m[1], +m[2], +m[3], +m[4]];
  if (p.some((n) => n > 255)) {
    return null;
  }
  return p;
}

/**
 * IPv4 / hostname policy: reject SSRF primitives. Hostnames outside IP/literal checks
 * are allowed only after localhost-style blocking (no DNS resolver on Workers guarantees).
 */
export function isForbiddenTargetHost(hostRaw) {
  const host = String(hostRaw ?? '').trim();
  if (!host) {
    return true;
  }
  const lower = host.toLowerCase();
  // IPv6 / bracket literals / host:port strings: connect({hostname}) is IPv4/hostname-oriented; fail closed.
  if (lower.startsWith('[') || host.includes(':')) {
    return true;
  }
  const ip = ipv4Parts(host);
  if (ip) {
    const [a, b] = ip;
    if (a === 0 || a === 127) return true;
    if (a === 10) return true;
    if (a === 172 && b >= 16 && b <= 31) return true;
    if (a === 192 && b === 168) return true;
    if (a === 169 && b === 254) return true;
    // Multicast and reserved-ish 224+/240+
    if (a >= 224) return true;
    return false;
  }
  if (LOCALHOST_NAMES.has(lower)) return true;
  if (lower.endsWith('.localhost')) return true;
  if (lower.endsWith('.local')) return true;
  return false;
}

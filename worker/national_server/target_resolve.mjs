/**
 * SSRF-safe targets: literals classified; hostname → DNS-over-HTTPS;
 * every answer validated; connect uses a chosen IP literal, not the hostname string.
 * @typedef {{ fetchDns?: typeof fetch }} ResolveDeps
 */

const DOH = 'https://cloudflare-dns.com/dns-query';
const LABEL_RE =
  /^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*\.?$/;

/** @param {unknown} env */
export function parseAllowedTargetDomains(env) {
  const raw =
    env && typeof env.ALLOWED_TARGET_DOMAINS === 'string'
      ? env.ALLOWED_TARGET_DOMAINS.trim()
      : '';
  if (!raw) return [];
  return raw
    .split(',')
    .map((s) => s.trim().toLowerCase())
    .filter(Boolean);
}

/** Empty list: no hostname filter beyond safety. Patterns: exact or `*.suffix`. */
export function hostnameMatchesDomainAllowlist(hostname, patterns) {
  if (!patterns || patterns.length === 0) return true;
  const h = hostname.trim().toLowerCase().replace(/\.$/, '');
  if (!h) return false;
  for (const p of patterns) {
    const pat = p.replace(/\.$/, '');
    if (pat.startsWith('*.') && pat.length > 2) {
      const suf = pat.slice(2);
      if (h === suf || h.endsWith('.' + suf)) return true;
    } else if (h === pat) {
      return true;
    }
  }
  return false;
}

/** @returns {readonly [number,number,number,number] | null} */
export function parseIPv4Dotted(s) {
  const m =
    /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(String(s ?? '').trim());
  if (!m) return null;
  const p = [+m[1], +m[2], +m[3], +m[4]];
  if (!p.every((n) => Number.isInteger(n) && n >= 0 && n <= 255)) return null;
  return /** @type {const} */ (p);
}

/** @param {readonly [number,number,number,number]} ip */
export function ipv4Forbidden(ip) {
  const [a, b, c, d] = ip;
  if (a === 0 && b === 0 && c === 0 && d === 0) return true;
  if (a === 127) return true;
  if (a === 10) return true;
  if (a === 172 && b >= 16 && b <= 31) return true;
  if (a === 192 && b === 168) return true;
  if (a === 169 && b === 254) return true;
  if (a >= 224) return true;
  if (a === 255 && b === 255 && c === 255 && d === 255) return true;
  return false;
}

function stripIpv6Zone(s) {
  const i = s.indexOf('%');
  return i >= 0 ? s.slice(0, i) : s;
}

function ipv6LeadingHextet(norm) {
  const s = stripIpv6Zone(norm.trim())
    .replace(/^\[(.+)]$/i, '$1')
    .toLowerCase();
  const parts = s.split('::');
  const leftChunks = parts[0] ? parts[0].split(':').filter(Boolean) : [];
  if (leftChunks.length > 0) {
    const h = leftChunks[0];
    return /^[0-9a-f]{1,4}$/.test(h) ? h : null;
  }
  const right = parts[1] ?? '';
  const firstRight = right.split(':').find(Boolean);
  if (!firstRight) return null;
  return /^[0-9a-f]{1,4}$/.test(firstRight) ? firstRight : null;
}

export function ipv6TextForbidden(norm) {
  const s =
    stripIpv6Zone(norm.trim()).replace(/^\[(.+)]$/i, '$1').toLowerCase();
  if (!s.includes(':')) return true;
  if (!/^[\da-f:]+$/i.test(s)) return true;
  if (s === '::') return true;
  if (s === '::1') return true;

  const dottail = /\.([0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3})$/.exec(
    s,
  );
  if (dottail?.[1]) {
    const p = parseIPv4Dotted(dottail[1]);
    if (!p || ipv4Forbidden(p)) return true;
  }

  const mapped = /::ffff:(\d{1,3}(?:\.\d{1,3}){3})$/i.exec(s);
  if (mapped?.[1]) {
    const p = parseIPv4Dotted(mapped[1]);
    if (p && ipv4Forbidden(p)) return true;
    if (p) return false;
  }

  const h0 = ipv6LeadingHextet(s);
  if (!h0) return true;
  const n = parseInt(h0, 16);
  if (!Number.isFinite(n)) return true;
  if ((n >>> 8) === 0xff) return true;
  if (n >= 0xfe80 && n <= 0xfebf) return true;
  if (n >= 0xfc00 && n <= 0xfdff) return true;
  return false;
}

function isForbiddenPlainHostname(h) {
  const l = h.trim().toLowerCase().replace(/\.$/, '');
  if (!l) return true;
  if (l === 'localhost' || l.endsWith('.localhost')) return true;
  if (l === 'local' || l.endsWith('.local')) return true;
  if (!LABEL_RE.test(l)) return true;
  return false;
}

/**
 * @param {string} name
 * @param {'A'|'AAAA'} qtype
 * @param {typeof fetch} fetchDns
 */
async function dnsQueryOnce(name, qtype, fetchDns) {
  const u = new URL(DOH);
  u.searchParams.set('name', name);
  u.searchParams.set('type', qtype);
  const r = await fetchDns(u, { headers: { accept: 'application/dns-json' } });
  if (!r.ok) {
    return { Status: 2, Answer: [] };
  }
  return r.json();
}

async function gatherIPsFromName(name0, fetchDns) {
  const name = String(name0)
    .trim()
    .toLowerCase()
    .replace(/\.$/, '');
  const v4 = new Set();
  const v6 = new Set();

  let cur = name;
  for (let depth = 0; depth < 16; depth++) {
    const [ra, raaa] = await Promise.all([
      dnsQueryOnce(cur, 'A', fetchDns),
      dnsQueryOnce(cur, 'AAAA', fetchDns),
    ]);
    if (ra.Status === 2 || raaa.Status === 2) {
      return { err: 'dns_fail' };
    }
    if (
      (ra.Status !== 0 && ra.Status !== 3) ||
      (raaa.Status !== 0 && raaa.Status !== 3)
    ) {
      return { err: 'dns_fail' };
    }
    if (ra.Status === 3 && raaa.Status === 3) {
      return { err: 'nxdomain' };
    }
    let cname = null;
    for (const ans of ra.Answer ?? []) {
      if (ans.type === 5)
        cname = String(ans.data).replace(/\.$/, '').toLowerCase();
      if (ans.type === 1) v4.add(String(ans.data));
    }
    for (const ans of raaa.Answer ?? []) {
      if (ans.type === 5)
        cname = String(ans.data).replace(/\.$/, '').toLowerCase();
      if (ans.type === 28) v6.add(String(ans.data).toLowerCase());
    }
    if (v4.size > 0 || v6.size > 0) {
      return { v4: [...v4].sort(), v6: [...v6].sort() };
    }
    if (cname) {
      cur = cname;
      continue;
    }
    return { err: 'no_answer' };
  }
  return { err: 'no_answer' };
}

/** @returns {Promise<{ ok: true, connectHostname: string } | { ok: false }>} */
export async function resolveAuthorizedConnectHost(hostRaw, env, deps = {}) {
  const fetchDns = deps.fetchDns ?? globalThis.fetch;
  if (typeof fetchDns !== 'function') return { ok: false };

  const host = String(hostRaw ?? '').trim();
  if (!host) return { ok: false };

  const domains = parseAllowedTargetDomains(env);

  const v4lit = parseIPv4Dotted(host);
  if (v4lit) {
    if (ipv4Forbidden(v4lit)) return { ok: false };
    return {
      ok: true,
      connectHostname: `${v4lit[0]}.${v4lit[1]}.${v4lit[2]}.${v4lit[3]}`,
    };
  }

  if (host.includes(':') || host.startsWith('[')) {
    if (ipv6TextForbidden(host)) return { ok: false };
    const canon = stripIpv6Zone(host.trim())
      .replace(/^\[(.+)]$/i, '$1')
      .toLowerCase();
    return { ok: true, connectHostname: canon };
  }

  if (isForbiddenPlainHostname(host)) return { ok: false };
  if (!hostnameMatchesDomainAllowlist(host, domains)) return { ok: false };

  const out = await gatherIPsFromName(host, fetchDns);
  if (out.err || !('v4' in out)) return { ok: false };
  if (out.v4.length === 0 && out.v6.length === 0) return { ok: false };

  for (const ip of out.v4) {
    const p = parseIPv4Dotted(ip);
    if (!p || ipv4Forbidden(p)) return { ok: false };
  }
  for (const ip of out.v6) {
    if (ipv6TextForbidden(ip)) return { ok: false };
  }

  if (out.v4.length > 0) return { ok: true, connectHostname: out.v4[0] };
  return { ok: true, connectHostname: out.v6[0] };
}

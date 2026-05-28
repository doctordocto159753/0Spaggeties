const MHR_DEFAULT_TICKET_TTL_SECONDS = 30;
const MHR_DEFAULT_ALLOWED_PORTS = '80,443';
const MHR_TICKET_AUDIENCE = 'mhr-worker';
const MHR_MODE_BOOTSTRAP_WORKER = 'bootstrap_worker';
const MHR_MODE_LEGACY_GAS_JSON = 'legacy_gas_json';
const MHR_MODE_RAW_TCP_BOOTSTRAP = 'raw_tcp_bootstrap';
const MHR_RAW_TCP_NOTE = 'raw_tcp_is_not_carried_by_apps_script';

function doPost(e) {
  try {
    const request = parseJsonBody_(e);
    const props = PropertiesService.getScriptProperties();
    const authKey = props.getProperty('MHR_AUTH_KEY') || '';
    const ticketSecret = props.getProperty('MHR_TICKET_SECRET') || '';

    if (!authKey || !ticketSecret) {
      return errorResponse_(500);
    }
    if (!request || request.auth_key !== authKey) {
      return errorResponse_(403);
    }
    if (request.mode === MHR_MODE_BOOTSTRAP_WORKER) {
      return handleBootstrap_(request, props, ticketSecret);
    }
    if (request.mode === MHR_MODE_LEGACY_GAS_JSON) {
      return handleLegacyGasJson_(request, props);
    }
    if (request.mode === MHR_MODE_RAW_TCP_BOOTSTRAP) {
      return handleRawTcpBootstrap_(request, props, ticketSecret);
    }
    return errorResponse_(400);
  } catch (err) {
    return errorResponse_(500);
  }
}

function handleBootstrap_(request, props, ticketSecret) {
  const targetHost = String(request.target_host || '').trim();
  const targetPort = Number(request.target_port);
  if (!isAllowedTarget_(targetHost, targetPort, props)) {
    return errorResponse_(403);
  }
  const ttl = ticketTTL_(props);
  const ticket = issueTicket_(targetHost, targetPort, MHR_MODE_BOOTSTRAP_WORKER, ttl, ticketSecret, {});
  return jsonResponse_({ ticket: ticket, expires_in: ttl }, 200);
}

function handleRawTcpBootstrap_(request, props, ticketSecret) {
  const targetHost = String(request.target_host || '').trim();
  const targetPort = Number(request.target_port);
  const carrier = String(request.preferred_carrier || 'telebridge').trim();
  if (!isAllowedTarget_(targetHost, targetPort, props) || ['telebridge', 'worker_stream'].indexOf(carrier) === -1) {
    return errorResponse_(403);
  }
  const ttl = ticketTTL_(props);
  const ticket = issueTicket_(targetHost, targetPort, MHR_MODE_RAW_TCP_BOOTSTRAP, ttl, ticketSecret, { carrier: carrier });
  return jsonResponse_({ ticket: ticket, carrier: carrier, expires_in: ttl, note: MHR_RAW_TCP_NOTE }, 200);
}

function handleLegacyGasJson_(request, props) {
  const legacy = request.request || {};
  const method = String(legacy.method || 'GET').trim().toUpperCase();
  if (allowedMethods_(props).indexOf(method) === -1) {
    return errorResponse_(403);
  }
  const url = String(legacy.url || '').trim();
  if (!isAllowedLegacyUrl_(url, props)) {
    return errorResponse_(403);
  }
  const maxBody = numberProp_(props, 'MHR_LEGACY_MAX_BODY_BYTES', 262144, 0, 1048576);
  const bodyBytes = legacy.body_base64 ? decodeBody_(String(legacy.body_base64)) : [];
  if (bodyBytes.length > maxBody) {
    return errorResponse_(413);
  }
  const params = {
    method: method,
    muteHttpExceptions: true,
    followRedirects: false,
    headers: sanitizeRequestHeaders_(legacy.headers || {})
  };
  if (method !== 'GET' && method !== 'HEAD' && bodyBytes.length > 0) {
    params.payload = bodyBytes;
  }
  const response = UrlFetchApp.fetch(url, params);
  const responseBytes = response.getContent();
  const maxResponse = numberProp_(props, 'MHR_LEGACY_MAX_RESPONSE_BYTES', 1048576, 1, 5242880);
  const truncated = responseBytes.length > maxResponse;
  const limited = truncated ? responseBytes.slice(0, maxResponse) : responseBytes;
  return jsonResponse_({
    status: response.getResponseCode(),
    headers: sanitizeResponseHeaders_(response.getHeaders()),
    body_base64: Utilities.base64EncodeWebSafe(limited).replace(/=+$/g, ''),
    truncated: truncated
  }, 200);
}

function issueTicket_(targetHost, targetPort, mode, ttl, ticketSecret, extra) {
  const now = Math.floor(Date.now() / 1000);
  const payload = {
    target_host: targetHost,
    target_port: targetPort,
    issued_at: now,
    expires_at: now + ttl,
    nonce: Utilities.getUuid(),
    mode: mode,
    audience: MHR_TICKET_AUDIENCE
  };
  Object.keys(extra || {}).sort().forEach(function (key) {
    payload[key] = extra[key];
  });
  return signTicket_(payload, ticketSecret);
}

function parseJsonBody_(e) {
  if (!e || !e.postData || !e.postData.contents) {
    return null;
  }
  try {
    return JSON.parse(e.postData.contents);
  } catch (err) {
    return null;
  }
}

function signTicket_(payload, secret) {
  const payloadJson = canonicalJson_(payload);
  const payloadBytes = Utilities.newBlob(payloadJson).getBytes();
  const signature = Utilities.computeHmacSha256Signature(payloadBytes, secret);
  return base64url_(payloadBytes) + '.' + base64url_(signature);
}

function canonicalJson_(payload) {
  const out = {
    audience: payload.audience,
    expires_at: payload.expires_at,
    issued_at: payload.issued_at,
    mode: payload.mode,
    nonce: payload.nonce,
    target_host: payload.target_host,
    target_port: payload.target_port
  };
  if (payload.carrier) {
    out.carrier = payload.carrier;
  }
  return JSON.stringify(out);
}

function base64url_(bytes) {
  return Utilities.base64EncodeWebSafe(bytes).replace(/=+$/g, '');
}

function ticketTTL_(props) {
  return numberProp_(props, 'MHR_TICKET_TTL_SECONDS', MHR_DEFAULT_TICKET_TTL_SECONDS, 1, 300);
}

function numberProp_(props, name, fallback, min, max) {
  const raw = Number(props.getProperty(name) || fallback);
  if (!Number.isFinite(raw) || raw < min || raw > max) {
    return fallback;
  }
  return Math.floor(raw);
}

function isAllowedTarget_(host, port, props) {
  if (!host || host.length > 253 || !Number.isInteger(port) || port <= 0 || port > 65535) {
    return false;
  }
  const allowedPorts = String(props.getProperty('MHR_ALLOWED_PORTS') || MHR_DEFAULT_ALLOWED_PORTS)
    .split(',')
    .map(function (p) { return Number(String(p).trim()); })
    .filter(function (p) { return Number.isInteger(p); });
  if (allowedPorts.indexOf(port) === -1) {
    return false;
  }
  const lower = host.toLowerCase();
  if (lower === 'localhost' || lower.endsWith('.localhost')) {
    return false;
  }
  if (/[\s/@?#:]/.test(host)) {
    return false;
  }
  if (/^\d+\.\d+\.\d+\.\d+$/.test(host)) {
    return isPublicIPv4_(host);
  }
  if (host.indexOf(':') !== -1) {
    return false;
  }
  return /^[a-z0-9.-]+$/i.test(host);
}

function allowedMethods_(props) {
  return String(props.getProperty('MHR_LEGACY_ALLOWED_METHODS') || 'GET,POST,PUT,DELETE,HEAD')
    .split(',')
    .map(function (m) { return String(m).trim().toUpperCase(); })
    .filter(function (m) { return m; });
}

function allowedSchemes_(props) {
  return String(props.getProperty('MHR_LEGACY_ALLOWED_SCHEMES') || 'http,https')
    .split(',')
    .map(function (s) { return String(s).trim().toLowerCase(); })
    .filter(function (s) { return s; });
}

function isAllowedLegacyUrl_(rawUrl, props) {
  const match = rawUrl.match(/^([a-z][a-z0-9+.-]*):\/\/([^\/?#]+)([\/?#].*)?$/i);
  if (!match) {
    return false;
  }
  const scheme = match[1].toLowerCase();
  if (allowedSchemes_(props).indexOf(scheme) === -1) {
    return false;
  }
  const hostPort = match[2];
  const host = hostPort.replace(/^\[/, '').replace(/\](:\d+)?$/, '').split(':')[0];
  return isAllowedTarget_(host, scheme === 'http' ? 80 : 443, props);
}

function decodeBody_(bodyBase64) {
  try {
    return Utilities.base64DecodeWebSafe(bodyBase64);
  } catch (err) {
    return Utilities.base64Decode(bodyBase64);
  }
}

function sanitizeRequestHeaders_(headers) {
  const out = {};
  Object.keys(headers || {}).forEach(function (name) {
    const lower = String(name).toLowerCase();
    if (['connection', 'proxy-authorization', 'proxy-authenticate', 'transfer-encoding', 'upgrade', 'host', 'content-length'].indexOf(lower) !== -1) {
      return;
    }
    out[name] = String(headers[name]);
  });
  return out;
}

function sanitizeResponseHeaders_(headers) {
  const out = {};
  Object.keys(headers || {}).forEach(function (name) {
    const lower = String(name).toLowerCase();
    if (['set-cookie', 'connection', 'transfer-encoding', 'upgrade'].indexOf(lower) !== -1) {
      return;
    }
    out[name] = String(headers[name]);
  });
  return out;
}

function isPublicIPv4_(host) {
  const parts = host.split('.').map(function (p) { return Number(p); });
  if (parts.length !== 4 || parts.some(function (p) { return !Number.isInteger(p) || p < 0 || p > 255; })) {
    return false;
  }
  const a = parts[0];
  const b = parts[1];
  if (a === 0 || a === 10 || a === 127 || a >= 224) return false;
  if (a === 100 && b >= 64 && b <= 127) return false;
  if (a === 169 && b === 254) return false;
  if (a === 172 && b >= 16 && b <= 31) return false;
  if (a === 192 && b === 168) return false;
  return true;
}

function jsonResponse_(payload, statusCode) {
  const out = ContentService.createTextOutput(JSON.stringify(payload));
  out.setMimeType(ContentService.MimeType.JSON);
  if (typeof out.setStatusCode === 'function') {
    out.setStatusCode(statusCode);
  }
  return out;
}

function errorResponse_(statusCode) {
  return jsonResponse_({ error: 'forbidden' }, statusCode);
}

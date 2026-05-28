let cfg = {};
let profiles = [];
let validationOK = false;
let hasBlocking = true;
let visibleLogs = [];
const knownBlockingWarnings = ['public_socks5_without_auth', 'unsupported_mhr_mode', 'expose_target_headers', 'insecure_tls'];

const api = async (path, options = {}) => {
  const res = await fetch(path, {
    ...options,
    headers: { 'Content-Type': 'application/json', 'X-0Spaggeties-UI-Token': window.UI_TOKEN, ...(options.headers || {}) }
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw Object.assign(new Error(data.error || 'request failed'), { data });
  return data;
};

const get = (path, fallback) => path.reduce((o, k) => (o && o[k] !== undefined ? o[k] : undefined), cfg) ?? fallback;
const set = (path, value) => {
  let o = cfg;
  for (let i = 0; i < path.length - 1; i++) {
    if (!o[path[i]] || typeof o[path[i]] !== 'object') o[path[i]] = {};
    o = o[path[i]];
  }
  o[path[path.length - 1]] = value;
};
const val = id => document.getElementById(id).value.trim();
const checked = id => document.getElementById(id).checked;

async function load() {
  const configRes = await api('/api/config');
  cfg = configRes.config || {};
  profiles = (await api('/api/profiles')).profiles || [];
  renderAll();
  await refreshStatus();
  await validate();
  await refreshEvents();
}

function renderAll() {
  renderProfileCards();
  renderBaseForm();
  renderProfileForm();
}

function renderProfileCards() {
  const active = cfg.active_profile || '';
  document.getElementById('profiles').innerHTML = profiles.map(p => `
    <div class="profile ${p.name === active ? 'active' : ''}" data-profile="${p.name}">
      <strong>${p.display_name || p.name}</strong><span class="badge">${p.stability || 'unknown'}</span>
      <p>${p.description || ''}</p>
      <small>${p.requires_remote_deploy ? 'remote deployment required' : 'local capable'} ${p.requires_mitm ? ' · MITM required' : ''}</small>
    </div>`).join('');
  document.querySelectorAll('.profile').forEach(el => el.onclick = () => {
    cfg.active_profile = el.dataset.profile;
    renderAll();
    validate();
  });
}

function renderBaseForm() {
  document.getElementById('httpEnabled').checked = get(['base','http_connect','enabled'], true);
  document.getElementById('httpHost').value = get(['base','http_connect','host'], get(['base','listen_host'], '127.0.0.1'));
  document.getElementById('httpPort').value = get(['base','http_connect','port'], get(['base','listen_port'], 10808));
  document.getElementById('socksEnabled').checked = get(['base','socks5','enabled'], false);
  document.getElementById('socksHost').value = get(['base','socks5','host'], '127.0.0.1');
  document.getElementById('socksPort').value = get(['base','socks5','port'], 10809);
  document.getElementById('socksAuth').value = get(['base','socks5','auth_mode'], 'none');
  document.getElementById('socksUserEnv').value = get(['base','socks5','username_env'], '');
  document.getElementById('socksPassEnv').value = get(['base','socks5','password_env'], '');
  document.getElementById('publicBindAllowed').checked = get(['base','public_bind_allowed'], false);
}

function collectBaseForm() {
  set(['base','http_connect','enabled'], checked('httpEnabled'));
  set(['base','http_connect','host'], val('httpHost'));
  set(['base','http_connect','port'], Number(val('httpPort')));
  set(['base','listen_host'], val('httpHost'));
  set(['base','listen_port'], Number(val('httpPort')));
  set(['base','socks5','enabled'], checked('socksEnabled'));
  set(['base','socks5','host'], val('socksHost'));
  set(['base','socks5','port'], Number(val('socksPort')));
  set(['base','socks5','auth_mode'], val('socksAuth'));
  set(['base','socks5','username_env'], val('socksUserEnv'));
  set(['base','socks5','password_env'], val('socksPassEnv'));
  set(['base','public_bind_allowed'], checked('publicBindAllowed'));
}

function renderProfileForm() {
  const p = cfg.active_profile || 'cdn_finalizer';
  const root = document.getElementById('profileForm');
  const commonPrivacy = `
    <div class="form-section"><h3>Privacy / DNS</h3><div class="grid">
      <label><input type="checkbox" id="pcEnabled"> Privacy Core enabled</label>
      <label><input type="checkbox" id="pcRequired"> Privacy Core required</label>
      <label>Traffic profile <select id="trafficSelect"><option>low_latency</option><option>browsing</option><option>telegram_like</option><option>bulk</option><option>ai_chat</option><option>custom</option></select></label>
      <label>DNS strategy <input id="dnsStrategyInput"></label>
    </div></div>`;
  if (p === 'cdn_finalizer') {
    root.innerHTML = `<h3>cdn_finalizer</h3><div class="grid">
      <label>finalizer_id <input id="cdnFinalizerID"></label>
      <label>secret env <input id="cdnSecretEnv"></label>
      <label>endpoint dial_addr <input id="cdnDialAddr"></label>
      <label>TLS server name <input id="cdnTLS"></label>
      <label>HTTP authority <input id="cdnAuthority"></label>
      <label>stream path <input id="cdnPath"></label>
      <label><input type="checkbox" id="cdnExposeHeaders"> expose target headers compatibility</label>
    </div>${commonPrivacy}`;
    bindValues({cdnFinalizerID:['profiles','cdn_finalizer','base','finalizer_id'], cdnSecretEnv:['profiles','cdn_finalizer','base','secret_env'], cdnDialAddr:['profiles','cdn_finalizer','base','endpoints',0,'dial_addr'], cdnTLS:['profiles','cdn_finalizer','base','endpoints',0,'tls_server_name'], cdnAuthority:['profiles','cdn_finalizer','base','endpoints',0,'http_authority'], cdnPath:['profiles','cdn_finalizer','base','endpoints',0,'stream_path']});
    document.getElementById('cdnExposeHeaders').checked = get(['profiles','cdn_finalizer','advanced','compat','expose_target_headers'], false);
  } else if (p === 'telebridge') {
    root.innerHTML = `<h3>TeleBridge</h3><div class="grid">
      <label>role <select id="tbRole"><option>client</option><option>relay</option><option>hybrid</option></select></label>
      <label>client SOCKS5 host <input id="tbSocksHost"></label>
      <label>client SOCKS5 port <input id="tbSocksPort" type="number"></label>
      <label>H2 endpoint URL <input id="tbH2"></label>
      <label>WebSocket fallback enabled <input type="checkbox" id="tbWSEnabled"></label>
      <label>WebSocket endpoint URL <input id="tbWS"></label>
      <label>auth key env <input id="tbAuthEnv"></label>
      <label>endpoint rotation strategy <input id="tbRotation"></label>
    </div>${commonPrivacy}`;
    bindValues({tbRole:['profiles','telebridge','role'], tbSocksHost:['profiles','telebridge','client','socks5','host'], tbSocksPort:['profiles','telebridge','client','socks5','port'], tbH2:['profiles','telebridge','carrier','h2','endpoints',0,'url'], tbWS:['profiles','telebridge','carrier','websocket','endpoints',0,'url'], tbAuthEnv:['profiles','telebridge','auth','key_env'], tbRotation:['endpoint_rotation','strategy']});
    document.getElementById('tbWSEnabled').checked = get(['profiles','telebridge','carrier','websocket','enabled'], false);
  } else if (p === 'mhr_bridge') {
    root.innerHTML = `<h3>mhr_bridge</h3><p class="warning">Supported paths: bootstrap_worker and direct_worker. legacy_gas_json and direct_google are unsupported and disabled.</p><div class="grid">
      <label>mode <select id="mhrMode"><option>bootstrap_worker</option><option>direct_worker</option><option disabled>legacy_gas_json (unsupported)</option><option disabled>direct_google (unsupported)</option></select></label>
      <label>google_ip <input id="mhrGoogleIP"></label>
      <label>front_domain <input id="mhrFront"></label>
      <label>gas_host <input id="mhrGasHost"></label>
      <label>script_ids comma-separated <input id="mhrScripts"></label>
      <label>auth_key_env <input id="mhrAuthEnv"></label>
      <label>worker_secret_env <input id="mhrWorkerSecret"></label>
      <label>worker endpoint URL <input id="mhrWorkerURL"></label>
      <label>worker strategy <input id="mhrWorkerStrategy"></label>
      <label><input type="checkbox" id="mhrVerifySSL"> verify_ssl</label>
    </div><p class="info">DNS is profile-controlled. google_ip, front_domain, and gas_host stay separate.</p>`;
    bindValues({mhrMode:['profiles','mhr_bridge','base','mode'], mhrGoogleIP:['profiles','mhr_bridge','base','google_ip'], mhrFront:['profiles','mhr_bridge','base','front_domain'], mhrGasHost:['profiles','mhr_bridge','base','gas_host'], mhrAuthEnv:['profiles','mhr_bridge','base','auth_key_env'], mhrWorkerSecret:['profiles','mhr_bridge','base','worker_secret_env'], mhrWorkerURL:['profiles','mhr_bridge','base','worker_endpoints',0,'edge_url'], mhrWorkerStrategy:['profiles','mhr_bridge','advanced','worker_strategy']});
    document.getElementById('mhrScripts').value = get(['profiles','mhr_bridge','base','script_ids'], []).join(',');
    document.getElementById('mhrVerifySSL').checked = get(['profiles','mhr_bridge','advanced','verify_ssl'], true);
  } else if (p === 'postchiha') {
    root.innerHTML = `<h3>Postchiha</h3><div class="grid">
      <label>worker endpoint URL <input id="postWorker"></label>
      <label>outer secret env <input id="postOuter"></label>
      <label>inner/envelope secret env <input id="postInner"></label>
      <label>finalizer endpoint <input id="postFinalizer"></label>
    </div><p class="info">Postchiha preserves two-layer envelope semantics; client does not resolve inner targets locally.</p>`;
    bindValues({postWorker:['profiles','postchiha','base','workers',0,'edge_url'], postOuter:['profiles','postchiha','base','secret_env'], postInner:['profiles','postchiha','base','envelope_secret_env'], postFinalizer:['profiles','postchiha','base','finalizer_url']});
  } else if (p === 'reality_server') {
    root.innerHTML = `<h3>Reality Server</h3><div class="grid">
      <label>server <input id="realityServer"></label><label>port <input id="realityPort" type="number"></label>
      <label>SNI <input id="realitySNI"></label><label>UUID env <input id="realityUUID"></label>
      <label>public key env <input id="realityPub"></label><label>short ID env <input id="realityShort"></label>
      <label>flow <input id="realityFlow"></label><label>xray config path <input id="realityXray"></label>
    </div>`;
    bindValues({realityServer:['profiles','reality_server','base','server'], realityPort:['profiles','reality_server','base','port'], realitySNI:['profiles','reality_server','base','sni'], realityUUID:['profiles','reality_server','base','uuid_env'], realityPub:['profiles','reality_server','base','public_key_env'], realityShort:['profiles','reality_server','base','short_id_env'], realityFlow:['profiles','reality_server','base','flow'], realityXray:['profiles','reality_server','base','xray_config_path']});
  } else {
    root.innerHTML = `<h3>${p}</h3><p>Basic profile selected. Configure advanced fields in the YAML file if needed.</p>`;
  }
  setCommonPrivacyValues();
}

function bindValues(map) {
  for (const [id, path] of Object.entries(map)) {
    const el = document.getElementById(id);
    if (!el) continue;
    el.value = get(path, '');
  }
}

function collectProfileForm() {
  const p = cfg.active_profile || 'cdn_finalizer';
  const setInput = (id, path, num=false) => { const el = document.getElementById(id); if (el) set(path, num ? Number(el.value) : el.value.trim()); };
  if (p === 'cdn_finalizer') {
    ensureEndpoint(['profiles','cdn_finalizer','base','endpoints']);
    setInput('cdnFinalizerID',['profiles','cdn_finalizer','base','finalizer_id']);
    setInput('cdnSecretEnv',['profiles','cdn_finalizer','base','secret_env']);
    setInput('cdnDialAddr',['profiles','cdn_finalizer','base','endpoints',0,'dial_addr']);
    setInput('cdnTLS',['profiles','cdn_finalizer','base','endpoints',0,'tls_server_name']);
    setInput('cdnAuthority',['profiles','cdn_finalizer','base','endpoints',0,'http_authority']);
    setInput('cdnPath',['profiles','cdn_finalizer','base','endpoints',0,'stream_path']);
    set(['profiles','cdn_finalizer','advanced','compat','expose_target_headers'], checked('cdnExposeHeaders'));
  } else if (p === 'telebridge') {
    ensureEndpoint(['profiles','telebridge','carrier','h2','endpoints']); ensureEndpoint(['profiles','telebridge','carrier','websocket','endpoints']);
    setInput('tbRole',['profiles','telebridge','role']); setInput('tbSocksHost',['profiles','telebridge','client','socks5','host']); setInput('tbSocksPort',['profiles','telebridge','client','socks5','port'], true);
    setInput('tbH2',['profiles','telebridge','carrier','h2','endpoints',0,'url']); setInput('tbWS',['profiles','telebridge','carrier','websocket','endpoints',0,'url']); setInput('tbAuthEnv',['profiles','telebridge','auth','key_env']); setInput('tbRotation',['endpoint_rotation','strategy']);
    set(['profiles','telebridge','carrier','websocket','enabled'], checked('tbWSEnabled'));
  } else if (p === 'mhr_bridge') {
    ensureEndpoint(['profiles','mhr_bridge','base','worker_endpoints']);
    ['mhrMode','mhrGoogleIP','mhrFront','mhrGasHost','mhrAuthEnv','mhrWorkerSecret','mhrWorkerURL','mhrWorkerStrategy'].forEach(()=>{});
    setInput('mhrMode',['profiles','mhr_bridge','base','mode']); setInput('mhrGoogleIP',['profiles','mhr_bridge','base','google_ip']); setInput('mhrFront',['profiles','mhr_bridge','base','front_domain']); setInput('mhrGasHost',['profiles','mhr_bridge','base','gas_host']); setInput('mhrAuthEnv',['profiles','mhr_bridge','base','auth_key_env']); setInput('mhrWorkerSecret',['profiles','mhr_bridge','base','worker_secret_env']); setInput('mhrWorkerURL',['profiles','mhr_bridge','base','worker_endpoints',0,'edge_url']); setInput('mhrWorkerStrategy',['profiles','mhr_bridge','advanced','worker_strategy']);
    set(['profiles','mhr_bridge','base','script_ids'], val('mhrScripts').split(',').map(x=>x.trim()).filter(Boolean)); set(['profiles','mhr_bridge','advanced','verify_ssl'], checked('mhrVerifySSL'));
  } else if (p === 'postchiha') {
    ensureEndpoint(['profiles','postchiha','base','workers']);
    setInput('postWorker',['profiles','postchiha','base','workers',0,'edge_url']); setInput('postOuter',['profiles','postchiha','base','secret_env']); setInput('postInner',['profiles','postchiha','base','envelope_secret_env']); setInput('postFinalizer',['profiles','postchiha','base','finalizer_url']);
  } else if (p === 'reality_server') {
    setInput('realityServer',['profiles','reality_server','base','server']); setInput('realityPort',['profiles','reality_server','base','port'], true); setInput('realitySNI',['profiles','reality_server','base','sni']); setInput('realityUUID',['profiles','reality_server','base','uuid_env']); setInput('realityPub',['profiles','reality_server','base','public_key_env']); setInput('realityShort',['profiles','reality_server','base','short_id_env']); setInput('realityFlow',['profiles','reality_server','base','flow']); setInput('realityXray',['profiles','reality_server','base','xray_config_path']);
  }
  collectCommonPrivacy();
}

function ensureEndpoint(path) { if (!get(path, null)) set(path, [{}]); if (!get([...path,0], null)) set([...path,0], {}); }
function setCommonPrivacyValues() {
  const pc = document.getElementById('pcEnabled'); if (!pc) return;
  pc.checked = get(['privacy_core','enabled'], false);
  document.getElementById('pcRequired').checked = get(['privacy_core','required'], false);
  document.getElementById('trafficSelect').value = get(['privacy_core','traffic_profile'], 'low_latency');
  document.getElementById('dnsStrategyInput').value = get(['dns','strategy'], 'remote_by_default');
}
function collectCommonPrivacy() {
  const pc = document.getElementById('pcEnabled'); if (!pc) return;
  set(['privacy_core','enabled'], checked('pcEnabled')); set(['privacy_core','required'], checked('pcRequired')); set(['privacy_core','traffic_profile'], val('trafficSelect')); set(['dns','strategy'], val('dnsStrategyInput'));
}

function collectForms() { collectBaseForm(); collectProfileForm(); }

async function validate() {
  collectForms();
  try {
    const res = await api('/api/validate', { method:'POST', body: JSON.stringify({config: cfg}) });
    validationOK = !!res.ok;
    renderValidation(res);
  } catch (e) {
    validationOK = false; renderValidation(e.data?.validation || { ok:false, errors:[e.message] });
  }
  await refreshThreatPosture();
  updateStartState();
}

function renderValidation(v) {
  const items = [...(v.errors || []).map(x=>`<div class="warning blocking">${x}</div>`), ...(v.warnings || []).map(w=>`<div class="warning ${w.blocking?'blocking':''}">${w.code}: ${w.message}</div>`)];
  document.getElementById('validation').innerHTML = items.join('') || '<div class="info">Config validation has no blocking errors.</div>';
}

async function refreshThreatPosture() {
  try {
    const posture = await api('/api/threat-posture');
    hasBlocking = (posture.warnings || []).some(w => w.severity === 'blocking');
    document.getElementById('privacyCore').textContent = posture.privacy_core_enabled ? 'enabled' : 'disabled';
    document.getElementById('trafficProfile').textContent = posture.traffic_profile || '-';
    document.getElementById('dnsStrategy').textContent = posture.dns_strategy || '-';
    document.getElementById('warnings').innerHTML = (posture.warnings || []).map(w => `<div class="warning ${w.severity === 'blocking' ? 'blocking' : w.severity === 'info' ? 'info' : ''}"><strong>${w.severity}</strong> ${w.code}: ${w.message}</div>`).join('');
  } catch { hasBlocking = true; }
}

async function refreshStatus() {
  const s = await api('/api/status');
  document.getElementById('state').textContent = s.state || 'stopped';
  document.getElementById('activeProfile').textContent = s.active_profile || cfg.active_profile || '-';
  document.getElementById('httpProxy').textContent = s.http_proxy || '-';
  document.getElementById('socksProxy').textContent = s.socks5_proxy || '-';
  document.getElementById('activeStreams').textContent = s.active_streams || 0;
  document.getElementById('bytes').textContent = `${s.bytes_up || 0} / ${s.bytes_down || 0}`;
  document.getElementById('lastError').textContent = s.last_error || '';
}

async function refreshEvents() {
  const level = document.getElementById('levelFilter').value;
  const res = await api('/api/events');
  visibleLogs = (res.events || []).filter(e => !level || e.level === level);
  document.getElementById('logs').textContent = visibleLogs.map(e => `${e.time} ${e.level} ${e.component} ${e.message} ${JSON.stringify(e.fields || {})}`).join('\n');
}

function updateStartState() { document.getElementById('startBtn').disabled = !validationOK || hasBlocking; }

document.getElementById('validateBtn').onclick = validate;
document.getElementById('saveBtn').onclick = async () => { collectForms(); try { await api('/api/config', {method:'POST', body:JSON.stringify({config:cfg})}); document.getElementById('saveStatus').textContent='saved'; await validate(); } catch(e) { document.getElementById('saveStatus').textContent=e.message; } };
document.getElementById('startBtn').onclick = async () => { try { await api('/api/start', {method:'POST', body:'{}'}); await refreshStatus(); } catch(e) { document.getElementById('lastError').textContent=e.message; } };
document.getElementById('stopBtn').onclick = async () => { try { await api('/api/stop', {method:'POST', body:'{}'}); await refreshStatus(); } catch(e) { document.getElementById('lastError').textContent=e.message; } };
document.getElementById('restartBtn').onclick = async () => { try { await api('/api/restart', {method:'POST', body:'{}'}); await refreshStatus(); } catch(e) { document.getElementById('lastError').textContent=e.message; } };
document.getElementById('refreshLogsBtn').onclick = refreshEvents;
document.getElementById('copyLogsBtn').onclick = () => navigator.clipboard?.writeText(document.getElementById('logs').textContent || '');
document.getElementById('clearLogsBtn').onclick = () => document.getElementById('logs').textContent = '';
document.getElementById('levelFilter').onchange = refreshEvents;
document.body.addEventListener('change', e => { if (e.target.closest('main')) validate(); });
setInterval(refreshStatus, 1000);
setInterval(() => { if (document.getElementById('autoLogs').checked) refreshEvents(); }, 1000);
load().catch(e => document.getElementById('lastError').textContent = e.message);

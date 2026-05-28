// Reference Cloudflare Worker for the Falafel national_server profile.
//
// Env (see env.example):
//   FALAFEL_NATIONAL_SECRET — AES-GCM key material (through wrangler secret).
//   ALLOWED_PORTS — CSV of allowed target ports (default 80,443).
//   REPLAY_WINDOW_MS — replay suppression window (default 120000).
//   MAX_REPLAY_ENTRIES — replay table cap (default 10000).
//   MAX_SESSION_DURATION_MS — hard cap for upstream socket lifetime (default 600000).
//
// Optional legacy: globalThis.ALLOWED_PORTS_RAW is used only if env.ALLOWED_PORTS is missing.

import { connect } from 'cloudflare:sockets';
import { createNationalFetch } from './national_handler.mjs';

const fetchImpl = createNationalFetch({ connect });

export default {
  fetch: fetchImpl,
};

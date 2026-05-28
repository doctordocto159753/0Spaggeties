/**
 * Replay guard with TTL + max cardinal bound.
 */

export function nowMs() {
  return Date.now();
}

export class ReplayGuard {
  /**
   * @param {{
   *   windowMs: number;
   *   maxEntries: number;
   * }} opts
   */
  constructor(opts) {
    const w = opts?.windowMs;
    const m = opts?.maxEntries;
    this.windowMs = Number.isFinite(w) && w >= 1000 ? w : 120_000;
    this.maxEntries = Number.isFinite(m) && m >= 2 ? Math.floor(m) : 4096;
    /** @type {Map<string, number>} */
    this.map = new Map();
  }

  purge(now = nowMs()) {
    for (const [tid, t] of this.map) {
      if (now - t > this.windowMs) {
        this.map.delete(tid);
      }
    }
  }

  /**
   * @returns {{ ok: boolean; reason?: string }}
   */
  tryConsume(tid, now = nowMs()) {
    if (!tid || typeof tid !== 'string') {
      return { ok: false };
    }
    this.purge(now);
    const hit = this.map.get(tid);
    if (hit !== undefined && now - hit <= this.windowMs) {
      return { ok: false };
    }

    // After purge: if still at capacity, fail closed (do not evict in-window entries; that would revive old tids).
    if (this.map.size >= this.maxEntries) {
      return { ok: false, reason: 'full' };
    }
    this.map.set(tid, now);
    return { ok: true };
  }
}

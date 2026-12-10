// Saving the state to the server, which merges what it gets: a top-level key replaces the stored one,
// and the drawings are merged symbol by symbol. A tab sends only what changed in it, so it doesn't
// overwrite what another tab or the desktop app changed. No DOM here, so that node can test it.

import { itemsMissingFrom, mergeDrawings } from "./drawings-merge.js";

const texts = (obj) => {
  const out = {};
  for (const [k, v] of Object.entries(obj || {})) {
    const text = JSON.stringify(v);
    if (text !== undefined) out[k] = text;
  }
  return out;
};

/** What the state holds now, as JSON text by key, and by symbol for the drawings. */
export function snapshot(state) {
  const { drawings, ...rest } = state;
  return { keys: texts(rest), drawings: texts(drawings) };
}

// The values of obj whose text isn't in sent, and null for those that are gone. null when there are none.
function changes(sent, now, obj) {
  const out = {};
  for (const k of Object.keys(now)) if (!Object.hasOwn(sent, k) || sent[k] !== now[k]) out[k] = obj[k];
  for (const k of Object.keys(sent)) if (!Object.hasOwn(now, k)) out[k] = null;
  return Object.keys(out).length ? out : null;
}

/** patch is the request's body, or null when state is as it was in the snapshot `sent`. next is state's snapshot. */
export function changedKeys(sent, state) {
  const next = snapshot(state);
  const keys = changes(sent.keys, next.keys, state);
  const drawings = changes(sent.drawings, next.drawings, state.drawings);
  return { patch: keys || drawings ? { ...keys, ...(drawings && { drawings }) } : null, next };
}

// A PATCH that failed may have reached the server all the same, so nobody knows what it has for these
// keys. An empty text equals no value's JSON: they are sent again, whatever they are by then.
function forget(sent, { drawings, ...keys }) {
  const blank = (obj) => Object.fromEntries(Object.keys(obj || {}).map((k) => [k, ""]));
  return { keys: { ...sent.keys, ...blank(keys) }, drawings: { ...sent.drawings, ...blank(drawings) } };
}

/**
 * Throws when this page's changes can't go to the server that answered /api/health. It may have been
 * started again since the page was loaded, with another data folder, whose lists aren't this tab's, or as
 * an earlier version, which doesn't merge drawings by symbol. dataDirId is the one from when the page was
 * loaded.
 */
export function checkServer(health, dataDirId) {
  if (!health?.drawingsBySymbol || !health.dataDirId) throw new Error("an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes");
  if (health.dataDirId !== dataDirId) throw new Error(`TradeCraft now uses another data folder, ${health.dataDir}. Reload the page to see it`);
}

// A browser finishes a keepalive request after its page is gone, but refuses one when the bodies under
// way have more than 64 KiB together. This stays a little below.
const KEEPALIVE_BYTES = 60000;

/**
 * Sends the changes of one tab's state, one PATCH at a time, and tries again until a failed one works,
 * first after `retry` ms and then after twice the last wait, up to `maxRetry`.
 *   ready()                 resolves when the server can be given this state, and throws when not
 *   patch(patch, keepalive) sends one
 *   onError(e)              a save failed. Called once for the edits made since the last time
 *   fetchDrawings()         resolves to the server's drawings. Given, a changed symbol's list is
 *                           merged with the server's current one before it is sent (see sendMerged),
 *                           so a stale list from this page can't delete another tab's drawings
 */
export class Saver {
  constructor({ state, ready, patch, onError, fetchDrawings = null, delay = 400, retry = 5000, maxRetry = 60000 }) {
    Object.assign(this, { state, ready, patch, onError, fetchDrawings, delay, retry, maxRetry });
    this.wait = retry; // before the next try, if one fails
    this.sent = snapshot(state); // what the server has once the PATCHes under way are done
    // Per symbol, this page's own visible drawings at its last successful save (or at load).
    // The baseline is deliberately not the merged list that was sent: drawings merged in from
    // the server were never visible here, and treating them as baseline-but-absent would count
    // them as deleted here on the next save.
    this.drawingsBaseline = structuredClone(state?.drawings || {});
    this.mergedSends = 0; // drawings saves between fetching the server's list and verifying
    this.dirty = false; // there may be changes that no PATCH has
    this.saving = false;
    this.failing = false; // the last save failed, and its changes still wait
    this.told = false;
    this.underway = { all: 0, keepaliveBytes: 0, others: 0 }; // PATCHes
  }

  /** Something in the state was changed. It is sent after a pause. */
  changed() {
    this.dirty = true;
    this.told = false;
    this.later(this.delay);
  }

  /** The page filled in a default under a top-level key. That alone is nothing to send. */
  assume(key, value) {
    this.sent.keys[key] = JSON.stringify(value);
  }

  /** The page filled in defaults under these top-level keys that the server has to know. They are sent. */
  unsaved(...keys) {
    for (const k of keys) delete this.sent.keys[k];
    this.changed();
  }

  later(ms) {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.save(), ms);
  }

  /** Sends the changes now, or after the PATCH that is under way. */
  async save() {
    if (!this.dirty || this.saving || this.underway.all) return;
    clearTimeout(this.timer);
    this.saving = true;
    let error;
    try {
      await this.ready();
      // leave() may have sent the changes meanwhile. Its end looks at what came after them.
      if (this.underway.all) {
        this.saving = false;
        return;
      }
      await this.send();
    } catch (e) {
      error = e;
    }
    this.saving = false;
    this.done(error);
  }

  /**
   * The page may be gone in a moment: sends the changes without waiting for anything. False when they
   * can still get lost, because saving fails or the browser drops the request with the page.
   *
   * This is the one place that sends a PATCH while another may be under way. The server takes them in the
   * order in which it has read them, so if it reads a large first one more slowly than the second, and
   * both have the same key, the older value stays. Preventing that takes numbered requests and a server
   * that remembers them, for a window of milliseconds on one machine.
   */
  leave() {
    // With drawings merging on, unsent drawings are never safe to send from here: they would go
    // out as this page's stale whole list (see sendLeaving). They are still waiting, or a merged
    // save is between fetching and sending, so the changes can still get lost.
    const drawingsWaiting = !!this.fetchDrawings &&
      (this.mergedSends > 0 || !!changedKeys(this.sent, this.state).patch?.drawings);
    if (this.failing) this.save();
    else if (this.dirty) this.send(true).then(() => this.done(), (e) => this.done(e));
    return !drawingsWaiting && !this.failing && !this.underway.others;
  }

  async send(leaving = false) {
    this.dirty = false;
    const { patch, next } = changedKeys(this.sent, this.state);
    if (!patch) return;
    if (this.fetchDrawings && patch.drawings && !leaving) return this.sendMerged(patch, next);
    if (this.fetchDrawings && patch.drawings && leaving) return this.sendLeaving(patch, next);
    this.sent = next;
    try {
      await this.onePatch(patch);
    } catch (e) {
      this.sent = forget(this.sent, patch);
      this.dirty = true;
      throw e;
    }
  }

  // One PATCH, counted against the keepalive budget while it is under way.
  async onePatch(patch) {
    const bytes = new TextEncoder().encode(JSON.stringify(patch)).length;
    const keepalive = this.underway.keepaliveBytes + bytes <= KEEPALIVE_BYTES;
    const count = (n) => {
      this.underway.all += n;
      if (keepalive) this.underway.keepaliveBytes += n * bytes;
      else this.underway.others += n;
    };
    count(1);
    try {
      await this.patch(patch, keepalive);
    } finally {
      count(-1);
    }
  }

  // Leaving, with drawings merging on. There is no time to fetch the server's drawings first,
  // and the server has no per-drawing form: a PATCH drawings value replaces the symbol's whole
  // list, so any list this page sent now could delete drawings another tab added since this page
  // loaded. So the drawings are not sent at all on this path, only the other changed keys. The
  // drawings stay dirty and un-baselined: if the page stays after all, the next save merges and
  // sends them properly, and leave() above has already said they may be lost.
  async sendLeaving(patch, next) {
    const { drawings, ...rest } = patch;
    this.sent = { keys: next.keys, drawings: this.sent.drawings };
    this.dirty = true;
    if (!Object.keys(rest).length) return;
    try {
      await this.onePatch(rest);
    } catch (e) {
      this.sent = forget(this.sent, rest);
      throw e;
    }
  }

  /**
   * Sends the drawings in one patch merged with the server's current lists. For each changed
   * symbol: fetch the server's list, merge this page's snapshot against its baseline
   * (drawings-merge.js), and PATCH only the symbols whose merged list differs from the
   * server's. Then fetch again and check that what was sent is still there. Two tabs can fetch
   * within one round trip of each other and both send; the second send then overwrites the
   * first tab's new drawing, and without the check the first tab would count it as deleted
   * elsewhere on its next save (it is in its baseline and local lists, unchanged, and gone from
   * the server). A sent item missing right after its own save is therefore treated as
   * overwritten in that window, not deleted: the lists are merged again against the new server
   * list, with the missing items put back, and sent again. A deliberate deletion by another tab
   * that lands in that same window may be undone; deletions landing at any other time are
   * respected, because only items this page just sent are ever put back. After three rounds
   * still not settled, the save fails and the Saver's backoff retries it with a fresh fetch.
   * On success the baseline for each symbol becomes this page's snapshot, as described above.
   * Nothing is sent when a fetch fails, so an outage retries through done()'s backoff.
   */
  async sendMerged(patch, next) {
    const { drawings: patchDrawings, ...rest } = patch;
    const local = {}, baseline = {};
    for (const sym of Object.keys(patchDrawings)) {
      local[sym] = patchDrawings[sym] === null ? [] : structuredClone(patchDrawings[sym]);
      baseline[sym] = structuredClone(this.drawingsBaseline[sym] || []);
    }
    this.sent = next;
    this.mergedSends++;
    const putBack = {}; // symbol -> items a concurrent send overwrote, to restore on the next round
    try {
      let server = await this.fetchDrawings();
      for (let round = 0; round < 3; round++) {
        const merged = {}, toSend = {};
        for (const sym of Object.keys(patchDrawings)) {
          merged[sym] = mergeDrawings(server?.[sym], local[sym], baseline[sym]);
          for (const item of itemsMissingFrom(putBack[sym], merged[sym])) merged[sym].push(item);
          if (JSON.stringify(merged[sym]) !== JSON.stringify(server?.[sym] || [])) toSend[sym] = merged[sym];
        }
        const outgoing = { ...(round === 0 ? rest : {}), ...(Object.keys(toSend).length ? { drawings: toSend } : {}) };
        if (Object.keys(outgoing).length) await this.onePatch(outgoing);
        const after = await this.fetchDrawings();
        let missing = false;
        for (const sym of Object.keys(patchDrawings)) {
          putBack[sym] = itemsMissingFrom(merged[sym], after?.[sym]);
          if (putBack[sym].length) missing = true;
        }
        if (!missing) {
          for (const sym of Object.keys(patchDrawings)) this.drawingsBaseline[sym] = structuredClone(local[sym]);
          return;
        }
        if (round === 2) throw new Error("the server's drawings changed while saving, trying again");
        server = after;
      }
    } catch (e) {
      this.sent = forget(this.sent, patch);
      this.dirty = true;
      throw e;
    } finally {
      this.mergedSends--;
    }
  }

  done(error) {
    this.failing = !!error && this.dirty;
    if (this.dirty) this.later(error ? this.wait : 0);
    this.wait = error ? Math.min(2 * this.wait, this.maxRetry) : this.retry;
    if (this.failing && !this.told) {
      this.told = true;
      this.onError(error);
    }
  }
}

// Saving the state to the server, which merges what it gets: a top-level key replaces the stored one,
// and the drawings are merged symbol by symbol. A tab sends only what changed in it, so it doesn't
// overwrite what another tab or the desktop app changed. No DOM here, so that node can test it.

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

/**
 * A symbol's drawings as state.json keeps them: a copy of each with every field it has, also those a
 * newer version or the desktop app wrote and this page doesn't know, less `done`, which marks a drawing
 * that is still being placed. What isn't a drawing (null, a number, a list, in a file edited by hand) is
 * copied as it is, as the desktop app keeps it.
 */
export function drawingsToSave(items) {
  return items.map((d) => {
    if (d === null || typeof d !== "object" || Array.isArray(d)) return structuredClone(d);
    const { done, ...item } = d;
    return structuredClone(item);
  });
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
 */
export class Saver {
  constructor({ state, ready, patch, onError, delay = 400, retry = 5000, maxRetry = 60000 }) {
    Object.assign(this, { state, ready, patch, onError, delay, retry, maxRetry });
    this.wait = retry; // before the next try, if one fails
    this.sent = snapshot(state); // what the server has once the PATCHes under way are done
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
    if (this.failing) this.save();
    else if (this.dirty) this.send().then(() => this.done(), (e) => this.done(e));
    return !this.failing && !this.underway.others;
  }

  async send() {
    this.dirty = false;
    const { patch, next } = changedKeys(this.sent, this.state);
    if (!patch) return;
    const bytes = new TextEncoder().encode(JSON.stringify(patch)).length;
    const keepalive = this.underway.keepaliveBytes + bytes <= KEEPALIVE_BYTES;
    const count = (n) => {
      this.underway.all += n;
      if (keepalive) this.underway.keepaliveBytes += n * bytes;
      else this.underway.others += n;
    };
    this.sent = next;
    count(1);
    try {
      await this.patch(patch, keepalive);
    } catch (e) {
      this.sent = forget(this.sent, patch);
      this.dirty = true;
      throw e;
    } finally {
      count(-1);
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

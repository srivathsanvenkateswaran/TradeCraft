// Saving the state to the server, which merges what it gets: a top-level key replaces the stored one,
// and the drawings are merged symbol by symbol. A tab sends only what changed in it, so it doesn't
// overwrite what another tab or the desktop app changed. No DOM here, so that node can test it.
//
// Two keys don't go whole. The desktop app and the page at /app keep in `settings` and in every chart of
// `panes` what this page holds without reading it: autosave, the mode of new drawings, a chart's own
// drawings, its pane heights, its compare options. This page doesn't take in what others change, so its
// copy of both is as old as its tab, and sending either whole would take all of that back for one changed
// field. So it sends the members of `settings` that its user changed, as `settingsChanged`, and by a
// chart's index the fields that changed in it, as `panesChanged`, with null for one that is gone, and
// never one of the fields that it doesn't edit (NOT_THIS_PAGES). The server puts them into what it has
// (internal/state, keySettingsChanged). A server from before those keys would store them as keys it
// doesn't know, so the page asks first (checkServer, stateChanges).
//
// A member of `settings` that is an object, the chart look or the CSV options, holds several settings, and
// goes key by key as `settingsKeysChanged`. The watchlists and the flags go list by list as `listsChanged`,
// each list as the server had it and as it is now, so that a symbol added elsewhere stays (listChanges). A
// server from before those keys doesn't have `patchNumbers` in its health.
//
// The desktop app and the page at /app keep their charts in named layouts, `layouts` by id, and the
// `layout`, `panes` and `active` that this page shows are the server's copy of the layout that was open
// when the page loaded (`layoutId`). This page keeps `layouts` as it found them and sends its charts as
// ever, with the id of that layout in a header (layoutHeaders): the server puts them into that layout,
// also when another one has been opened since. Without a layout to put them in it refuses the PATCH. From
// then on the page sends everything but its charts, and must be reloaded to save those (see Saver.done).

import { mergeDrawings, same } from "./drawings-merge.js";

const texts = (obj) => {
  const out = {};
  for (const [k, v] of Object.entries(obj || {})) {
    const text = JSON.stringify(v);
    if (text !== undefined) out[k] = text;
  }
  return out;
};

const isObject = (v) => v !== null && typeof v === "object" && !Array.isArray(v);

// Compares two strings as the server does, by their UTF-8 bytes.
function byBytes(a, b) {
  const x = new TextEncoder().encode(a), y = new TextEncoder().encode(b);
  for (let i = 0; i < x.length && i < y.length; i++) if (x[i] !== y[i]) return x[i] - y[i];
  return x.length - y.length;
}

/**
 * The id of the layout whose charts the server put in the state's `layout`, `panes` and `active`: the
 * state's `layoutId`, or when that names no layout the one that was opened last, and of several opened at
 * the same time, or never, the one with the smallest id. It is the server's rule (internal/state,
 * OpenLayoutID). "" for a state without layouts.
 */
export function openLayoutId(state) {
  const layouts = state?.layouts;
  if (!isObject(layouts)) return "";
  const ids = Object.keys(layouts).filter((id) => isObject(layouts[id]));
  if (typeof state.layoutId === "string" && ids.includes(state.layoutId)) return state.layoutId;
  const opened = (id) => (typeof layouts[id].opened === "number" ? layouts[id].opened : 0);
  return ids.sort((a, b) => opened(b) - opened(a) || byBytes(a, b))[0] ?? "";
}

/**
 * The header that names the layout this page loaded, for its PATCHes: that layout's id, escaped as in a
 * URL, since a header holds no more than ASCII. None for a state without layouts.
 */
export function layoutHeaders(state) {
  const id = openLayoutId(state);
  return id !== "" ? { "X-TradeCraft-Layout": encodeURIComponent(id) } : {};
}

/**
 * What the state holds now, as JSON text: by key, by symbol for the drawings, by member for the settings,
 * and for each chart by field. `settings` is null for settings that are no object and `panes` for panes
 * that are no list: those are among the keys, and go whole.
 */
export function snapshot(state) {
  const { drawings, settings, panes, ...rest } = state;
  const out = { keys: texts(rest), drawings: texts(drawings), settings: null, panes: null };
  if (isObject(settings)) out.settings = texts(settings);
  else Object.assign(out.keys, texts({ settings }));
  if (Array.isArray(panes)) out.panes = panes.map((p) => (isObject(p) ? texts(p) : {}));
  else Object.assign(out.keys, texts({ panes }));
  return out;
}

// What a chart of this page never edits: the desktop app's and the /app page's.
const NOT_THIS_PAGES = ["drawings", "heights", "compareOpts", "syncGroup"];

/**
 * The chart that a larger grid starts a new cell with: the first chart's, with another interval and no
 * indicators, as ever, and without what this page doesn't edit. A copy of the first chart's own drawings
 * or pane heights would be sent as this chart's.
 */
export function paneLike(cfg, tf) {
  const pane = structuredClone(cfg || {});
  for (const k of NOT_THIS_PAGES) delete pane[k];
  return { ...pane, tf, indicators: [] };
}

// The top-level keys that hold the charts: the server's copy of one layout, once it has layouts.
const CHART_KEYS = ["layout", "panes", "active"];
const chartsText = (state) => JSON.stringify(CHART_KEYS.map((k) => state?.[k] ?? null));

// The values of obj whose text isn't in sent, and null for those that are gone. null when there are none.
function changes(sent, now, obj) {
  const out = {};
  for (const k of Object.keys(now)) if (!Object.hasOwn(sent, k) || sent[k] !== now[k]) out[k] = obj[k];
  for (const k of Object.keys(sent)) if (!Object.hasOwn(now, k)) out[k] = null;
  return Object.keys(out).length ? out : null;
}

// changes for a chart's fields, without those that this page never edits. Its chart has them only as the
// tab found them, and a chart that it makes for a larger grid has none (paneLike): that says nothing about
// the chart the server has in that place, whose own drawings, heights and compare options stay.
function paneChanges(sent, now, pane) {
  const out = changes(sent, now, pane);
  for (const k of NOT_THIS_PAGES) delete out?.[k];
  return out && Object.keys(out).length ? out : null;
}

// The top-level keys that hold lists of symbols by name.
const LIST_KEYS = ["watchlists", "watchlistFlags"];
const isList = (v) => Array.isArray(v) && v.every((x) => typeof x === "string") && new Set(v).size === v.length;
const isLists = (v) => isObject(v) && Object.values(v).every(isList);
const parsed = (text) => {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
};

// A list as the server may have it after PATCHes of it that got no answer: `tried` has the list from
// before them and each one's own. What all of them have the server has, unless someone else took it out;
// what only some have and the page no longer has must go; what the page has and not all of them have is
// sent as added, which does nothing when it is there.
function doubted(tried, now) {
  const any = [...new Set(tried.flat())];
  return any.filter((x) => tried.every((l) => l.includes(x)) || !now.includes(x));
}

/**
 * What `listsChanged` has for one of LIST_KEYS: by name `{from, to}` for a list that differs from the one
 * that was sent, `{to}` for a new one and null for one that is gone. undefined when nothing differs, and
 * false when the lists, sent or now, aren't lists of different texts by name: the key goes whole then.
 * `doubt` has by name the lists of PATCHes that got no answer (see forget).
 */
function listChanges(sentText, now, doubt = {}) {
  const sent = sentText === undefined ? {} : parsed(sentText);
  if (!isLists(sent) || !isLists(now)) return false;
  const out = {};
  for (const [name, to] of Object.entries(now)) {
    const tried = doubt[name];
    if (tried?.length) {
      const from = doubted(tried, to);
      if (!same(from, to)) out[name] = { from, to };
    } else if (!Object.hasOwn(sent, name) || tried) out[name] = { to };
    else if (!same(sent[name], to)) out[name] = { from: sent[name], to };
  }
  for (const name of [...Object.keys(sent), ...Object.keys(doubt)]) if (!Object.hasOwn(now, name)) out[name] = null;
  return Object.keys(out).length ? out : undefined;
}

/**
 * patch is the request's body, or null when state is as it was in the snapshot `sent`. next is state's
 * snapshot, with the charts that state no longer has as they were sent: a smaller grid shows fewer charts,
 * the server keeps the others, and one that comes back is compared with what the server has of it.
 */
export function changedKeys(sent, state) {
  const next = snapshot(state);
  let keys = changes(sent.keys, next.keys, state);
  let listsChanged = null;
  for (const k of LIST_KEYS) {
    if (!keys?.[k] && !sent.doubt?.[k]) continue;
    const lists = listChanges(sent.keys[k], state[k], sent.doubt?.[k]);
    if (lists === false) continue;
    if (keys) delete keys[k];
    if (lists) (listsChanged ||= {})[k] = lists;
  }
  if (keys && !Object.keys(keys).length) keys = null;
  const drawings = changes(sent.drawings, next.drawings, state.drawings);
  let settingsChanged = next.settings && changes(sent.settings || {}, next.settings, state.settings);
  let settingsKeysChanged = null;
  for (const k of Object.keys(settingsChanged || {})) {
    const was = Object.hasOwn(sent.settings || {}, k) ? parsed(sent.settings[k]) : {};
    if (!isObject(state.settings[k]) || !isObject(was)) continue;
    const fields = changes(texts(was), texts(state.settings[k]), state.settings[k]);
    if (fields) (settingsKeysChanged ||= {})[k] = fields;
    delete settingsChanged[k];
  }
  if (settingsChanged && !Object.keys(settingsChanged).length) settingsChanged = null;
  let panesChanged = null;
  if (next.panes) {
    const was = sent.panes || [];
    next.panes.forEach((now, i) => {
      const fields = paneChanges(was[i] || {}, now, state.panes[i]);
      if (fields) (panesChanged ||= {})[i] = fields;
    });
    next.panes = [...next.panes, ...was.slice(next.panes.length)];
  }
  const patch = {
    ...keys,
    ...(listsChanged && { listsChanged }),
    ...(settingsChanged && { settingsChanged }),
    ...(settingsKeysChanged && { settingsKeysChanged }),
    ...(panesChanged && { panesChanged }),
    ...(drawings && { drawings }),
  };
  return { patch: Object.keys(patch).length ? patch : null, next };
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

// A value that no setting has: a key of an object in the settings whose PATCH got no answer.
const UNSENT = "\u0000unsent";

// A PATCH that failed may have reached the server all the same, so nobody knows what it has for these
// keys. An empty text equals no value's JSON: they are sent again, whatever they are by then. So are the
// keys of an object in the settings. Of a list the PATCH's own "from" and "to" are kept, as copies, since
// "to" is the page's own array and the page adds to it in place, and the next PATCH is made from both
// (doubted). A list that the PATCH deleted is deleted again; made again by then,
// it goes as a new one, and merges with the old one if the server still had that.
function forget(sent, { drawings, settingsChanged, settingsKeysChanged, panesChanged, listsChanged, ...keys }) {
  const blank = (obj) => Object.fromEntries(Object.keys(obj || {}).map((k) => [k, ""]));
  const panes = sent.panes && [...sent.panes];
  for (const [i, fields] of Object.entries(panesChanged || {})) panes[i] = { ...panes[i], ...blank(fields) };
  const settings = sent.settings && { ...sent.settings, ...blank(settingsChanged) };
  for (const [k, fields] of Object.entries(settingsKeysChanged || {})) {
    const unsent = Object.fromEntries(Object.keys(fields).map((key) => [key, UNSENT]));
    settings[k] = JSON.stringify({ ...parsed(settings[k]), ...unsent });
  }
  const doubt = { ...sent.doubt };
  for (const [k, lists] of Object.entries(listsChanged || {})) {
    doubt[k] = { ...doubt[k] };
    for (const [name, c] of Object.entries(lists)) doubt[k][name] = c ? structuredClone([c.from || [], c.to]) : [];
  }
  return {
    keys: { ...sent.keys, ...blank(keys) },
    drawings: { ...sent.drawings, ...blank(drawings) },
    settings,
    panes,
    doubt,
  };
}

/**
 * Throws when this page's changes can't go to the server that answered /api/health. It may have been
 * started again since the page was loaded, with another data folder, whose lists aren't this tab's, or as
 * an earlier version, which doesn't merge drawings by symbol, takes a list of drawings whatever it was
 * made from, or doesn't know settingsChanged and panesChanged, or settingsKeysChanged and listsChanged
 * (patchNumbers, which came with them). dataDirId is the one from when the page was loaded.
 */
export function checkServer(health, dataDirId) {
  if (!health?.drawingsBySymbol || !health.drawingsRev || !health.stateChanges || !health.patchNumbers || !health.dataDirId) throw new Error("an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes");
  if (health.dataDirId !== dataDirId) throw new Error(`TradeCraft now uses another data folder, ${health.dataDir}. Reload the page to see it`);
}

// How often one save reads the server's drawings, merges and sends, when the server answers that they
// changed in between. After that the save fails and is tried again like any other.
const ROUNDS = 3;

// A browser finishes a keepalive request after its page is gone, but refuses one when the bodies under
// way have more than 64 KiB together. This stays a little below.
const KEEPALIVE_BYTES = 60000;

/**
 * Sends the changes of one tab's state, one PATCH at a time, and tries again until a failed one works,
 * first after `retry` ms and then after twice the last wait, up to `maxRetry`.
 *   ready()                 resolves when the server can be given this state, and throws when not
 *   patch(patch, keepalive, drawingsRev)
 *                           sends one. With drawingsRev the server takes it only if its drawings
 *                           are still the ones of that revision, and the error of its refusal has
 *                           status 409
 *   onError(e)              a save failed. Called once for the edits made since the last time. With
 *                           e.staleLayout the server refused the page's charts because they can't be
 *                           put in a layout. They aren't sent again and the rest is: the page must
 *                           be reloaded to save charts. With e.paper the server refused the page's
 *                           copy of the paper account, which only it writes: "paper" isn't sent again
 *   fetchDrawings()         resolves to { rev, drawings }: the server's drawings and their
 *                           revision. Given, a changed symbol's list is merged with the server's
 *                           current one before it is sent (see sendMerged), so a stale list from
 *                           this page can't delete another client's drawings
 *   onDrawings(symbols)     a save put the server's list of these symbols into state.drawings,
 *                           because it differs from what the page had: draw them again
 *   loaded                  the snapshot of the state as it was loaded, when the page has since cut
 *                           `panes` down to the charts it shows. The charts beyond those are still
 *                           the server's, and one that a larger grid puts in such a place is
 *                           compared with what the server has there
 *   ownCharts               the server had no charts, and `panes` are ones that the page made itself.
 *                           They aren't the server's: the first edit of a chart sends all of it, where
 *                           a few fields of a chart that the server doesn't have would be refused
 */
export class Saver {
  constructor({ state, ready, patch, onError, fetchDrawings = null, onDrawings = null, loaded = null, ownCharts = false, delay = 400, retry = 5000, maxRetry = 60000 }) {
    Object.assign(this, { state, ready, patch, onError, fetchDrawings, onDrawings, delay, retry, maxRetry });
    this.wait = retry; // before the next try, if one fails
    this.sent = snapshot(state); // what the server has once the PATCHes under way are done
    if (this.sent.panes && loaded?.panes) this.sent.panes.push(...loaded.panes.slice(this.sent.panes.length));
    // The page's own charts, as long as nobody has edited them: they are sent with the first edit.
    this.own = ownCharts && this.sent.panes ? JSON.stringify(state.panes) : null;
    if (this.own !== null) this.sent.panes = [];
    // Per symbol, the list the server had at this page's last save of it, or at load. The page shows
    // all of it (see adopt), so what is missing from the page's list was deleted here.
    this.drawingsBaseline = structuredClone(state?.drawings || {});
    // Per symbol, the lists of this page's drawings PATCHes that failed without an answer since the
    // baseline was last set, each with the page's list it was merged from: { sent, from }. Such a
    // PATCH may have arrived all the same (see sendMerged).
    this.triedDrawings = {};
    this.mergedSends = 0; // drawings saves between reading the server's lists and its answer
    this.dirty = false; // there may be changes that no PATCH has
    this.saving = false;
    this.failing = false; // the last save failed, and its changes still wait
    this.told = false;
    // The server refused this page's charts: it keeps them in layouts, and has none for these (the page
    // was loaded before there were layouts, or its layout was deleted). Trying again can't work, so
    // `layout`, `panes` and `active` are sent no more. The watchlists, the settings, the drawings and
    // every other key are saved as before: they belong to no layout.
    this.stale = false;
    this.refused = ""; // the charts at the refusal, or at the last chartsChanged since
    // The server refused this page's paper account: the server fills the orders and writes it. It isn't
    // sent again.
    this.paperRefused = false;
    this.underway = { all: 0, keepaliveBytes: 0, others: 0 }; // PATCHes
  }

  /** Something in the state was changed. It is sent after a pause. */
  changed() {
    this.dirty = true;
    this.told = false;
    this.later(this.delay);
  }

  /**
   * After a refusal for the layout: whether the charts are other than at the last call, or at the
   * refusal. Such a change isn't saved, and the page says so again.
   */
  chartsChanged() {
    if (!this.stale) return false;
    const now = chartsText(this.state);
    const changed = now !== this.refused;
    this.refused = now;
    return changed;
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
    // save is between reading the server's lists and its answer, so the changes can still get lost.
    const drawingsWaiting = !!this.fetchDrawings &&
      (this.mergedSends > 0 || !!this.changes().patch?.drawings);
    if (this.failing) this.save();
    else if (this.dirty) this.send(true).then(() => this.done(), (e) => this.done(e));
    return !drawingsWaiting && !this.failing && !this.underway.others;
  }

  // changedKeys since the last PATCH, without the charts once the server has refused them (see `stale`), and
  // without the page's own default charts until one of them is edited (see `own`).
  changes() {
    const { patch, next } = changedKeys(this.sent, this.state);
    if (!patch) return { patch, next };
    if (this.own !== null && JSON.stringify(this.state.panes) === this.own) {
      delete patch.panesChanged;
      next.panes = [];
    } else this.own = null;
    if (this.stale) for (const k of [...CHART_KEYS, "panesChanged"]) delete patch[k];
    if (this.paperRefused) delete patch.paper;
    return { patch: Object.keys(patch).length ? patch : null, next };
  }

  async send(leaving = false) {
    this.dirty = false;
    const { patch, next } = this.changes();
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
  async onePatch(patch, drawingsRev) {
    const bytes = new TextEncoder().encode(JSON.stringify(patch)).length;
    const keepalive = this.underway.keepaliveBytes + bytes <= KEEPALIVE_BYTES;
    const count = (n) => {
      this.underway.all += n;
      if (keepalive) this.underway.keepaliveBytes += n * bytes;
      else this.underway.others += n;
    };
    count(1);
    try {
      await this.patch(patch, keepalive, drawingsRev);
    } finally {
      count(-1);
    }
  }

  // Leaving, with drawings merging on. There is no time to read the server's drawings first, and a
  // PATCH drawings value replaces the symbol's whole list, so any list this page sent now could
  // delete drawings another tab added since this page's last save. So the drawings are not sent at
  // all on this path, only the other changed keys. The drawings stay dirty: if the page stays after
  // all, the next save merges and sends them properly, and leave() above has already said they may
  // be lost.
  async sendLeaving(patch, next) {
    const { drawings, ...rest } = patch;
    this.sent = { ...next, drawings: this.sent.drawings };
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
   * Sends a patch that has drawings. The other keys go first, in a PATCH of their own: they don't
   * wait for the server's drawings, and a refused list of drawings doesn't take them along.
   *
   * Then, for the changed symbols: read the server's lists and their revision, merge this page's
   * list against its baseline into each (drawings-merge.js), and PATCH the symbols whose merged list
   * differs from the server's, with the revision. The server takes that PATCH only if its drawings
   * are still the ones that were read. Otherwise another tab or the desktop app changed them in
   * between, the answer is 409, nothing was replaced, and this reads, merges and sends again. So a
   * list is never written over one that it wasn't merged with, in whichever order two tabs' requests
   * arrive, and nothing has to be checked afterwards: after a PATCH the server took, its lists of
   * these symbols are exactly the merged ones. The revision covers all drawings, so a change to
   * another symbol costs a round as well.
   *
   * After ROUNDS refusals the save fails, and the Saver's backoff tries it again. Nothing is sent
   * when the read fails, so an outage goes through the same backoff.
   *
   * A PATCH that failed without an answer (not a 409) may have arrived all the same, and the
   * baseline then no longer says what the page's list is an edit of: a drawing that the PATCH added
   * and the page has deleted since would look added elsewhere, and come back. So its list is kept
   * (triedDrawings), with the page's list it was merged from, and the symbol is sent again whatever
   * the page has by then (see forget), even its list from before. When the next read finds that very
   * list on the server, the PATCH arrived, and the page's list from then is the baseline: what the
   * page deleted since stays deleted, and what that PATCH merged in from elsewhere, which the page
   * never showed, is still from elsewhere. Those lists count only until the baseline is set again,
   * here or in adopt: after that the server has had another list, which another client may have
   * turned back into one of them, as an undo does.
   *
   * A symbol whose value on the server isn't a list is not sent: this page can't merge with it, and
   * replacing it is the server's own business.
   */
  async sendMerged(patch, next) {
    const { drawings: patchDrawings, ...rest } = patch;
    // The drawings count as sent when the server has taken them (adopt). Until then they differ
    // from `sent`, and a failed save sends them again.
    this.sent = { ...next, drawings: this.sent.drawings };
    if (Object.keys(rest).length) {
      try {
        await this.onePatch(rest);
      } catch (e) {
        this.sent = forget(this.sent, rest);
        this.dirty = true;
        throw e;
      }
    }
    const symbols = Object.keys(patchDrawings);
    const local = {};
    for (const sym of symbols) local[sym] = patchDrawings[sym] === null ? [] : structuredClone(patchDrawings[sym]);
    this.mergedSends++;
    try {
      for (let round = 1; ; round++) {
        const { rev, drawings: server } = await this.fetchDrawings();
        const merged = {}, toSend = {};
        for (const sym of symbols) {
          const theirs = server?.[sym] ?? [];
          if (!Array.isArray(theirs)) continue;
          const own = this.triedDrawings[sym]?.findLast((t) => same(t.sent, theirs));
          if (own) {
            this.drawingsBaseline[sym] = structuredClone(own.from);
            delete this.triedDrawings[sym];
          }
          merged[sym] = mergeDrawings(theirs, local[sym], this.drawingsBaseline[sym]);
          if (!same(merged[sym], theirs)) toSend[sym] = merged[sym];
        }
        if (Object.keys(toSend).length) {
          try {
            await this.onePatch({ drawings: toSend }, rev);
          } catch (e) {
            if (e?.status === 409 && round < ROUNDS) continue;
            if (e?.status !== 409) {
              for (const sym of Object.keys(toSend))
                (this.triedDrawings[sym] ||= []).push({ sent: structuredClone(toSend[sym]), from: structuredClone(local[sym]) });
              this.sent = forget(this.sent, { drawings: toSend });
            }
            throw e;
          }
        }
        this.adopt(symbols, merged, local, next);
        return;
      }
    } catch (e) {
      this.dirty = true;
      throw e;
    } finally {
      this.mergedSends--;
    }
  }

  /**
   * The server has `merged` for these symbols now. That is the next baseline, and what the page
   * shows from here on, with the drawings that were merged in from the server: a baseline that the
   * page shows in full is what lets a drawing that is gone from the page count as deleted here, and
   * "clear drawings" remove everything the server has. What the page changed while the save was
   * under way (its list is no longer `local`, the one that was merged) stays on top, and is sent
   * next.
   */
  adopt(symbols, merged, local, next) {
    const drawings = (this.state.drawings ||= {});
    const changed = [];
    for (const sym of symbols) {
      if (!merged[sym]) {
        // Not a list on the server, and not sent. Nothing to try again until the page changes it.
        if (Object.hasOwn(next.drawings, sym)) this.sent.drawings[sym] = next.drawings[sym];
        else delete this.sent.drawings[sym];
        continue;
      }
      const now = drawings[sym] || [];
      const shown = same(now, local[sym]) ? merged[sym] : mergeDrawings(merged[sym], now, local[sym]);
      this.drawingsBaseline[sym] = structuredClone(merged[sym]);
      delete this.triedDrawings[sym];
      if (!same(shown, now)) {
        drawings[sym] = structuredClone(shown);
        changed.push(sym);
      }
      if (!same(shown, merged[sym])) {
        // Changed here since: the next save sends it, whatever was sent last (see forget).
        this.sent.drawings[sym] = "";
        this.dirty = true;
      } else if (Object.hasOwn(drawings, sym)) this.sent.drawings[sym] = JSON.stringify(drawings[sym]);
      else delete this.sent.drawings[sym]; // the page has no list, and the server none or an empty one
    }
    if (changed.length) this.onDrawings?.(changed);
  }

  done(error) {
    if (error?.staleLayout && !this.stale) {
      // Said also when another failure was said for these edits. The PATCH changed nothing on the server,
      // so what it had beside the charts goes again, now, and isn't a failure of the server's.
      this.stale = true;
      this.refused = chartsText(this.state);
      this.onError(error);
      error = undefined;
    }
    if (error?.paper && !this.paperRefused) {
      // As with the charts: the rest of the edits go again, without "paper".
      this.paperRefused = true;
      this.onError(error);
      error = undefined;
    }
    this.failing = !!error && this.dirty;
    if (this.dirty) this.later(error ? this.wait : 0);
    this.wait = error ? Math.min(2 * this.wait, this.maxRetry) : this.retry;
    if (this.failing && !this.told) {
      this.told = true;
      this.onError(error);
    }
  }
}

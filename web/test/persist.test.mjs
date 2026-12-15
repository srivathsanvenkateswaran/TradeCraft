import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { snapshot, changedKeys, checkServer, Saver, drawingsToSave, layoutHeaders, openLayoutId, paneLike } from "../js/persist.js";
import { addSymbol } from "../js/watchlist.js";

const base = () => ({
  layout: "1",
  panes: [{ symbol: "BINANCE:BTCUSDT", tf: "1D", indicators: [] }],
  watchlists: { Main: ["BINANCE:BTCUSDT"] },
  drawings: { "BINANCE:BTCUSDT": [{ id: "a", type: "hline", points: [{ time: 1, price: 2 }] }], "US:AAPL": [] },
  settings: { theme: "dark" },
  paper: null,
});

test("nothing changed sends nothing", () => {
  const s = base();
  assert.equal(changedKeys(snapshot(s), s).patch, null);
});

test("one changed key is the whole patch", () => {
  const s = base(), sent = snapshot(s);
  s.layout = "2v";
  assert.deepEqual(changedKeys(sent, s).patch, { layout: "2v" });
});

test("drawings go by symbol", () => {
  const s = base(), sent = snapshot(s);
  s.drawings["US:AAPL"] = [{ id: "b", type: "vline", points: [{ time: 3, price: 4 }] }];
  s.drawings["FX:EURUSD"] = [];
  assert.deepEqual(changedKeys(sent, s).patch, {
    drawings: { "US:AAPL": [{ id: "b", type: "vline", points: [{ time: 3, price: 4 }] }], "FX:EURUSD": [] },
  });
});

test("a symbol or a key that is gone is sent as null", () => {
  const s = base(), sent = snapshot(s);
  delete s.drawings["US:AAPL"];
  delete s.layout;
  assert.deepEqual(changedKeys(sent, s).patch, { layout: null, drawings: { "US:AAPL": null } });
});

test("next is the new baseline", () => {
  const s = base(), sent = snapshot(s);
  s.settings.theme = "light";
  const { patch, next } = changedKeys(sent, s);
  assert.deepEqual(patch, { settingsChanged: { theme: "light" } });
  assert.equal(changedKeys(next, s).patch, null);
});

test("null and undefined values", () => {
  const s = base(), sent = snapshot(s);
  s.paper = { cash: 1 };
  s.extra = undefined;
  assert.deepEqual(changedKeys(sent, s).patch, { paper: { cash: 1 } });
});

test("drawings that are null or missing", () => {
  for (const s of [{ drawings: null }, {}]) {
    const sent = snapshot(s);
    assert.equal(changedKeys(sent, s).patch, null);
    s.drawings = { A: [] };
    assert.deepEqual(changedKeys(sent, s).patch, { drawings: { A: [] } });
  }
});

// ---------- Saver ----------

// Merges a patch as the server's Store.Patch does, on a state without layouts.
function merge(stored, patch) {
  const set = (obj, changed) => {
    for (const [k, v] of Object.entries(changed)) {
      if (v === null) delete obj[k];
      else obj[k] = v;
    }
  };
  for (const [k, v] of Object.entries(patch)) {
    if (k === "settingsChanged") set((stored.settings ||= {}), v);
    else if (k === "settingsKeysChanged") for (const [m, fields] of Object.entries(v)) set(((stored.settings ||= {})[m] ||= {}), fields);
    else if (k === "listsChanged") {
      // What the sender took out goes, and what it added follows what is there. What it had before and
      // has now it did nothing to, as the store's merge reads it: when that is gone, someone took it out.
      for (const [key, lists] of Object.entries(v))
        for (const [name, c] of Object.entries(lists)) {
          const has = (stored[key] ||= {});
          if (c === null) delete has[name];
          else if (!has[name]) has[name] = c.to;
          else has[name] = [...has[name].filter((x) => !(c.from || []).includes(x) || c.to.includes(x)), ...c.to.filter((x) => !has[name].includes(x) && !(c.from || []).includes(x))];
        }
    }
    else if (k === "panesChanged") for (const [i, fields] of Object.entries(v)) set(((stored.panes ||= [])[i] ||= {}), fields);
    else if (k !== "drawings" || !v) stored[k] = v;
    else
      for (const [sym, list] of Object.entries(v)) {
        if (list === null) delete stored.drawings[sym];
        else (stored.drawings ||= {})[sym] = list;
      }
  }
}

// One browser tab on `server`. Its PATCHes wait until the test lets them through.
function tab(server, t) {
  const state = structuredClone(server);
  const patches = [], errors = [];
  let ready = async () => {};
  const saver = new Saver({
    state,
    ready: () => ready(),
    patch: (patch, keepalive) => {
      const body = structuredClone(patch);
      return new Promise((resolve, reject) =>
        patches.push({
          body,
          keepalive,
          ok() { merge(server, body); resolve(); },
          fail: () => reject(new Error("no server")),
          lost() { merge(server, body); reject(new Error("no answer")); },
        }),
      );
    },
    onError: (e) => errors.push(e.message),
    delay: 400,
    retry: 5000,
  });
  return {
    state, patches, errors, saver,
    setReady: (fn) => (ready = fn),
    tick: async (ms) => { t.mock.timers.tick(ms); await settle(); },
  };
}
beforeEach((t) => t.mock.timers.enable({ apis: ["setTimeout"] }));
const settle = () => new Promise((r) => setImmediate(r));

test("a save waits for more edits and sends them once", async (t) => {
  const server = base();
  const { state, patches, saver, tick } = tab(server, t);
  state.layout = "2v";
  saver.changed();
  await tick(300);
  state.settings.theme = "light";
  saver.changed();
  await tick(300);
  assert.equal(patches.length, 0);
  await tick(100);
  assert.deepEqual(patches.map((p) => p.body), [{ layout: "2v", settingsChanged: { theme: "light" } }]);
  patches[0].ok();
  await settle();
  saver.changed();
  await tick(60000);
  assert.equal(patches.length, 1, "nothing changed, nothing is sent");
});

test("two tabs keep each other's edits", async (t) => {
  const server = base();
  const a = tab(server, t), b = tab(server, t);
  a.state.watchlists.Main.push("US:AAPL");
  a.state.drawings["BINANCE:BTCUSDT"] = [];
  a.saver.changed();
  b.state.settings.theme = "light";
  b.state.drawings["US:AAPL"] = [{ id: "b" }];
  b.saver.changed();
  await a.tick(400);
  a.patches[0].ok();
  b.patches[0].ok();
  await settle();
  const want = base();
  want.watchlists.Main.push("US:AAPL");
  want.settings.theme = "light";
  want.drawings = { "BINANCE:BTCUSDT": [], "US:AAPL": [{ id: "b" }] };
  assert.deepEqual(server, want);
});

test("an edit during a PATCH is sent after it, never beside it", async (t) => {
  const server = base();
  const { state, patches, saver, tick } = tab(server, t);
  state.layout = "2v";
  saver.changed();
  await tick(400);
  state.layout = "4";
  saver.changed();
  await tick(10000);
  assert.equal(patches.length, 1);
  patches[0].ok();
  await settle();
  await tick(0);
  assert.deepEqual(patches[1].body, { layout: "4" });
  patches[1].ok();
  await settle();
  await tick(10000);
  assert.equal(patches.length, 2);
  assert.equal(server.layout, "4");
});

test("a failed PATCH is tried again by itself, and said once", async (t) => {
  const server = base();
  const { state, patches, errors, saver, tick } = tab(server, t);
  state.layout = "2v";
  saver.changed();
  await tick(400);
  for (let i = 0; i < 3; i++) {
    patches[i].fail();
    await settle();
    await tick(60000);
  }
  assert.deepEqual(errors, ["no server"]);
  patches[3].ok();
  await settle();
  assert.equal(server.layout, "2v");
  await tick(60000);
  assert.equal(patches.length, 4);
});

// A patch that the server refuses (too large, say) would otherwise be sent every 5 seconds for ever.
test("the tries of a save that keeps failing get further apart, up to a minute", async (t) => {
  const { state, patches, saver, tick } = tab(base(), t);
  const failsFor = async (seconds) => {
    const n = patches.length;
    patches[n - 1].fail();
    await settle();
    await tick(seconds * 1000 - 1);
    assert.equal(patches.length, n, `nothing is sent before ${seconds} s`);
    await tick(1);
    assert.equal(patches.length, n + 1, `it is sent again after ${seconds} s`);
  };
  state.layout = "2v";
  saver.changed();
  await tick(400);
  for (const seconds of [5, 10, 20, 40, 60, 60]) await failsFor(seconds);
  // An edit is tried at once all the same: it may be the one that makes the patch small enough.
  patches.at(-1).fail();
  await settle();
  state.layout = "4";
  saver.changed();
  await tick(400);
  assert.deepEqual(patches.at(-1).body, { layout: "4" });
  patches.at(-1).ok();
  await settle();
  state.layout = "1";
  saver.changed();
  await tick(400);
  await failsFor(5);
});

test("an edit after a failed PATCH goes with what failed", async (t) => {
  const server = base();
  const { state, patches, errors, saver, tick } = tab(server, t);
  state.layout = "2v";
  saver.changed();
  await tick(400);
  patches[0].fail();
  await settle();
  state.settings.theme = "light";
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[1].body, { layout: "2v", settingsChanged: { theme: "light" } });
  patches[1].fail();
  await settle();
  assert.equal(errors.length, 2, "the new edit isn't saved either, so it is said again");
});

// The server saved the patch and the answer got lost. Going back to the old value is then a change too.
test("undoing an edit whose PATCH failed reaches the server", async (t) => {
  const server = base();
  const { state, patches, saver, tick } = tab(server, t);
  state.layout = "2v";
  state.drawings["US:AAPL"] = [{ id: "b" }];
  state.drawings["FX:EURUSD"] = [{ id: "c" }];
  saver.changed();
  await tick(400);
  patches[0].lost();
  await settle();
  state.layout = "1";
  state.drawings["US:AAPL"] = [];
  delete state.drawings["FX:EURUSD"];
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server, base());
});

test("leaving sends an edit at once", async (t) => {
  const server = base();
  const { state, patches, saver, tick } = tab(server, t);
  assert.equal(saver.leave(), true);
  assert.equal(patches.length, 0);
  state.layout = "2v";
  saver.changed();
  assert.equal(saver.leave(), true);
  assert.equal(patches.length, 1, "in the same turn: the page may be gone in the next one");
  assert.equal(patches[0].keepalive, true);
  assert.equal(saver.leave(), true);
  await tick(400);
  assert.equal(patches.length, 1, "pagehide after beforeunload sends nothing twice");
});

test("leaving during a PATCH sends only what came after it", async (t) => {
  const server = base();
  const { state, patches, saver, tick } = tab(server, t);
  state.layout = "2v";
  saver.changed();
  await tick(400);
  state.settings.theme = "light";
  saver.changed();
  assert.equal(saver.leave(), true);
  assert.deepEqual(patches.map((p) => p.body), [{ layout: "2v" }, { settingsChanged: { theme: "light" } }]);
  // The page stays after all, and both fail.
  patches[0].fail();
  patches[1].fail();
  await settle();
  await tick(10000);
  assert.deepEqual(patches[2].body, { layout: "2v", settingsChanged: { theme: "light" } });
});

test("leaving while the save asks the server first", async (t) => {
  const server = base();
  const { state, patches, saver, tick, setReady } = tab(server, t);
  let answer;
  setReady(() => new Promise((r) => (answer = r)));
  state.layout = "2v";
  saver.changed();
  await tick(400);
  assert.equal(patches.length, 0);
  saver.leave();
  assert.equal(patches.length, 1);
  answer();
  await settle();
  assert.equal(patches.length, 1);
});

test("leaving isn't safe with a large patch under way or after a failure", async (t) => {
  const server = base();
  const { state, patches, saver, tick } = tab(server, t);
  state.strategies = { big: "€".repeat(30000) }; // 90,000 bytes
  saver.changed();
  assert.equal(saver.leave(), false);
  assert.equal(patches[0].keepalive, false);
  patches[0].ok();
  await settle();
  assert.equal(saver.leave(), true);
  state.layout = "2v";
  saver.changed();
  await tick(400);
  patches[1].fail();
  await settle();
  assert.equal(saver.leave(), false);
  await settle();
  assert.deepEqual(patches[2].body, { layout: "2v" }, "leaving tries once more");
  patches[2].ok();
  await settle();
  assert.equal(saver.leave(), true);
});

// Browsers refuse keepalive requests that have more than 64 KiB together.
test("two patches under way share the keepalive limit", async (t) => {
  const { state, patches, saver, tick } = tab(base(), t);
  state.strategies = { a: "x".repeat(40000) };
  saver.changed();
  await tick(400);
  state.paper = { a: "x".repeat(40000) };
  saver.changed();
  assert.equal(saver.leave(), false);
  assert.deepEqual(patches.map((p) => p.keepalive), [true, false]);
});

test("nothing is sent to a server that isn't ready", async (t) => {
  const server = base();
  const { state, patches, errors, saver, tick, setReady } = tab(server, t);
  setReady(async () => { throw new Error("another data folder"); });
  state.layout = "2v";
  saver.changed();
  await tick(400);
  await tick(5000);
  assert.equal(saver.leave(), false);
  await settle();
  assert.equal(patches.length, 0);
  assert.deepEqual(errors, ["another data folder"]);
  setReady(async () => {});
  await tick(60000);
  assert.deepEqual(patches[0].body, { layout: "2v" });
});

test("a default that the page fills in isn't a change", async (t) => {
  const server = base();
  const { state, patches, saver, tick } = tab(server, t);
  state.paper = { cash: 100000 };
  saver.assume("paper", state.paper);
  state.layout = "2v";
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[0].body, { layout: "2v" });
  patches[0].ok();
  await settle();
  state.paper.cash = 5;
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[1].body, { paper: { cash: 5 } });
});

// The server checks the alerts on a watchlist, so it needs the lists that a first run starts with.
test("defaults that the server needs are sent without an edit", async (t) => {
  const server = { settings: { theme: "dark" } };
  const { state, patches, saver, tick } = tab(server, t);
  state.watchlists = { Main: ["US:AAPL"] };
  state.activeWatchlist = "Main";
  saver.assume("watchlists", state.watchlists);
  saver.assume("activeWatchlist", state.activeWatchlist);
  saver.unsaved("watchlists", "activeWatchlist");
  await tick(400);
  assert.deepEqual(patches.map((p) => p.body), [{ activeWatchlist: "Main", listsChanged: { watchlists: { Main: { to: ["US:AAPL"] } } } }]);
  patches[0].ok();
  await settle();
  saver.changed();
  await tick(60000);
  assert.equal(patches.length, 1);
});

// Leaving sends the edit while a save asks the server, and the server stops after that.
test("a failed question with nothing left to send isn't a failure", async (t) => {
  const { state, patches, errors, saver, tick, setReady } = tab(base(), t);
  let refuse;
  setReady(() => new Promise((_, reject) => (refuse = reject)));
  state.layout = "2v";
  saver.changed();
  await tick(400);
  saver.leave();
  patches[0].ok();
  await settle();
  refuse(new Error("no server"));
  await settle();
  assert.deepEqual(errors, []);
  assert.equal(saver.leave(), true);
});

test("a save that was asking doesn't send beside the PATCH of leaving", async (t) => {
  const server = base();
  const { state, patches, saver, tick, setReady } = tab(server, t);
  let answer;
  setReady(() => new Promise((r) => (answer = r)));
  state.layout = "2v";
  saver.changed();
  await tick(400);
  saver.leave();
  state.layout = "4";
  saver.changed();
  answer();
  await settle();
  await tick(400);
  assert.equal(patches.length, 1);
  setReady(async () => {});
  patches[0].ok();
  await settle();
  await tick(0);
  assert.deepEqual(patches.map((p) => p.body), [{ layout: "2v" }, { layout: "4" }]);
  patches[1].ok();
  await settle();
  assert.equal(server.layout, "4");
});

test("which servers get this page's changes", () => {
  const health = { app: "tradecraft", dataDir: "/d", dataDirId: "d1", drawingsBySymbol: true, drawingsRev: true, stateChanges: true, patchNumbers: true };
  checkServer(health, "d1");
  // One that would store settingsChanged and panesChanged as keys of the state, and change nothing else.
  assert.throws(() => checkServer({ ...health, stateChanges: undefined }, "d1"), /earlier version/);
  // One that replaces a symbol's drawings whatever the page merged them with.
  assert.throws(() => checkServer({ ...health, drawingsRev: undefined }, "d1"), /earlier version/);
  checkServer({ ...health, dataDir: "/link-to-d" }, "d1");
  assert.throws(() => checkServer({ ...health, dataDir: "/e", dataDirId: "e1" }, "d1"), /another data folder, \/e/);
  // An earlier version reports neither, also on the same folder.
  assert.throws(() => checkServer({ app: "tradecraft", dataDir: "/d" }, "d1"), /earlier version/);
  assert.throws(() => checkServer({ app: "tradecraft", dataDir: "/d" }, undefined), /earlier version/);
  assert.throws(() => checkServer(null, "d1"), /earlier version/);
});

// ---------- saving a symbol's drawings ----------

const v2 = () => ({
  id: "a",
  type: "long",
  points: [{ time: 1, price: 100 }, { time: 2, price: 90 }],
  color: "#808080",
  rr: 3,
  target: 130,
  style: { width: 2, stopColor: "rgba(242,54,69,0.2)", levels: [{ value: 0.5, color: "#ff9800", visible: true }] },
  inputs: { accountSize: 1000, riskUnit: "percent" },
  locked: true,
  visibleOn: { minutes: true, hours: false },
  zzz: { kept: [1, null] },
});

test("drawingsToSave keeps fields it doesn't know", () => {
  assert.deepEqual(drawingsToSave([v2()]), [v2()]);
});

test("drawingsToSave drops done", () => {
  assert.deepEqual(drawingsToSave([{ ...v2(), done: true }]), [v2()]);
});

test("drawingsToSave copies", () => {
  const items = [v2()];
  const saved = drawingsToSave(items);
  saved[0].points[0].price = 5;
  saved[0].style.levels[0].color = "#000000";
  assert.deepEqual(items, [v2()]);
});

test("the v2 fixture survives a save", () => {
  const { drawings } = JSON.parse(
    readFileSync(new URL("../../internal/state/testdata/drawings-v2.json", import.meta.url), "utf8"),
  );
  assert.ok(Object.keys(drawings).length > 0);
  for (const [symbol, list] of Object.entries(drawings)) {
    assert.deepEqual(JSON.parse(JSON.stringify(drawingsToSave(list))), list, symbol);
  }
});

test("drawingsToSave keeps what isn't a drawing as it is", () => {
  const items = [null, 5, "ab", [1, { done: true }], { ...v2(), done: true }];
  const saved = drawingsToSave(items);
  assert.deepEqual(saved, [null, 5, "ab", [1, { done: true }], v2()]);
  saved[3][1].done = false;
  assert.equal(items[3][1].done, true);
});

// ---------- layouts ----------

const layoutsFixture = () =>
  JSON.parse(readFileSync(new URL("../../internal/state/testdata/layouts.json", import.meta.url), "utf8"));

test("the browser's saver sends nothing for layouts it didn't change", async (t) => {
  const server = layoutsFixture();
  const a = tab(server, t);
  a.state.watchlists.Main.push("US:MSFT");
  a.state.panes[1].tf = "1h";
  a.saver.changed();
  await a.tick(400);
  const main = a.state.watchlists.Main;
  assert.deepEqual(a.patches[0].body, { listsChanged: { watchlists: { Main: { from: main.slice(0, -1), to: main } } }, panesChanged: { 1: { tf: "1h" } } });
  a.patches[0].ok();
  await settle();
  // The layouts, the templates and the id of the open layout are as they were, key for key.
  const { layouts, layoutId, indicatorTemplates, drawingTemplates, chartTemplates } = layoutsFixture();
  assert.deepEqual(
    { layouts: server.layouts, layoutId: server.layoutId, indicatorTemplates: server.indicatorTemplates, drawingTemplates: server.drawingTemplates, chartTemplates: server.chartTemplates },
    { layouts, layoutId, indicatorTemplates, drawingTemplates, chartTemplates },
  );
});

test("the browser's saver keeps a pane's heights and look.utc", async (t) => {
  const server = layoutsFixture();
  const a = tab(server, t);
  a.state.panes[0].tf = "15m";
  a.saver.changed();
  await a.tick(400);
  // It sends the field it changed, and the server's chart keeps the rest.
  assert.deepEqual(a.patches[0].body, { panesChanged: { 0: { tf: "15m" } } });
  a.patches[0].ok();
  await settle();
  const pane = server.panes[0];
  const was = layoutsFixture().panes[0];
  assert.deepEqual(pane, { ...was, tf: "15m" });
  assert.deepEqual(pane.heights, { "": 1, r1: 0.4 });
  assert.equal(pane.look.utc, false);
  assert.deepEqual(pane.compareOpts, was.compareOpts);
});

test("a 409 for the layout says to reload, and the page goes on saving all but its charts", async (t) => {
  const state = layoutsFixture();
  const patches = [], errors = [];
  const refusal = () => Object.assign(new Error("the layout was opened elsewhere; reload to go on"), { status: 409, staleLayout: true });
  const charts = (patch) => ["layout", "panes", "panesChanged", "active"].some((k) => Object.hasOwn(patch, k));
  const saver = new Saver({
    state,
    ready: async () => {},
    // The server's rule: a PATCH with the charts is refused whole, one without them is taken.
    patch: (patch) => (patches.push(structuredClone(patch)), charts(patch) ? Promise.reject(refusal()) : Promise.resolve()),
    onError: (e) => errors.push(e),
  });
  const tick = async (ms) => { t.mock.timers.tick(ms); await settle(); };
  assert.equal(saver.chartsChanged(), false);
  state.panes[0].tf = "15m";
  state.watchlists.Main.push("US:MSFT");
  saver.changed();
  await tick(400);
  assert.equal(errors.length, 1);
  assert.equal(errors[0].staleLayout, true);
  assert.equal(saver.stale, true);
  // The refused PATCH changed nothing, so the watchlists go again at once, without the charts.
  await tick(0);
  assert.equal(patches.length, 2);
  assert.deepEqual(Object.keys(patches[0]).sort(), ["listsChanged", "panesChanged"]);
  assert.deepEqual(patches[1], { listsChanged: patches[0].listsChanged });
  // The charts aren't tried again, however long the page stays.
  await tick(5000);
  await tick(60000);
  assert.equal(patches.length, 2);
  // A later edit of a chart sends nothing, and the page is told once per edit to say so again.
  assert.equal(saver.chartsChanged(), false);
  state.panes[0].tf = "1h";
  saver.changed();
  assert.equal(saver.chartsChanged(), true);
  assert.equal(saver.chartsChanged(), false);
  await tick(400);
  assert.equal(patches.length, 2);
  // A later edit of anything else is saved as ever.
  state.settings = { ...state.settings, theme: "light" };
  state.active = 1;
  saver.changed();
  await tick(400);
  assert.equal(patches.length, 3);
  assert.deepEqual(patches[2], { settingsChanged: { theme: "light" } });
  assert.equal(errors.length, 1);
  // Leaving has nothing left to send but the charts, which a reload is for.
  assert.equal(saver.leave(), true);
  await settle();
  assert.equal(patches.length, 3);
});

test("after a 409 for the layout the page still saves its drawings", async (t) => {
  const state = layoutsFixture();
  const server = { rev: "r1", drawings: {} };
  const patches = [], errors = [];
  const saver = new Saver({
    state,
    ready: async () => {},
    patch: async (patch, _keepalive, rev) => {
      patches.push(structuredClone(patch));
      if (["layout", "panes", "active"].some((k) => Object.hasOwn(patch, k)))
        throw Object.assign(new Error("reload to go on"), { status: 409, staleLayout: true });
      if (patch.drawings) {
        assert.equal(rev, server.rev);
        Object.assign(server.drawings, patch.drawings);
      }
    },
    fetchDrawings: async () => structuredClone(server),
    onError: (e) => errors.push(e.message),
  });
  const tick = async (ms) => { t.mock.timers.tick(ms); await settle(); };
  state.active = 0;
  (state.drawings ||= {})["US:AAPL"] = [{ id: "d1", type: "hline", points: [{ t: 1, p: 2 }] }];
  saver.changed();
  await tick(400);
  await tick(0);
  assert.deepEqual(errors, ["reload to go on"]);
  assert.deepEqual(server.drawings["US:AAPL"], state.drawings["US:AAPL"]);
  assert.equal(patches.some((p, i) => i > 0 && Object.hasOwn(p, "active")), false);
});

test("a refusal for the layout comes after another failure of the same edits", async (t) => {
  const state = layoutsFixture();
  const errors = [];
  let answer = () => Promise.reject(new Error("no server"));
  const saver = new Saver({ state, ready: async () => {}, patch: () => answer(), onError: (e) => errors.push(e.message) });
  const tick = async (ms) => { t.mock.timers.tick(ms); await settle(); };
  state.active = 0;
  saver.changed();
  await tick(400);
  assert.deepEqual(errors, ["no server"]);
  answer = () => Promise.reject(Object.assign(new Error("reload to go on"), { status: 409, staleLayout: true }));
  await tick(5000);
  assert.deepEqual(errors, ["no server", "reload to go on"]);
  await tick(60000);
  assert.deepEqual(errors, ["no server", "reload to go on"]);
});

// ---------- only what changed in the settings and in a chart ----------

// Finding 1 of the state audit. The desktop app writes into the settings and into every chart what this page
// keeps without reading it. The page's copy is as old as its tab, so it sends the members and the fields that
// its user changed, and no whole value that would take back what the desktop app did since.
test("a changed setting goes alone, and a removed one as null", () => {
  const s = { ...base(), settings: { theme: "dark", bars: 3000, look: { grid: "both" }, autosave: false } };
  const sent = snapshot(s);
  s.settings.theme = "light";
  delete s.settings.bars;
  s.settings.look = { grid: "none" };
  const { patch, next } = changedKeys(sent, s);
  assert.deepEqual(patch, { settingsChanged: { theme: "light", bars: null }, settingsKeysChanged: { look: { grid: "none" } } });
  assert.equal(changedKeys(next, s).patch, null);
  // Replacing the object by one with the same members changes nothing.
  s.settings = { ...s.settings };
  assert.equal(changedKeys(next, s).patch, null);
});

test("a chart's changed fields go by its index", () => {
  const s = { ...base(), panes: [
    { symbol: "A", tf: "1h", indicators: [], drawings: [{ id: "own" }], heights: { "": 1 } },
    { symbol: "B", tf: "1D", log: true },
  ] };
  const sent = snapshot(s);
  s.panes[0].tf = "4h";
  s.panes[1].symbol = "C";
  delete s.panes[1].log;
  const { patch, next } = changedKeys(sent, s);
  assert.deepEqual(patch, { panesChanged: { 0: { tf: "4h" }, 1: { symbol: "C", log: null } } });
  assert.equal(changedKeys(next, s).patch, null);
});

test("a smaller grid sends no charts, and a chart that comes back sends what differs from when it left", () => {
  const s = { ...base(), layout: "2v", panes: [{ symbol: "A", tf: "1h" }, { symbol: "B", tf: "1D" }] };
  let sent = snapshot(s);
  // One chart: the second stays in the server's list, beyond the grid.
  s.layout = "1";
  s.panes = [s.panes[0]];
  let { patch, next } = changedKeys(sent, s);
  assert.deepEqual(patch, { layout: "1" });
  sent = next;
  // Two again, the second made anew: only what isn't as the server's second chart is.
  s.layout = "2v";
  s.panes = [s.panes[0], { symbol: "B", tf: "4h", indicators: [] }];
  ({ patch, next } = changedKeys(sent, s));
  assert.deepEqual(patch, { layout: "2v", panesChanged: { 1: { tf: "4h", indicators: [] } } });
  // A chart that the server never had goes with all its fields.
  s.panes.push({ symbol: "C", tf: "1W" });
  assert.deepEqual(changedKeys(next, s).patch, { panesChanged: { 2: { symbol: "C", tf: "1W" } } });
});

test("a chart that comes back in a larger grid keeps what this page never edits", () => {
  // The second chart has drawings of its own, pane heights, compare options and a sync tag, from the
  // desktop app. The grid goes to one chart and back to two in one tab, and the new second chart is made
  // from the first. The page sent null for all four, which deleted them.
  const s = { ...base(), layout: "2v", panes: [
    { symbol: "A", tf: "1h", indicators: [] },
    { symbol: "B", tf: "1D", indicators: [{ id: "rsi", uid: "u" }], drawings: [{ id: "own1", type: "hline" }], heights: { u: 120 }, compareOpts: { X: {} }, syncGroup: "g" },
  ] };
  let sent = snapshot(s);
  s.layout = "1";
  s.panes = [s.panes[0]];
  let { patch, next } = changedKeys(sent, s);
  assert.deepEqual(patch, { layout: "1" });
  sent = next;
  s.layout = "2v";
  s.panes = [s.panes[0], paneLike(s.panes[0], "4h")];
  ({ patch, next } = changedKeys(sent, s));
  assert.deepEqual(patch, { layout: "2v", panesChanged: { 1: { symbol: "A", tf: "4h", indicators: [] } } });
  // And a second time nothing is left to send.
  assert.equal(changedKeys(next, s).patch, null);
});

test("a chart beyond the grid at load is compared with what the server has of it", async (t) => {
  // The file has a second chart, which the grid of one doesn't show. The page's list has the shown chart
  // alone by the time it starts saving, so the stored chart wasn't in the snapshot: a larger grid sent the
  // new chart's fields only, and the stored chart's compare and log scale stayed under them.
  const server = { ...base(), layout: "1", panes: [
    { symbol: "A", tf: "1h", indicators: [] },
    { symbol: "B", tf: "1D", indicators: [], compare: ["X"], log: true, drawings: [{ id: "own1" }], heights: { u: 120 } },
  ] };
  const loaded = snapshot(server);
  const state = structuredClone(server);
  state.panes = [state.panes[0]]; // what the page shows
  const patches = [];
  const saver = new Saver({ state, loaded, ready: async () => {}, patch: async (patch) => { patches.push(structuredClone(patch)); }, onError: () => {} });
  saver.changed();
  t.mock.timers.tick(400);
  await settle();
  assert.deepEqual(patches, [], "showing fewer charts is no edit");
  state.layout = "2v";
  state.panes = [state.panes[0], paneLike(state.panes[0], "4h")];
  saver.changed();
  t.mock.timers.tick(400);
  await settle();
  assert.deepEqual(patches, [{ layout: "2v", panesChanged: { 1: { symbol: "A", tf: "4h", compare: null, log: null } } }]);
});

test("settings or panes that are no object and no list go whole, as a key", () => {
  const s = { layout: "1", settings: null, panes: null };
  const sent = snapshot(s);
  assert.equal(changedKeys(sent, s).patch, null);
  s.settings = { theme: "dark" };
  s.panes = [{ symbol: "A" }];
  // The keys are gone, and the members and fields are all new.
  assert.deepEqual(changedKeys(sent, s).patch, { settings: null, panes: null, settingsChanged: { theme: "dark" }, panesChanged: { 0: { symbol: "A" } } });
});

test("a failed PATCH sends its settings and chart fields again, whatever they are by then", async (t) => {
  const server = { ...base(), settings: { theme: "dark", bars: 3000 }, panes: [{ symbol: "A", tf: "1h" }] };
  const { state, patches, saver, tick } = tab(server, t);
  state.settings.theme = "light";
  state.panes[0].tf = "4h";
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[0].body, { settingsChanged: { theme: "light" }, panesChanged: { 0: { tf: "4h" } } });
  patches[0].lost(); // it arrived, and the page doesn't know
  await settle();
  // The user takes both back, and changes another setting.
  state.settings.theme = "dark";
  state.settings.bars = 500;
  state.panes[0].tf = "1h";
  saver.changed();
  await tick(5000);
  assert.deepEqual(patches[1].body, { settingsChanged: { theme: "dark", bars: 500 }, panesChanged: { 0: { tf: "1h" } } });
  patches[1].ok();
  await settle();
  assert.deepEqual(server.settings, { theme: "dark", bars: 500 });
  assert.deepEqual(server.panes, [{ symbol: "A", tf: "1h" }]);
});

test("the desktop's work in the settings and a chart survives the page's edits", async (t) => {
  const server = layoutsFixture();
  const a = tab(server, t);
  // After the tab was loaded: autosave off, drawings synced in the layout, an indicator and a drawing.
  server.settings = { ...server.settings, autosave: false, drawingsSync: "layout" };
  server.panes[0] = { ...server.panes[0], indicators: [...(server.panes[0].indicators || []), { uid: "new", id: "rsi" }], drawings: [{ id: "own1" }] };
  const want = structuredClone(server);
  a.state.settings.theme = a.state.settings.theme === "light" ? "dark" : "light";
  a.state.panes[0].tf = "15m";
  a.saver.changed();
  await a.tick(400);
  a.patches[0].ok();
  await settle();
  want.settings.theme = a.state.settings.theme;
  want.panes[0].tf = "15m";
  assert.deepEqual(server, want);
});

test("a chart that the page makes for a larger grid has none of what the page doesn't edit", () => {
  const first = { symbol: "A", tf: "1h", type: "candles", indicators: [{ uid: "u", id: "ema" }], compare: ["B"], log: true,
    drawings: [{ id: "own" }], heights: { "": 1 }, compareOpts: { B: { scale: "price" } }, syncGroup: "g", look: { utc: true } };
  assert.deepEqual(paneLike(first, "4h"), { symbol: "A", tf: "4h", type: "candles", indicators: [], compare: ["B"], log: true, look: { utc: true } });
  assert.deepEqual(paneLike(undefined, "1D"), { tf: "1D", indicators: [] });
  assert.equal(first.drawings.length, 1);
});

// ---------- what several writers share: the look, the watchlists, a state without charts ----------

test("a setting that holds several goes key by key", () => {
  const s = { ...base(), settings: { theme: "dark", look: { grid: "both", up: "#0f0", marginTop: 10 }, csv: { sep: "," } } };
  const sent = snapshot(s);
  s.settings.look = { grid: "none", marginTop: 10, down: "#f00" };
  const { patch, next } = changedKeys(sent, s);
  // marginTop, which the desktop app may have changed since this tab was loaded, isn't sent.
  assert.deepEqual(patch, { settingsKeysChanged: { look: { grid: "none", down: "#f00", up: null } } });
  assert.equal(changedKeys(next, s).patch, null);
  // An object that the settings didn't have goes key by key too, and the server makes it.
  s.settings.fresh = { a: 1 };
  assert.deepEqual(changedKeys(next, s).patch, { settingsKeysChanged: { fresh: { a: 1 } } });
  // What was an object and is none any more, or the other way round, goes whole.
  s.settings.csv = "tabs";
  delete s.settings.fresh;
  assert.deepEqual(changedKeys(next, s).patch, { settingsChanged: { csv: "tabs" } });
  const flat = snapshot(s);
  s.settings.csv = { sep: ";" };
  assert.deepEqual(changedKeys(flat, s).patch, { settingsChanged: { csv: { sep: ";" } } });
});

test("the keys of a look whose PATCH failed go again, whatever they are by then", async (t) => {
  const server = { ...base(), settings: { theme: "dark", look: { grid: "both", up: "#0f0", marginTop: 10 } } };
  const { state, patches, saver, tick } = tab(server, t);
  server.settings.look.marginTop = 33; // the desktop app, after this tab was loaded
  state.settings.look = { grid: "none", marginTop: 10 };
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[0].body, { settingsKeysChanged: { look: { grid: "none", up: null } } });
  patches[0].lost(); // it arrived
  await settle();
  state.settings.look = { grid: "both", up: "#0f0", marginTop: 10 }; // and the user takes both back
  await tick(5000);
  assert.deepEqual(patches[1].body, { settingsKeysChanged: { look: { grid: "both", up: "#0f0" } } });
  patches[1].ok();
  await settle();
  assert.deepEqual(server.settings.look, { grid: "both", up: "#0f0", marginTop: 33 });
});

test("only the watchlists that changed are sent, each as it was and as it is", () => {
  const s = { ...base(), watchlists: { Main: ["A", "B"], Other: ["O"], Old: ["X"] }, watchlistFlags: { red: ["A"] } };
  const sent = snapshot(s);
  s.watchlists.Main = ["B", "C"];
  delete s.watchlists.Old;
  s.watchlists.New = ["N"];
  s.watchlistFlags.red.push("B");
  const { patch, next } = changedKeys(sent, s);
  assert.deepEqual(patch, {
    listsChanged: {
      watchlists: { Main: { from: ["A", "B"], to: ["B", "C"] }, New: { to: ["N"] }, Old: null },
      watchlistFlags: { red: { from: ["A"], to: ["A", "B"] } },
    },
  });
  assert.equal(changedKeys(next, s).patch, null);
  // Lists that aren't lists of different texts can't be said that way: the key goes whole.
  s.watchlists.Main = ["B", "B"];
  assert.deepEqual(changedKeys(next, s).patch, { watchlists: s.watchlists });
  s.watchlists = null;
  assert.deepEqual(changedKeys(next, s).patch, { watchlists: null });
});

test("a symbol added elsewhere to the same watchlist survives this tab's edit", async (t) => {
  const server = { ...base(), watchlists: { Main: ["A", "B"], Other: ["O"] } };
  const { state, patches, saver, tick } = tab(server, t);
  server.watchlists.Main = ["A", "DESK", "B"]; // the desktop app, after this tab was loaded
  server.watchlists.Other.push("DESK2");
  state.watchlists.Main = ["B", "PAGE"];
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.watchlists, { Main: ["DESK", "B", "PAGE"], Other: ["O", "DESK2"] });
});

test("a watchlist whose PATCH got no answer is sent from what it may be by now", async (t) => {
  for (const arrived of [false, true]) {
    const server = { ...base(), watchlists: { Main: ["A", "B"], Gone: ["G"] } };
    const { state, patches, saver, tick } = tab(server, t);
    state.watchlists.Main = ["B", "ADDED"]; // A out, ADDED in
    delete state.watchlists.Gone;
    saver.changed();
    await tick(400);
    if (arrived) patches[0].lost();
    else patches[0].fail();
    await settle();
    server.watchlists.Main.push("DESK");
    state.watchlists.Main = ["A", "B", "LATER"]; // the user takes both back, and adds another
    await tick(5000);
    assert.deepEqual(patches[1].body, {
      listsChanged: { watchlists: { Main: { from: ["B", "ADDED"], to: ["A", "B", "LATER"] }, Gone: null } },
    });
    patches[1].ok();
    await settle();
    assert.deepEqual([...server.watchlists.Main].sort(), ["A", "B", "DESK", "LATER"], `arrived: ${arrived}`);
    assert.equal(server.watchlists.Gone, undefined);
    saver.changed();
    await tick(60000);
    assert.equal(patches.length, 2);
  }
});

// The page's add button pushes into the list that the state has. What a PATCH without an answer sent is
// remembered as it was then: kept as the page's own array, it changed with the page, and a symbol that was
// taken out, arrived as taken out, and was added again in place looked as if it had never been sent out.
test("a symbol added back in place after a lost answer reaches the server", async (t) => {
  for (const arrived of [false, true]) {
    const server = { ...base(), watchlists: { Main: ["A", "B"] }, activeWatchlist: "Main" };
    const { state, patches, saver, tick } = tab(server, t);
    state.watchlists.Main = state.watchlists.Main.filter((x) => x !== "A");
    saver.changed();
    await tick(400);
    assert.deepEqual(patches[0].body, { listsChanged: { watchlists: { Main: { from: ["A", "B"], to: ["B"] } } } });
    if (arrived) patches[0].lost();
    else patches[0].fail();
    await settle();
    addSymbol(state, "A"); // pushes into the same array
    state.watchlists.Main.push("C");
    saver.changed();
    await tick(5000);
    patches[1].ok();
    await settle();
    assert.deepEqual([...server.watchlists.Main].sort(), ["A", "B", "C"], `arrived: ${arrived}, sent ${JSON.stringify(patches[1].body)}`);
    saver.changed();
    await tick(60000);
    assert.equal(patches.length, 2);
  }
});

// S-N1 of the second review. With no charts on the server the page shows a default chart of its own, and
// counted it as sent: the first edit went as {"panesChanged":{"0":{"tf":"4h"}}}, which the server refuses,
// having no chart 0 and getting no symbol. The page's own chart goes whole with its first edit.
for (const [name, fromServer] of Object.entries({
  "an empty state": {},
  "watchlists only": { watchlists: { Main: ["X"] }, activeWatchlist: "Main" },
  "a layout without charts": { layoutId: "A", layouts: { A: { name: "a" } }, settings: { theme: "dark" } },
})) {
  test(`a default chart goes whole with its first edit: ${name}`, async (t) => {
    // As App.init and startSaving do.
    const chart = { symbol: "BINANCE:BTCUSDT", tf: "1D", type: "candles", indicators: [{ uid: "a", id: "ema", params: { length: 21 } }] };
    const state = { layout: "1", panes: [structuredClone(chart)], watchlists: { Main: ["D"] }, activeWatchlist: "Main", drawings: {}, settings: {}, paper: null, strategies: {}, ...structuredClone(fromServer) };
    const loaded = snapshot(state);
    state.active = 0;
    const bodies = [];
    const saver = new Saver({
      state,
      loaded,
      ownCharts: !Array.isArray(fromServer.panes) || !fromServer.panes.length,
      ready: async () => {},
      patch: async (p) => void bodies.push(structuredClone(p)),
      onError: (e) => assert.fail(e),
    });
    saver.changed();
    t.mock.timers.tick(400);
    await settle();
    assert.deepEqual(bodies, [], "the default chart alone is nothing to send");
    state.panes[0].tf = "4h";
    saver.changed();
    t.mock.timers.tick(400);
    await settle();
    assert.deepEqual(bodies, [{ panesChanged: { 0: { ...chart, tf: "4h" } } }]);
    state.panes[0].type = "line";
    saver.changed();
    t.mock.timers.tick(400);
    await settle();
    assert.deepEqual(bodies[1], { panesChanged: { 0: { type: "line" } } });
  });
}

test("charts that came from the server are sent by their changed fields", async (t) => {
  const server = base();
  const state = structuredClone(server);
  const bodies = [];
  const saver = new Saver({ state, loaded: snapshot(state), ownCharts: false, ready: async () => {}, patch: async (p) => void bodies.push(p), onError: (e) => assert.fail(e) });
  state.panes[0].tf = "4h";
  saver.changed();
  t.mock.timers.tick(400);
  await settle();
  assert.deepEqual(bodies, [{ panesChanged: { 0: { tf: "4h" } } }]);
});

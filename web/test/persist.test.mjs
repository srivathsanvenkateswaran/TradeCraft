import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { snapshot, changedKeys, checkServer, Saver, drawingsToSave, layoutHeaders, openLayoutId } from "../js/persist.js";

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
  s.watchlists.Main.push("US:AAPL");
  assert.deepEqual(changedKeys(sent, s).patch, { watchlists: { Main: ["BINANCE:BTCUSDT", "US:AAPL"] } });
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
  assert.deepEqual(patch, { settings: { theme: "light" } });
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

// Merges a patch as the server's Store.Patch does.
function merge(stored, patch) {
  for (const [k, v] of Object.entries(patch)) {
    if (k !== "drawings" || !v) stored[k] = v;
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
  assert.deepEqual(patches.map((p) => p.body), [{ layout: "2v", settings: { theme: "light" } }]);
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
  assert.deepEqual(patches[1].body, { layout: "2v", settings: { theme: "light" } });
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
  assert.deepEqual(patches.map((p) => p.body), [{ layout: "2v" }, { settings: { theme: "light" } }]);
  // The page stays after all, and both fail.
  patches[0].fail();
  patches[1].fail();
  await settle();
  await tick(10000);
  assert.deepEqual(patches[2].body, { layout: "2v", settings: { theme: "light" } });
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
  assert.deepEqual(patches.map((p) => p.body), [{ watchlists: { Main: ["US:AAPL"] }, activeWatchlist: "Main" }]);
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
  const health = { app: "tradecraft", dataDir: "/d", dataDirId: "d1", drawingsBySymbol: true, drawingsRev: true };
  checkServer(health, "d1");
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
  assert.deepEqual(Object.keys(a.patches[0].body).sort(), ["panes", "watchlists"]);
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
  const pane = a.patches[0].body.panes[0];
  const was = layoutsFixture().panes[0];
  assert.deepEqual(pane, { ...was, tf: "15m" });
  assert.deepEqual(pane.heights, { "": 1, r1: 0.4 });
  assert.equal(pane.look.utc, false);
  assert.deepEqual(pane.compareOpts, was.compareOpts);
  assert.deepEqual(pane.indicators[0].styles, was.indicators[0].styles);
});

test("the browser names the layout it loaded", () => {
  assert.deepEqual(layoutHeaders(layoutsFixture()), { "X-TradeCraft-Layout": "k3J9xQ2a" });
  // A header holds no more than ASCII, so an id from elsewhere is escaped.
  assert.deepEqual(layoutHeaders({ layoutId: "é, ü", layouts: { "é, ü": {} } }), { "X-TradeCraft-Layout": "%C3%A9%2C%20%C3%BC" });
  // A state without layouts names none, and its charts are saved as ever.
  for (const state of [base(), { layoutId: null }, { layoutId: 7 }, { layoutId: "A" }, { layoutId: "A", layouts: {} }, { layoutId: "A", layouts: [] },
    { layoutId: "A", layouts: { A: 7, B: null, C: [] } }, undefined])
    assert.deepEqual(layoutHeaders(state), {});
});

// The server's rule for a layoutId that names no layout (internal/state, OpenLayoutID), whose mirror the
// page then shows: the layout opened last, and of several the one with the smallest id.
test("the layout the browser loaded when layoutId names none", () => {
  const panes = { panes: [] };
  for (const [state, want] of [
    [{ layoutId: "gone", layouts: { A: { ...panes, opened: 5 }, B: { ...panes, opened: 9 }, C: panes } }, "B"],
    [{ layouts: { C: panes, A: panes, B: panes } }, "A"],
    [{ layoutId: 7, layouts: { C: { ...panes, opened: 3 }, odd: 1, B: { ...panes, opened: 3 }, A: { ...panes, opened: 1 } } }, "B"],
    [{ layoutId: "B", layouts: { A: { ...panes, opened: 9 }, B: panes } }, "B"],
    [{ layoutId: "odd", layouts: { odd: 1, "é": panes, z: panes, Z: { opened: "9" } } }, "Z"],
  ]) {
    assert.equal(openLayoutId(state), want);
    assert.deepEqual(layoutHeaders(state), { "X-TradeCraft-Layout": want });
  }
});

test("a 409 for the layout says to reload, and the page goes on saving all but its charts", async (t) => {
  const state = layoutsFixture();
  const patches = [], errors = [];
  const refusal = () => Object.assign(new Error("the layout was opened elsewhere; reload to go on"), { status: 409, staleLayout: true });
  const charts = (patch) => ["layout", "panes", "active"].some((k) => Object.hasOwn(patch, k));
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
  assert.deepEqual(Object.keys(patches[0]).sort(), ["panes", "watchlists"]);
  assert.deepEqual(patches[1], { watchlists: state.watchlists });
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
  assert.deepEqual(patches[2], { settings: state.settings });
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

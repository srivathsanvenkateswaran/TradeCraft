// Round trips of stage 3's layouts with today's browser version. The desktop app wrote the two states that the
// page opens here (internal/state's TestTheStage3FixturesAreTheAppsWrite); what the page's saver sends after
// an edit goes to internal/state/testdata/stage3-browser.json, which internal/state's tests give to the
// store as the server does. TRADECRAFT_UPDATE_FIXTURES=1 writes that file again.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";
import { Saver, layoutHeaders, snapshot } from "../js/persist.js";
import { chartCount, gridFor, panesFor } from "../js/layouts.js";

const testdata = new URL("../../internal/state/testdata/", import.meta.url);
const appState = (name) => JSON.parse(readFileSync(new URL(name, testdata), "utf8"));

const settle = () => new Promise((resolve) => setImmediate(resolve));

// open is the page on a state as the server sends it: its charts are the ones its grid shows (app.js setLayout
// and collectPanes), and its saver sends what changes. It returns the state, the patches the saver sent with
// the headers the page gives them, and a function that lets time pass.
function open(state, t) {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"] });
  const loaded = snapshot(state); // before the charts become the shown ones, as app.js takes it
  state.panes = panesFor(state.layout, state.panes);
  const headers = layoutHeaders(state);
  const sent = [];
  const saver = new Saver({
    state,
    loaded,
    ready: async () => {},
    patch: async (body) => void sent.push({ headers, body: structuredClone(body) }),
    onError: (e) => assert.fail(e.message),
  });
  const tick = async (ms) => { t.mock.timers.tick(ms); await settle(); await settle(); };
  return { state, saver, sent, tick };
}

// The server's PATCH for what the page sent: the top-level keys of the body replace the state's.
const applied = (state, body) => ({ ...structuredClone(state), ...structuredClone(body) });

const saves = {};

test("the browser opens the app's layout", (t) => {
  const app = appState("stage3-app.json");
  const { state } = open(structuredClone(app), t);
  // TradingView's 2-3-l: five charts, drawn in the page's grid of six.
  assert.equal(state.layout, "2-3-l");
  assert.equal(chartCount(state.layout), 5);
  assert.equal(gridFor(state.layout), "6");
  assert.equal(state.panes.length, 5);
  assert.deepEqual(state.panes, app.panes);
  // The page draws a chart's compares as percent lines, every one of them, by the symbols.
  assert.deepEqual(state.panes[0].compare, ["BINANCE:ETHUSDT", "US:AAPL", "US:SPY"]);
  // The page has the global drawings only: the layout's own are in its layout, which the page doesn't read.
  assert.deepEqual(Object.keys(state.drawings), ["BINANCE:BTCUSDT"]);
  assert.equal(state.drawings["BINANCE:BTCUSDT"][0].pane, "r1");
  assert.deepEqual(state.settings.look, { grid: "horz", symbolLabels: true });
  assert.equal(state.active, 1);
});

test("the browser's save sends no layouts", async (t) => {
  const app = appState("stage3-app.json");
  const { state, saver, sent, tick } = open(structuredClone(app), t);
  state.panes[0].tf = "15m";
  saver.changed();
  await tick(400);
  assert.equal(sent.length, 1);
  assert.deepEqual(sent[0].headers, { "X-TradeCraft-Layout": "five" });
  // The page sends the charts it changed, and of them what changed; the rest is the server's.
  assert.equal(Object.hasOwn(sent[0].body, "layouts"), false);
  assert.deepEqual(sent[0].body, { panesChanged: { 0: { tf: "15m" } } });
  const after = applied(app, sent[0].body);
  for (const k of ["layouts", "layoutId", "indicatorTemplates", "drawingTemplates", "chartTemplates", "drawings", "settings"])
    assert.deepEqual(after[k], app[k], k);
  saves.fiveCharts = sent[0];
});

test("the browser's save of a grid newer than it has its first chart", async (t) => {
  const app = appState("stage3-app-unknown.json");
  const { state, saver, sent, tick } = open(structuredClone(app), t);
  assert.equal(state.layout, "20c5");
  assert.equal(chartCount(state.layout), 1);
  assert.equal(state.panes.length, 1);
  state.panes[0].tf = "1W";
  saver.changed();
  await tick(400);
  assert.equal(sent.length, 1);
  assert.deepEqual(sent[0].headers, { "X-TradeCraft-Layout": "later" });
  assert.deepEqual(sent[0].body, { panesChanged: { 0: { tf: "1W" } } });
  saves.unknownGrid = sent[0];
});

// What the saver sent, for internal/state's tests of the store, which run on the committed file.
test("the browser's saves are the ones internal/state reads", () => {
  assert.deepEqual(Object.keys(saves).sort(), ["fiveCharts", "unknownGrid"]);
  const file = new URL("stage3-browser.json", testdata);
  const want = JSON.stringify(saves, null, 2) + "\n";
  if (process.env.TRADECRAFT_UPDATE_FIXTURES === "1") writeFileSync(file, want);
  assert.equal(readFileSync(file, "utf8"), want, "stage3-browser.json isn't what the saver sends; TRADECRAFT_UPDATE_FIXTURES=1 writes it");
});

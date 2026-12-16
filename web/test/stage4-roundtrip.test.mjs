// Round trips of stage 4's keys with today's browser version, as stage3.test.mjs has them for stage 3. The
// desktop app wrote the state and the alerts that the page opens here (internal/state's
// TestTheStage4FixtureIsTheAppsWrite, internal/alerts' alerts-stage4-app.json); what the page sends goes to
// internal/state/testdata/stage4-from-browser.json and internal/alerts/testdata/alerts-from-browser.json,
// which the Go tests give to the store, the alerts and the paper engine as the server does
// (TestTheAppReadsTheBrowsersState, TestTheAppReadsTheBrowsersAlerts, TestNothingFillsTwice).
// TRADECRAFT_UPDATE_FIXTURES=1 writes those two files again.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";
import { Saver, layoutHeaders, snapshot } from "../js/persist.js";
import { panesFor } from "../js/layouts.js";
import { listSymbols, moveSymbol } from "../js/watchlist.js";
import { api } from "../js/api.js";
import { placeOrder } from "../js/paperclient.js";
import { TRIGGER_LABEL, createBody, toggleBody } from "../js/alertsbody.js";

const stateData = new URL("../../internal/state/testdata/", import.meta.url);
const alertsData = new URL("../../internal/alerts/testdata/", import.meta.url);
const read = (dir, name) => JSON.parse(readFileSync(new URL(name, dir), "utf8"));

const settle = () => new Promise((resolve) => setImmediate(resolve));

// The page on a state as the server sends it (stage3.test.mjs's open).
function open(state, t) {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"] });
  const loaded = snapshot(state);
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

const STAGE4_KEYS = ["watchlistFlags", "screens", "strategies", "paper", "replayPaper", "layouts", "drawings"];
const stateSaves = {};
const alertSaves = {};

test("the browser loads the app's state with stage 4's keys and writes it back unchanged", async (t) => {
  const app = read(stateData, "stage4-app.json");
  const { state, saver, sent, tick } = open(structuredClone(app), t);
  // The mirror's charts are the open layout's draft, with a financial study and a strategy the page doesn't
  // know, which it keeps as they are.
  assert.equal(state.panes.length, 2);
  assert.deepEqual(state.panes[0].indicators.map((i) => i.id), ["ema", "fin:eps", "strategy:My cross"]);
  // The list's sections aren't rows.
  assert.deepEqual(listSymbols(state.watchlists.Main), ["NASDAQ:AAPL", "NASDAQ:MSFT", "BINANCE:BTCUSDT"]);
  for (const k of STAGE4_KEYS) assert.deepEqual(state[k], app[k], k);
  assert.deepEqual(state.settings, app.settings);

  // A visitor changes the first chart's interval and moves a symbol to the end of its list.
  state.panes[0].tf = "15m";
  assert.equal(moveSymbol(state.watchlists, "Main", "NASDAQ:AAPL", "Main", undefined), true);
  saver.changed();
  await tick(400);
  assert.equal(sent.length, 1);
  assert.deepEqual(sent[0].headers, { "X-TradeCraft-Layout": "main" });
  assert.deepEqual(Object.keys(sent[0].body).sort(), ["listsChanged", "panesChanged"]);
  assert.deepEqual(sent[0].body.panesChanged, { 0: { tf: "15m" } });
  assert.deepEqual(Object.keys(sent[0].body.listsChanged), ["watchlists"]);
  // Nothing stage 4 added is in what the page sent: the server keeps it as the app wrote it.
  for (const k of [...STAGE4_KEYS, "settings"]) assert.equal(Object.hasOwn(sent[0].body, k), false, k);
  stateSaves.chartAndList = sent[0];
});

test("the browser lists the app's alerts and pauses one without losing a field", () => {
  const list = read(alertsData, "alerts-stage4-app.json");
  // Every trigger the app writes has its words in the page's list.
  for (const a of list) assert.ok(TRIGGER_LABEL[a.trigger], `no words for ${a.trigger}`);
  // Stop: the page sends only what it switches. The server's PATCH keeps the rest.
  const a = list.find((x) => x.active && x.notify);
  const body = toggleBody(a);
  assert.deepEqual(body, { active: false, lastBar: null, lastBars: {} });
  alertSaves.pause = { id: a.id, body };
  // A new alert from the page's form, as the Create alert dialog sends it.
  alertSaves.create = createBody(
    { symbol: "BINANCE:ETHUSDT", watchlist: "", tf: "1h", match: "all", trigger: "oncePerBar", message: "ETH over its EMA", webhook: "" },
    { rules: [{ left: "close", op: "crossesAbove", right: "e1" }], indicators: { e1: { id: "ema", params: { length: 21 } } } },
  );
  assert.equal(Object.hasOwn(JSON.parse(JSON.stringify(alertSaves.create)), "watchlist"), false);
});

test("the browser places a paper order and the app's account has it", async (t) => {
  const bodies = [];
  const account = read(stateData, "stage4-app.json").paper;
  t.mock.method(globalThis, "fetch", async (url, init) => {
    assert.equal(url, "/api/paper/orders");
    bodies.push(JSON.parse(init.body));
    return new Response(JSON.stringify(account));
  });
  await placeOrder(api.post, { symbol: "NASDAQ:MSFT", side: "buy", type: "limit", price: 395, qty: 3 });
  assert.equal(bodies.length, 1);
  const { cid, ...rest } = bodies[0];
  assert.match(cid, /^[A-Za-z0-9_-]{8,}$/);
  // A fixed cid in the file, so that it doesn't change with every run.
  stateSaves.paperOrder = { ...rest, cid: "browser-order-1" };
});

// What the page sent, for the Go tests, which run on the committed files.
test("the browser's writes are the ones the app reads", () => {
  for (const [dir, name, saves] of [
    [stateData, "stage4-from-browser.json", stateSaves],
    [alertsData, "alerts-from-browser.json", alertSaves],
  ]) {
    const file = new URL(name, dir);
    const want = JSON.stringify(saves, null, 2) + "\n";
    if (process.env.TRADECRAFT_UPDATE_FIXTURES === "1") writeFileSync(file, want);
    assert.equal(readFileSync(file, "utf8"), want, `${name} isn't what the page sends; TRADECRAFT_UPDATE_FIXTURES=1 writes it`);
  }
});

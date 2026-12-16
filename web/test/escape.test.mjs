// What is saved, or comes from an alert, is shown as text. Another device can write both.
import { test } from "node:test";
import assert from "node:assert/strict";

globalThis.window = { LightweightCharts: {}, addEventListener() {} };
const { ChartPane } = await import("../js/chart.js");
globalThis.fetch = () => new Promise(() => {}); // app.js asks for the state when it loads
await import("../js/app.js");
const App = window.app.constructor;
const { initPanels, operandHtml, webhookAnswer } = await import("../js/panels.js");
const { outputColour } = await import("../lib/look.js");

const odd = `"><b id=odd>`; // closes an attribute and begins an element
const asText = (html) => assert.ok(!html.includes("<b id=odd>") && html.includes("&lt;b id=odd&gt;"), html);

class BarePane extends ChartPane {
  createChart() {}
}

test("the legend", () => {
  const el = { innerHTML: "", querySelector: () => el, addEventListener() {} };
  const pane = new BarePane({ setActive() {}, settings: {} }, el, { symbol: "US:AAPL", tf: odd });
  pane.cfg.indicators = [{ id: "ema", uid: odd, params: { length: odd }, colors: { value: odd, ema: odd } }];
  pane.cfg.compare = [odd];
  pane.shown = [{ time: 1, open: 1, high: 2, low: 1, close: 2, volume: 3 }];
  pane.indResults = { [odd]: new Proxy({}, { get: (_, k) => (k === "error" || k === "pending" ? undefined : [1]) }) };
  pane.legendEl = { innerHTML: "" };
  pane.updateLegend();
  asText(pane.legendEl.innerHTML);
  assert.match(pane.legendEl.innerHTML, /style="color:(#[0-9a-f]{6}|rgba?\([\d., ]+\))"/i);
});

test("an indicator's colour is a colour", () => {
  const o = { key: "v", color: "#111111" };
  for (const own of ["#ABCDEF", "#abc", "#11223344", "rgba(1, 2, 3, 0.5)"]) assert.equal(outputColour({ colors: { v: own } }, o), own);
  for (const own of [undefined, "", 7, "red;background:blue", "#12345z", odd]) assert.equal(outputColour({ colors: { v: own } }, o), o.color);
  assert.equal(outputColour({}, o), o.color);
});

test("an indicator's settings", () => {
  const app = new App();
  let html;
  app.modal = (_, body) => ((html = body), { querySelector: () => ({}), querySelectorAll: () => [] });
  const ind = { id: "ema", uid: "i1", params: { length: odd }, colors: { ema: odd, value: odd } };
  app.openIndicatorSettings({ cfg: { tf: odd, indicators: [ind] } }, ind);
  asText(html);
});

test("the settings", () => {
  const app = new App();
  let html;
  app.modal = (_, body) => ((html = body), { querySelector: () => ({}), querySelectorAll: () => [] });
  for (const settings of [{ bars: odd }, { look: { up: odd } }, { look: { down: odd } }, { look: { bg: odd } }]) {
    app.settings = { bars: 500, ...settings };
    try {
      app.openSettings();
    } catch (e) {
      if (!html) throw e; // what follows the dialog needs a page
    }
    asText(html);
  }
});

test("a condition", () => {
  asText(operandHtml({ kind: "value", v: odd }));
  asText(operandHtml({ kind: "ind", id: "ema", params: new Proxy({}, { get: () => odd }) }));
  asText(operandHtml({ kind: "line", label: odd, line: {} }));
});

// drawn gives initPanels a page of which every element takes what is written into it, and draws a tab.
async function drawn(app, show) {
  const els = new Map();
  const el = (sel) => {
    if (!els.has(sel))
      els.set(sel, new Proxy({ innerHTML: "", dataset: {}, style: {}, classList: { add() {}, remove() {}, toggle() {}, contains: () => false } }, {
        get: (t, k) => (k in t ? t[k] : k === "querySelector" ? el : k === "querySelectorAll" ? () => [] : typeof k === "string" ? () => {} : undefined),
      }));
    return els.get(sel);
  };
  const before = globalThis.document, interval = globalThis.setInterval;
  globalThis.setInterval = () => 0; // the watchlist's quotes
  globalThis.document = { querySelector: el, querySelectorAll: () => [], addEventListener() {}, getElementById: (id) => el("#" + id), createElement: el };
  try {
    await show(initPanels(app), el);
    await new Promise((r) => setTimeout(r, 20));
  } finally {
    globalThis.document = before;
    globalThis.setInterval = interval;
  }
  return [...els.values()].map((e) => e.innerHTML).join("\n");
}

const bareApp = (state) => ({
  state: { watchlists: {}, ...state }, prices: {}, panes: [], priceListeners: new Set(), settings: {}, stateDefault: (_, v) => v, persist() {}, toast() {},
});

test("the paper account", async () => {
  const order = { id: odd, symbol: odd, side: "buy", type: "limit", price: 1, qty: 1 };
  const paper = {
    initial: odd, feePct: odd, cash: 1, positions: { [odd]: { qty: 1, avg: 1 } }, orders: [order],
    history: [{ time: 1, symbol: odd, side: odd, qty: 1, price: 1, realized: 1 }],
  };
  asText(await drawn(bareApp({ paper }), (p) => p.showBottom("paper")));
});

test("the alerts", async () => {
  const was = globalThis.fetch;
  const alert = { id: odd, symbol: odd, tf: odd, trigger: odd, fired: odd, message: odd, active: true };
  globalThis.fetch = async (url) => new Response(JSON.stringify(String(url).endsWith("/log") ? [{ text: odd, at: 1, webhook: odd }] : String(url).endsWith("/alerts") ? [alert] : []), { headers: { "Content-Type": "application/json" } });
  try {
    asText(await drawn(bareApp({}), (_, el) => el("#sideTabs").onclick({ target: { dataset: { tab: "alerts" } } })));
  } finally {
    globalThis.fetch = was;
  }
});

// Orders of a later version, which this page doesn't know. They are the user's, so they stay.
const later = () => [
  { id: "u1", symbol: "X", side: "buy", type: "stop_limit", price: 1, qty: 1, oco: "o" },
  { id: "u2", symbol: "X", side: "both", type: "limit", price: 1, qty: 1 },
  { id: "u3", symbol: "X", side: "sell", type: "trailing", price: 1, qty: 1, bracket: true },
  null,
];
const account = () => ({
  initial: 1000, feePct: 0, cash: 1000, positions: { X: { qty: -1, avg: 1 } }, history: [],
  orders: [...later(), { id: "k1", symbol: "X", side: "buy", type: "limit", price: 5, qty: 1, oco: "o" }, { id: "k2", symbol: "X", side: "sell", type: "limit", price: 9, qty: 1 }],
});

test("orders this page doesn't know aren't drawn, and the live account isn't filled here", async () => {
  const app = bareApp({ paper: account() });
  let html = await drawn(app, (p) => p.showBottom("paper"));
  assert.match(html, /data-cancel="k1"/);
  assert.doesNotMatch(html, /data-cancel="u|stop_limit|trailing/);
  await drawn(app, () => app.priceListeners.forEach((f) => f("X", 4)));
  assert.deepEqual(app.state.paper, account(), "the server fills the live account, not the page");
});

test("closing a position and cancelling an order go to the server", async () => {
  const was = globalThis.fetch;
  const asked = [];
  const answer = { ...account(), orders: later(), positions: {} };
  globalThis.fetch = async (url, init) => (asked.push(`${init?.method} ${url}`), new Response(JSON.stringify(answer)));
  const app = bareApp({ paper: account() });
  try {
    await drawn(app, (p, el) => {
      p.showBottom("paper");
      const click = (data) => el("#bottomBody").onclick({ target: { closest: (sel) => (sel === `[data-${Object.keys(data)[0]}]` ? { dataset: data } : null) } });
      click({ cancel: "k2" });
      click({ close: "X" });
    });
  } finally {
    globalThis.fetch = was;
  }
  assert.ok(asked.includes("DELETE /api/paper/orders/k2"), asked.join(", "));
  assert.ok(asked.includes("POST /api/paper/positions/X/close"), asked.join(", "));
  assert.deepEqual(app.state.paper, answer, "the page shows the account the server answered");
});

test("the replay's account keeps them too", async () => {
  const app = bareApp({ replayPaper: account() });
  const pane = { cfg: { symbol: "X" }, replay: { index: 0 }, bars: [{ time: 1, open: 4, high: 4, low: 4, close: 4 }], shown: [] };
  app.active = pane;
  await drawn(app, (p) => p.onReplayBar(pane, pane.bars[0]));
  assert.deepEqual(app.state.replayPaper.history.map((h) => h.side), ["buy"]);
  assert.deepEqual(app.state.replayPaper.orders.slice(0, 4), later());
});

test("the webhook test's answer", () => {
  assert.equal(webhookAnswer({ ok: true, status: 204 }), "Test message sent.");
  assert.equal(webhookAnswer({ ok: false, status: 404 }), "Webhook replied HTTP 404");
  assert.match(webhookAnswer({ ok: false, status: 301, redirectsTo: "https://hooks.example/new" }), /redirects to https:\/\/hooks\.example\/new/);
});

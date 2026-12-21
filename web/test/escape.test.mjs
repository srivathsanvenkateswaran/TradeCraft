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

// asking gives app a modal as app.js's is: one card that every dialog shares (#modalCard), whose content
// each dialog replaces and which closing doesn't clear of what a dialog put on the card itself. It returns
// the dialogs it opened, each with its own elements by selector; cards.shared is the card.
function asking(app) {
  const cards = [];
  let els = {};
  const find = (own) => (sel) => (own[sel] ||= { classList: { add() {}, remove() {}, toggle() {} }, focus() {}, select() {}, checked: false, value: "", textContent: "" });
  cards.shared = { querySelector: (sel) => find(els)(sel) };
  app.modal = (title, body) => {
    els = {};
    cards.push({ title, body, querySelector: find(els) });
    return cards.shared;
  };
  app.closeModal = () => {};
  return cards;
}
const clickIn = (el) => (data) => el("#bottomBody").onclick({ target: { closest: (sel) => (sel === `[data-${Object.keys(data)[0]}]` ? { dataset: data } : null) } });

// Close position, Reverse position and Cancel order ask first (measurements 50.3): Discard sends nothing,
// Confirm one request, and Partial close the quantity in its field.
test("closing, reversing and cancelling ask first and go to the server on Confirm", async () => {
  const was = globalThis.fetch;
  const asked = [];
  const answer = { ...account(), orders: later(), positions: {} };
  globalThis.fetch = async (url, init) => (String(url).startsWith("/api/paper/") && asked.push(`${init?.method} ${url} ${init?.body ?? ""}`.trim()), new Response(JSON.stringify(answer)));
  const app = bareApp({ paper: account() });
  const cards = asking(app);
  try {
    await drawn(app, (p, el) => {
      p.showBottom("paper");
      const click = clickIn(el);
      click({ cancel: "k2" });
      assert.equal(cards[0].title, "Cancel order");
      assert.match(cards[0].body, /Sell Limit 1 @ 9/);
      cards[0].querySelector("#taDiscard").onclick();
      click({ close: "X" });
      assert.equal(cards[1].title, "Close position");
      assert.match(cards[1].body, /Short 1 @ 1[\s\S]*Partial close/);
      assert.deepEqual(asked, [], "nothing is sent before Confirm");
      // A quantity that is no part of the position sends nothing.
      cards[1].querySelector("#taPartial").checked = true;
      cards[1].querySelector("#taQty").value = "1.5";
      cards[1].querySelector("#taConfirm").onclick();
      assert.match(cards[1].querySelector("#taErr").textContent, /above 0 and up to 1/);
      assert.deepEqual(asked, []);
      cards[1].querySelector("#taQty").value = "0.25";
      cards[1].querySelector("#taConfirm").onclick();
      click({ reverse: "X" });
      assert.equal(cards[2].title, "Reverse position");
      assert.match(cards[2].body, /Reverse X position\?[\s\S]*One market order to buy 2\./);
      cards[2].querySelector("#taConfirm").onclick();
      click({ cancel: "k2" });
      cards[3].querySelector("#taConfirm").onclick();
    });
  } finally {
    globalThis.fetch = was;
  }
  assert.deepEqual(asked, ['POST /api/paper/positions/X/close {"qty":0.25}', "POST /api/paper/positions/X/reverse {}", "DELETE /api/paper/orders/k2"]);
  assert.deepEqual(app.state.paper, answer, "the page shows the account the server answered");
});

// A dialog that was answered sends nothing later. The card is every dialog's, so a key handler left on it
// would confirm a discarded Reverse when Enter is pressed in the next dialog (the symbol search, say).
test("a discarded dialog leaves nothing behind on the shared card", async () => {
  const was = globalThis.fetch;
  const asked = [];
  globalThis.fetch = async (url, init) => (String(url).startsWith("/api/paper/") && asked.push(`${init?.method} ${url}`), new Response(JSON.stringify(account())));
  const app = bareApp({ paper: account() });
  const cards = asking(app);
  const enter = { key: "Enter", preventDefault() {}, target: {} };
  try {
    await drawn(app, (p, el) => {
      p.showBottom("paper");
      for (const data of [{ reverse: "X" }, { cancel: "k2" }, { close: "X" }]) {
        clickIn(el)(data);
        const d = cards.at(-1);
        assert.equal(cards.shared.onkeydown, undefined, "nothing listens on the card");
        d.querySelector("#taDiscard").onclick();
        app.modal("Symbol search", "<input>"); // the next dialog, on the same card
        cards.shared.onkeydown?.(enter);
        // Nor do the discarded dialog's own controls, if an event still reaches them.
        d.querySelector("#taConfirm").onclick();
        d.querySelector("#taQty").onkeydown?.(enter);
      }
      // Enter in the quantity field confirms, once.
      clickIn(el)({ close: "X" });
      const d = cards.at(-1);
      assert.deepEqual(asked, []);
      d.querySelector("#taQty").onkeydown(enter);
      d.querySelector("#taQty").onkeydown(enter);
      d.querySelector("#taConfirm").onclick();
    });
  } finally {
    globalThis.fetch = was;
  }
  assert.deepEqual(asked, ["POST /api/paper/positions/X/close"]);
});

// The dialog names a quantity: a position that is another size at Confirm isn't touched.
test("a position that changed size under its dialog isn't closed or reversed", async () => {
  const was = globalThis.fetch;
  const asked = [], said = [];
  globalThis.fetch = async (url, init) => (String(url).startsWith("/api/paper/") && asked.push(`${init?.method} ${url}`), new Response(JSON.stringify(account())));
  const app = bareApp({ paper: account() });
  app.toast = (text) => said.push(text);
  const cards = asking(app);
  try {
    await drawn(app, (p, el) => {
      p.showBottom("paper");
      for (const data of [{ close: "X" }, { reverse: "X" }]) {
        app.state.paper.positions.X = { qty: -1, avg: 1 };
        clickIn(el)(data);
        app.state.paper.positions.X = { qty: -3, avg: 1 }; // a fill added to the short
        cards.at(-1).querySelector("#taConfirm").onclick();
      }
    });
  } finally {
    globalThis.fetch = was;
  }
  assert.deepEqual(asked, []);
  assert.deepEqual(said, ["The position in X changed: nothing was sent.", "The position in X changed: nothing was sent."]);
});

// The Partial close field starts with every decimal the position has, and the whole of it, also written
// rounded as the dialog names it, closes all and leaves no dust.
test("a partial close of a quantity with many decimals", async () => {
  const was = globalThis.fetch;
  const asked = [];
  globalThis.fetch = async (url, init) => (String(url).startsWith("/api/paper/") && asked.push(`${init?.method} ${url} ${init?.body ?? ""}`.trim()), new Response(JSON.stringify(account())));
  const app = bareApp({ paper: { ...account(), positions: { X: { qty: 0.02666666666666667, avg: 1 } } } });
  const cards = asking(app);
  try {
    await drawn(app, (p, el) => {
      p.showBottom("paper");
      for (const typed of [null, "0.0267", "0.01"]) {
        clickIn(el)({ close: "X" });
        const d = cards.at(-1);
        assert.match(d.body, /value="0\.02666666666666667"/);
        d.querySelector("#taPartial").checked = true;
        d.querySelector("#taQty").value = typed ?? "0.02666666666666667";
        d.querySelector("#taConfirm").onclick();
      }
    });
  } finally {
    globalThis.fetch = was;
  }
  assert.deepEqual(asked, ['POST /api/paper/positions/X/close {"qty":0}', 'POST /api/paper/positions/X/close {"qty":0}', 'POST /api/paper/positions/X/close {"qty":0.01}']);
});

// With One-click trading nothing asks.
test("with One-click trading a close and a cancel go to the server at once", async () => {
  const was = globalThis.fetch;
  const asked = [];
  globalThis.fetch = async (url, init) => (String(url).startsWith("/api/paper/") && asked.push(`${init?.method} ${url}`), new Response(JSON.stringify(account())));
  const app = bareApp({ paper: account(), settings: { trading: { oneClick: true } } });
  const cards = asking(app);
  try {
    await drawn(app, (p, el) => {
      p.showBottom("paper");
      clickIn(el)({ cancel: "k2" });
      clickIn(el)({ close: "X" });
    });
  } finally {
    globalThis.fetch = was;
  }
  assert.deepEqual(asked, ["DELETE /api/paper/orders/k2", "POST /api/paper/positions/X/close"]);
  assert.equal(cards.length, 0);
});

// The replay account's are made by the page: a part closed leaves the rest, and a cancelled entry takes its
// brackets.
test("the replay account's close and cancel ask too", async () => {
  const app = bareApp({ replayPaper: { initial: 1000, balance: 1000, feePct: 0, positions: { X: { qty: 2, avg: 4 } }, history: [],
    orders: [{ id: "e", symbol: "X", side: "buy", type: "limit", price: 3, qty: 1 }, { id: "t", symbol: "X", side: "sell", type: "limit", price: 6, qty: 1, bracket: true, parent: "e", note: "take profit" }] } });
  const pane = { cfg: { symbol: "X" }, replay: { index: 0 }, bars: [{ time: 1, open: 5, high: 5, low: 5, close: 5 }], shown: [] };
  app.active = pane;
  const cards = asking(app);
  await drawn(app, (p, el) => {
    p.showBottom("paper");
    clickIn(el)({ close: "X" });
    cards[0].querySelector("#taPartial").checked = true;
    cards[0].querySelector("#taQty").value = "0.5";
    cards[0].querySelector("#taConfirm").onclick();
    clickIn(el)({ cancel: "e" });
    assert.match(cards[1].body, /Its take profit and stop loss are cancelled with it\./);
    cards[1].querySelector("#taConfirm").onclick();
  });
  const a = app.state.replayPaper;
  assert.deepEqual(a.positions.X, { qty: 1.5, avg: 4 });
  assert.equal(a.balance, 1000.5);
  assert.deepEqual(a.history.map((h) => [h.side, h.qty, h.price, h.time]), [["sell", 0.5, 5, 1000]]);
  assert.deepEqual(a.orders, []);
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

// A US stock's market order placed while its market is closed waits on the server for the next session: the
// live account lists it, and the ticket says that orders wait, as TradingView's paper account holds them.
test("a market order that waits for the open is listed, and the ticket says why", async () => {
  const was = globalThis.fetch;
  globalThis.fetch = async (url) =>
    new Response(JSON.stringify(String(url).includes("/api/quotes") ? { "US:AAPL": { price: 337.76, changePct: 2.75, status: "Closed" } } : []), { headers: { "Content-Type": "application/json" } });
  const paper = { initial: 1000, feePct: 0, cash: 1000, positions: {}, history: [], orders: [{ id: "m1", symbol: "US:AAPL", side: "buy", type: "market", qty: 1, placed: 1 }] };
  const app = { ...bareApp({ paper }), active: { cfg: { symbol: "US:AAPL" }, bars: [{ close: 337.76 }] } };
  try {
    const html = await drawn(app, async (p) => {
      await new Promise((r) => setTimeout(r, 10)); // the quotes
      p.showBottom("paper");
    });
    assert.match(html, /data-cancel="m1"/);
    assert.match(html, /next session/);
    assert.match(html, /The market is closed: a market order waits and fills at the next session's first price/);
  } finally {
    globalThis.fetch = was;
  }
});

// The ticket goes by the engine's session that /api/quotes sends (`market`), not Nasdaq's status, which lags the
// tables at a session's change: at 04:00 Nasdaq can still say "Closed" with Friday's after-hours trade.
test("the ticket says what the engine does with the order, by its session", async () => {
  const was = globalThis.fetch;
  for (const [quote, want] of [
    [{ price: 337.76, status: "Market Open", market: "closed" }, /The market is closed: a market order waits/],
    [{ price: 337.76, extPrice: 337.5, session: "post", status: "Closed", market: "pre" }, /The session has no trade yet: a market order waits/],
  ]) {
    globalThis.fetch = async (url) => new Response(JSON.stringify(String(url).includes("/api/quotes") ? { "US:AAPL": quote } : []), { headers: { "Content-Type": "application/json" } });
    const paper = { initial: 1000, feePct: 0, cash: 1000, positions: {}, history: [], orders: [] };
    const app = { ...bareApp({ paper }), active: { cfg: { symbol: "US:AAPL" }, bars: [{ close: 337.76 }] } };
    try {
      const html = await drawn(app, async (p) => {
        await new Promise((r) => setTimeout(r, 10));
        p.showBottom("paper");
      });
      assert.match(html, want);
    } finally {
      globalThis.fetch = was;
    }
  }
});

// At the open, before the chart has a bar of the session, the ticket's price is the quote's, which the engine
// fills at, not the close of the session before that the chart ends on. A chart with a bar of today goes by its
// own price, and a weekly chart can't tell.
test("the ticket at the open has the quote's price until the chart has today's bar", async () => {
  const was = globalThis.fetch;
  const quote = { price: 339.05, status: "Market Open", market: "open" };
  const later = Math.floor(Date.now() / 1000) + 86400 * 2;
  for (const [tf, time, want] of [
    ["5m", 1, /339\.05/],
    ["1D", 1, /339\.05/],
    ["5m", later, /337\.76/],
    ["1D", later, /337\.76/],
    ["1W", 1, /337\.76/],
  ]) {
    globalThis.fetch = async (url) => new Response(JSON.stringify(String(url).includes("/api/quotes") ? { "US:AAPL": quote } : []), { headers: { "Content-Type": "application/json" } });
    const paper = { initial: 1000, feePct: 0, cash: 1000, positions: {}, history: [], orders: [] };
    const app = { ...bareApp({ paper }), active: { cfg: { symbol: "US:AAPL", tf }, bars: [{ time, close: 337.76 }] } };
    app.prices["US:AAPL"] = 337.76;
    try {
      const html = await drawn(app, async (p) => {
        await new Promise((r) => setTimeout(r, 10));
        p.showBottom("paper");
      });
      const head = html.match(/Order ticket[^]*?<\/h4>/)?.[0] || "";
      assert.match(head, want, `${tf} chart ending at ${time}`);
    } finally {
      globalThis.fetch = was;
    }
  }
});

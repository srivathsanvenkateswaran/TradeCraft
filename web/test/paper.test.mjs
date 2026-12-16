import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { Saver } from "../js/persist.js";
import { api } from "../js/api.js";
import { placeOrder, onStateEvent, saveErrorText, PAPER_MOVED } from "../js/paperclient.js";

const settle = () => new Promise((r) => setImmediate(r));

// A tab's state and saver, whose PATCHes are kept.
function tab(onError = () => {}, answer = async () => {}) {
  const state = { layout: "1", watchlists: { Main: ["US:AAPL"] }, paper: null };
  const patches = [];
  const saver = new Saver({
    state,
    ready: async () => {},
    patch: async (p) => {
      patches.push(structuredClone(p));
      return answer(p);
    },
    onError,
    delay: 0,
  });
  return { state, saver, patches };
}

const account = { initial: 100000, cash: 99000, feePct: 0, positions: { "US:AAPL": { qty: 10, avg: 100 } }, orders: [], history: [] };

test("the browser doesn't echo the server's paper", async (t) => {
  const { state, saver, patches } = tab();
  const app = { state, saver };
  t.mock.method(globalThis, "fetch", async (url) => {
    assert.equal(url, "/api/state?keys=paper");
    return new Response(JSON.stringify({ paper: account }));
  });
  await onStateEvent(app, { origin: "paper", keys: ["paper"] });
  assert.deepEqual(state.paper, account, "the page has the server's account");
  state.watchlists.Main.push("US:MSFT");
  saver.changed();
  await saver.save();
  assert.equal(patches.length, 1);
  assert.ok(!("paper" in patches[0]), `a PATCH carried paper: ${JSON.stringify(patches[0])}`);
});

test("the browser draws the account from the state", async (t) => {
  const { state, saver } = tab();
  let drawn = 0;
  const app = { state, saver, panels: { onPaper: () => drawn++ } };
  t.mock.method(globalThis, "fetch", async () => new Response(JSON.stringify({ paper: account })));
  await onStateEvent(app, { origin: "paper", keys: ["paper"] });
  assert.deepEqual(state.paper, account);
  assert.equal(drawn, 1);
  await onStateEvent(app, { origin: "http", keys: ["watchlists"] });
  assert.equal(drawn, 1, "another key's change isn't the account's");
});

test("the browser places an order through the route", async (t) => {
  const sent = [];
  t.mock.method(globalThis, "fetch", async (url, init) => (sent.push({ url, ...init }), new Response(JSON.stringify(account))));
  const a = await placeOrder(api.post, { symbol: "US:AAPL", side: "buy", type: "limit", price: 95, qty: 1 });
  assert.deepEqual(a, account);
  assert.equal(sent.length, 1);
  assert.equal(sent[0].url, "/api/paper/orders");
  assert.equal(sent[0].method, "POST");
  const body = JSON.parse(sent[0].body);
  assert.equal(body.symbol, "US:AAPL");
  assert.match(body.cid, /^[A-Za-z0-9_-]{8,}$/);
});

test("a retried order keeps its cid", async (t) => {
  const bodies = [];
  let calls = 0;
  t.mock.method(globalThis, "fetch", async (url, init) => {
    bodies.push(JSON.parse(init.body));
    if (++calls < 3) throw new TypeError("fetch failed");
    return new Response(JSON.stringify(account));
  });
  await placeOrder(api.post, { symbol: "US:AAPL", side: "buy", type: "market", qty: 1 }, { wait: 0 });
  assert.equal(bodies.length, 3);
  assert.ok(bodies[0].cid && bodies.every((b) => b.cid === bodies[0].cid), JSON.stringify(bodies));
  // A refusal from the server isn't tried again.
  calls = 0;
  bodies.length = 0;
  t.mock.method(globalThis, "fetch", async (url, init) => (bodies.push(1), new Response('{"error":"order rejected"}', { status: 400 })));
  await assert.rejects(placeOrder(api.post, { symbol: "US:AAPL", side: "buy", type: "market", qty: 1e9 }, { wait: 0 }), /rejected/);
  assert.equal(bodies.length, 1);
});

test("the browser no longer fills on a price", () => {
  const src = readFileSync(new URL("../js/panels.js", import.meta.url), "utf8");
  assert.ok(!/checkOrders/.test(src), "panels.js still has checkOrders");
  const listener = src.match(/app\.priceListeners\.add\(\(sym, px\) => \{([\s\S]*?)\n  \}\);/);
  assert.ok(listener, "the price listener");
  assert.ok(!/fill/i.test(listener[1]), `the price listener fills: ${listener[1]}`);
  assert.ok(!/app\.state\.paper\s*=\s*\{/.test(src) && !/livePaper\(\)\.(orders|cash|positions|history)\s*[.=]/.test(src), "the page writes the live account");
});

test('a 409 on paper shows "Paper trading moved to the app. Reload this page."', async (t) => {
  t.mock.method(globalThis, "fetch", async () =>
    new Response('{"error":"Paper trading moved to the app","paper":true}', { status: 409 }));
  const e = await api.patch("/api/state", { paper: {} }).catch((e) => e);
  assert.equal(e.status, 409);
  assert.equal(e.paper, true);
  assert.equal(saveErrorText(e), PAPER_MOVED);
  assert.equal(PAPER_MOVED, "Paper trading moved to the app. Reload this page.");

  const errors = [];
  let refuse = true;
  const { state, saver, patches } = tab((err) => errors.push(err), async (p) => {
    if (refuse && "paper" in p) throw Object.assign(new Error("moved"), { status: 409, paper: true });
  });
  state.paper = { cash: 1 };
  saver.changed();
  await saver.save();
  await settle();
  assert.equal(errors.length, 1);
  assert.equal(saveErrorText(errors[0]), PAPER_MOVED);
  state.layout = "2v";
  saver.changed();
  await saver.save();
  const last = patches.at(-1);
  assert.deepEqual(last, { layout: "2v" }, "paper isn't sent again");
});

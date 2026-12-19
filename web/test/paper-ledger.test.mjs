import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { actionOf, applyFill, balanceHistory, costOf, qtyFor, replayTerms, summary, trades } from "../js/paper.js";

// internal/paper writes this file from its own account (TestTheLedgerFileForThePage): TradingView's trades of
// 2026-12-17 and a short left open. The page reads the same figures from the same account.
const fx = JSON.parse(readFileSync(new URL("../../internal/paper/testdata/ledger.json", import.meta.url), "utf8"));
const near = (got, want, what) => assert.ok(Math.abs(got - want) <= 1e-9 * Math.max(1, Math.abs(want)), `${what}: ${got}, want ${want}`);
const mark = (s) => fx.marks[s];

test("the head's six figures are the engine's", () => {
  const s = summary(fx.account, mark);
  for (const [k, want] of Object.entries(fx.summary)) near(s[k.toLowerCase()], want, k);
  assert.deepEqual(s.other, {});
});

test("the Balance history is the engine's, sentence and rate", () => {
  const rows = balanceHistory(fx.account);
  assert.equal(rows.length, fx.balanceHistory.length);
  rows.forEach((r, i) => {
    const w = fx.balanceHistory[i];
    assert.equal(r.time, w.Time);
    assert.equal(r.symbol, w.Symbol);
    assert.equal(r.action, w.Action);
    near(r.before, w.Before, `row ${i} before`);
    near(r.after, w.After, `row ${i} after`);
    near(r.realized, w.Realized, `row ${i} realized`);
  });
  assert.match(rows.at(-1).action, /^Close long position for symbol BINANCE:BTCUSDT at price 45791\.05 for 1 units\. Position AVG Price was 45810\.010000, currency: USDT, rate: 0\.998840, point value: 1\.000000$/);
});

test("the Trade history is the engine's", () => {
  const rows = trades(fx.account);
  assert.equal(rows.length, fx.trades.length);
  rows.forEach((r, i) => {
    const w = fx.trades[i];
    assert.deepEqual(
      [r.symbol, r.long, r.entryTime, r.exitTime, r.entryOrder, r.exitOrder, r.currency, r.converted],
      [w.Symbol, w.Long, w.EntryTime, w.ExitTime, w.EntryOrder, w.ExitOrder, w.Currency, w.Converted],
      `trade ${i}`,
    );
    for (const [k, j] of [["qty", "Qty"], ["entryPrice", "EntryPrice"], ["exitPrice", "ExitPrice"], ["value", "Value"], ["net", "Net"], ["ret", "Return"]]) near(r[k], w[j], `trade ${i} ${j}`);
  });
});

test("an older history, without balance, closed and order ids, reads the same", () => {
  const old = structuredClone(fx.account);
  for (const h of old.history) {
    delete h.balance;
    delete h.closed;
    delete h.orderId;
  }
  const rows = balanceHistory(old);
  rows.forEach((r, i) => {
    assert.equal(r.action, fx.balanceHistory[i].Action);
    near(r.after, fx.balanceHistory[i].After, `row ${i} after`);
  });
  trades(old).forEach((r, i) => near(r.net, fx.trades[i].Net, `trade ${i} net`));
});

test("what an order would take is the engine's", () => {
  const c = costOf(fx.account, "BINANCE:BTCUSDT", 0.25, 45700, mark);
  assert.deepEqual([c.currency, c.leverage, c.pointValue, c.ok], [fx.cost.Currency, fx.cost.Leverage, fx.cost.PointValue, fx.cost.OK]);
  for (const k of ["Rate", "Value", "Margin", "Fee", "Available", "Share"]) near(c[k.toLowerCase()], fx.cost[k], k);
  near(qtyFor(fx.account, "BINANCE:BTCUSDT", 45700, 0.5, mark), fx.qtyHalf, "half of the funds");
  // Without a rate nothing is counted in dollars.
  const bare = { ...fx.account, rates: {} };
  const n = costOf(bare, "BINANCE:BTCUSDT", 0.25, 45700, mark);
  assert.equal(n.ok, false);
  assert.equal(qtyFor(bare, "BINANCE:BTCUSDT", 45700, 0.5, mark), 0);
});

// The replay account's fills keep what the engine's do, so that its histories read the same in the desktop
// app, which shares the file: how much of the fill closed a position and at what average.
test("a replay fill says what it closed, and the page's histories read it", () => {
  const a = { initial: 100000, balance: 100000, feePct: 0, positions: {}, orders: [], history: [] };
  const fill = (side, qty, px, time) => {
    const r = applyFill(a, "BINANCE:BTCUSDT", side, qty, px);
    a.history.unshift({ time, symbol: "BINANCE:BTCUSDT", side, qty, price: px, fee: r.fee, realized: r.realized, note: "", balance: a.balance,
      ...(r.closed ? { closed: r.closed, avg: r.avg } : {}) });
    return r;
  };
  assert.equal(fill("buy", 2, 100, 1000).closed, 0);
  const r = fill("sell", 3, 110, 2000);
  assert.deepEqual([r.closed, r.avg], [2, 100]);
  const rows = balanceHistory(a);
  assert.equal(rows.length, 1);
  assert.deepEqual([rows[0].before, rows[0].after, rows[0].realized], [100000, 100020, 20]);
  assert.equal(rows[0].action, "Close long position for symbol BINANCE:BTCUSDT at price 110 for 2 units. Position AVG Price was 100.000000, currency: USD, rate: 1.000000, point value: 1.000000");
  const t = trades(a);
  assert.deepEqual([t.length, t[0].long, t[0].qty, t[0].entryPrice, t[0].exitPrice, t[0].entryTime, t[0].net, t[0].ret], [1, true, 2, 100, 110, 1000, 20, 10]);
  // The replay account counts at 1x in the symbol's own money.
  const c = costOf(a, "BINANCE:BTCUSDT", 5, 100, () => 110, replayTerms);
  assert.deepEqual([c.ok, c.leverage, c.value, c.margin], [true, 1, 500, 500]);
  assert.equal(actionOf({ symbol: "X:Y", side: "buy", qty: 1, price: 5, currency: "EUR", rate: 0 }, 0, "USD"),
    "Commission for: Enter long position for symbol X:Y at price 5 for 1 units, currency: EUR, no rate: kept in EUR, point value: 1.000000");
});

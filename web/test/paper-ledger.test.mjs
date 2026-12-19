import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { actionOf, activityLog, analytics, applyFill, balanceHistory, costOf, qtyFor, replayTerms, summary, trades } from "../js/paper.js";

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

test("the Activity log is the engine's, kept or read from the history", () => {
  assert.deepEqual(activityLog(fx.account), fx.activityLog);
  assert.ok(fx.activityLog.some((l) => l.text === "Call to place market order to buy 1 units of symbol BINANCE:BTCUSDT"));
  const bare = structuredClone(fx.account);
  delete bare.activity;
  assert.deepEqual(activityLog(bare), fx.activityLogOld);
  assert.equal(fx.activityLogOld.length, fx.account.history.length);
  // A log that was begun later has the history's lines from before it.
  const late = structuredClone(fx.account);
  late.activity = late.activity.filter((l) => l.time >= 9000);
  const mixed = activityLog(late);
  assert.equal(mixed.length, late.activity.length + fx.account.history.filter((h) => h.time < 9000).length);
  assert.equal(mixed[late.activity.length].time, 8000);
});

test("Analytics is the engine's", () => {
  const a = analytics(fx.account), w = fx.analytics;
  assert.deepEqual([a.trades, a.profitable, a.hasProfitFactor, a.hasRR, a.waiting], [w.Trades, w.Profitable, w.HasProfitFactor, w.HasRR, w.Waiting]);
  for (const [k, j] of [["profitablePct", "ProfitablePct"], ["profitFactor", "ProfitFactor"], ["expectancy", "Expectancy"], ["averageRR", "AverageRR"], ["net", "Net"]]) near(a[k], w[j], j);
  assert.equal(a.curve.length, w.Curve.length);
  a.curve.forEach((p, i) => {
    assert.equal(p.time, w.Curve[i].Time);
    near(p.net, w.Curve[i].Net, `point ${i} net`);
    near(p.sum, w.Curve[i].Sum, `point ${i} sum`);
  });
  // TradingView's four trades of 2026-12-17: two of four won, 14.03 USD in all.
  assert.equal(a.profitablePct, 50);
  assert.equal(Math.round(a.net * 100) / 100, 14.03);
  // Nothing closed, and a trade that waits for a rate.
  const none = analytics({ initial: 1, balance: 1, positions: {}, orders: [], history: [] });
  assert.deepEqual([none.trades, none.profitablePct, none.hasProfitFactor, none.curve.length], [0, 0, false, 0]);
  const waits = analytics(fx.conversion.account);
  assert.equal(waits.trades + waits.waiting, fx.conversion.trades.length);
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
  assert.equal(actionOf({ symbol: "X:Y", side: "buy", qty: 1, price: 5, currency: "EUR", rate: 0 }, 0, 0, "USD"),
    "Commission for: Enter long position for symbol X:Y at price 5 for 1 units, currency: EUR, no rate: kept in EUR, point value: 1.000000");
});

const sameRows = (rows, want, what) => {
  assert.equal(rows.length, want.length, what);
  rows.forEach((r, i) => {
    assert.equal(r.action, want[i].Action, `${what} ${i}`);
    assert.equal(r.time, want[i].Time);
    near(r.before, want[i].Before, `${what} ${i} before`);
    near(r.after, want[i].After, `${what} ${i} after`);
    near(r.realized, want[i].Realized, `${what} ${i} realized`);
  });
};
const sameTrades = (rows, want, what) => {
  assert.equal(rows.length, want.length, what);
  rows.forEach((r, i) => {
    assert.deepEqual([r.long, r.entryTime, r.exitTime, r.converted], [want[i].Long, want[i].EntryTime, want[i].ExitTime, want[i].Converted], `${what} ${i}`);
    for (const [k, j] of [["qty", "Qty"], ["entryPrice", "EntryPrice"], ["value", "Value"], ["net", "Net"], ["ret", "Return"]]) near(r[k], want[i][j], `${what} ${i} ${j}`);
  });
};

// A fill that reverses a position pays for closing one trade and for opening the next: each trade's net has
// its own exit's and entry's commission, and the trades add up to what the account realized.
test("a reversal's commission is split between its trades, as the engine splits it", () => {
  const a = fx.fee.account;
  const rows = trades(a);
  sameTrades(rows, fx.fee.trades, "trade");
  sameRows(balanceHistory(a), fx.fee.balanceHistory, "row");
  near(rows.reduce((s, t) => s + t.net, 0), a.balance - a.initial, "the trades' sum");
  // A history from before the closing part was kept reads the same.
  const old = structuredClone(a);
  for (const h of old.history) {
    delete h.closeFee;
    delete h.closed;
    delete h.avg;
  }
  trades(old).forEach((t, i) => near(t.net, fx.fee.trades[i].Net, `older trade ${i}`));
  assert.match(balanceHistory(old)[1].action, /Position AVG Price was 40000\.000000/);
});

test("the slider's quantity counts the commission", () => {
  const none = () => undefined;
  const a = fx.fee.account;
  const full = qtyFor(a, "BINANCE:BTCUSDT", 45700, 1, none);
  near(full, fx.fee.qtyFull, "all of the funds");
  const c = costOf(a, "BINANCE:BTCUSDT", full, 45700, none);
  for (const k of ["Value", "Margin", "Fee", "Available", "Share"]) near(c[k.toLowerCase()], fx.fee.cost[k], k);
  near(c.margin + c.fee, c.available, "margin and commission");
  for (const commission of [{ kind: "fixed", value: 2 }, { kind: "perContract", value: 1.5 }, { kind: "percent", value: 0.25 }]) {
    const b = { ...a, commission };
    const x = costOf(b, "BINANCE:BTCUSDT", qtyFor(b, "BINANCE:BTCUSDT", 45700, 1, none), 45700, none);
    near(x.margin + x.fee, x.available, commission.kind);
  }
  assert.equal(qtyFor({ ...a, commission: { kind: "fixed", value: 1e9 } }, "BINANCE:BTCUSDT", 45700, 1, none), 0);
});

test("a conversion is in the histories, and its trade is counted at the rate that came", () => {
  sameRows(balanceHistory(fx.conversion.account), fx.conversion.balanceHistory, "row");
  sameTrades(trades(fx.conversion.account), fx.conversion.trades, "trade");
  assert.equal(balanceHistory(fx.conversion.account)[0].action, "Conversion of 100.000000 USDT realized without a rate, rate: 0.999000");
});

// The replay account's reversing fill says which part of its fee closed the position.
test("a replay fill that crosses says its closing fee", () => {
  const a = { initial: 100000, balance: 100000, feePct: 0.1, positions: { "BINANCE:BTCUSDT": { qty: 1, avg: 40000 } }, orders: [], history: [] };
  const r = applyFill(a, "BINANCE:BTCUSDT", "sell", 2, 41000);
  near(r.fee, 82, "fee");
  near(r.closeFee, 41, "closing fee");
  assert.equal(applyFill(a, "BINANCE:BTCUSDT", "buy", 1, 40500).closeFee, 0);
});

// internal/paper's TestAConversionLeavesTheEntrysCommissionAsItWas: opened at 0.9 with a 36 USD commission,
// closed without a rate (1,000 less 41 USDT), and the rate comes back at 0.9.
test("a conversion leaves the entry's commission as it was", () => {
  const sym = "BINANCE:BTCUSDT";
  const a = { initial: 100000, currency: "USD", balance: 100000 - 36 + 959 * 0.9, feePct: 0.1, positions: {}, orders: [], history: [
    { time: 3000, currency: "USDT", rate: 0.9, conversion: 959, realized: 959 * 0.9, balance: 100000 - 36 + 959 * 0.9 },
    { time: 2000, symbol: sym, side: "sell", qty: 1, price: 41000, fee: 41, realized: 959, currency: "USDT", closed: 1, avg: 40000, balance: 99964 },
    { time: 1000, symbol: sym, side: "buy", qty: 1, price: 40000, fee: 36, realized: -36, currency: "USDT", rate: 0.9, balance: 99964 },
  ] };
  const before = trades({ ...a, history: a.history.slice(1) });
  assert.deepEqual([before[0].converted, before[0].net], [false, 959]);
  const t = trades(a);
  assert.equal(t[0].converted, true);
  near(t[0].net, 827.1, "net");
  near(t[0].net, a.balance - a.initial, "what the account realized");
});

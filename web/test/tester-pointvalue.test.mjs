// The classic page's tester counts a futures contract's point value, as TradingView's counts
// syminfo.pointvalue: panels.js passes termsOf(symbol).pointValue to backtest, and the quant checks to theirs.
// internal/backtest's parity test holds the Go engine to the same figures.
import { test } from "node:test";
import assert from "node:assert/strict";

const { backtest } = await import("../lib/backtest.js");
const { quantChecks } = await import("../lib/robustness.js");
const { termsOf } = await import("../js/paper.js");

const day = (i, o, h, l, c) => ({ time: 1700000000 + i * 86400, open: o, high: h, low: l, close: c, volume: 1 });
const bars = [day(0, 5000, 5000, 5000, 5000), day(1, 5000, 5010, 5000, 5010), day(2, 5010, 5010, 5010, 5010)];
const strat = (extra) => ({
  initialCapital: 250000, feePct: 0, slippagePct: 0,
  entryLong: [{ left: "close", op: ">", right: 0 }], exitLong: [{ left: "close", op: ">", right: 0 }],
  ...extra,
});

test("one ES contract gaining 10 points makes 500", () => {
  const pv = termsOf("CME_MINI:ES1!").pointValue;
  assert.equal(pv, 50);
  const r = backtest(bars, strat(), { pointValue: pv });
  assert.equal(r.trades.length, 1);
  const t = r.trades[0];
  assert.ok(Math.abs(t.qty - 1) < 1e-9, `qty ${t.qty}`);
  assert.ok(Math.abs(t.pnl - 500) < 1e-6, `pnl ${t.pnl}`);
  assert.equal(t.pointValue, 50);
  assert.equal(r.stats.netProfit, 500);
  assert.match(r.stats.feesAndSlippage, /50 a point/);
});

test("commission is of the notional", () => {
  const r = backtest(bars, strat({ initialCapital: 250250, feePct: 0.1 }), { pointValue: 50 });
  assert.ok(Math.abs(r.trades[0].qty - 1) < 1e-9);
  assert.ok(Math.abs(r.trades[0].pnl + 0.5) < 1e-6, `pnl ${r.trades[0].pnl}`);
});

test("a share or a coin counts 1 a point, as before", () => {
  const plain = JSON.stringify(backtest(bars, strat()));
  for (const sym of ["NASDAQ:AAPL", "BINANCE:BTCUSDT"]) {
    const pv = termsOf(sym).pointValue || 1;
    assert.equal(JSON.stringify(backtest(bars, strat(), { pointValue: pv })), plain, sym);
  }
});

test("an unknown contract is counted as 1 and says so", () => {
  const r = backtest(bars, strat(), { pointValue: termsOf("CME:ZZZ1!").pointValue });
  assert.ok(Math.abs(r.trades[0].qty - 50) < 1e-9, `qty ${r.trades[0].qty}`); // 50 units at 1 a point
  assert.match(r.stats.feesAndSlippage, /point value unknown/);
});

test("the quant checks run the same point value", () => {
  const q = quantChecks(bars, strat(), { mcRuns: 10, pointValue: 50 });
  assert.ok(q.gates.length > 0);
});

test("a futures size is truncated to whole contracts, and an entry under one is counted", () => {
  const r = backtest(bars, strat({ initialCapital: 600000 }), { pointValue: 50 });
  assert.equal(r.trades[0].qty, 2);
  const none = backtest(bars, strat({ initialCapital: 100000 }), { pointValue: 50 });
  assert.equal(none.trades.length, 0);
  assert.equal(none.stats.unfilled, 2);
  assert.equal(backtest(bars, strat({ initialCapital: 100000 })).trades[0].qty, 20); // a share keeps its fraction
});

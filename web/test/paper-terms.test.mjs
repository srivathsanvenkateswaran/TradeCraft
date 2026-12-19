import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { termsOf, toBalance } from "../js/paper.js";

// The page's termsOf is internal/paper's TermsOf: both are checked against the same cases.
test("termsOf answers as TermsOf does", () => {
  const cases = JSON.parse(readFileSync(new URL("../../internal/paper/testdata/terms.json", import.meta.url), "utf8"));
  for (const [sym, [currency, leverage, pointValue]] of Object.entries(cases)) {
    if (sym === "_") continue;
    assert.deepEqual(termsOf(sym), { currency, leverage, pointValue }, sym);
  }
});

// A replay account written before balances keeps its money: its cash plus what its positions cost at 1:1.
test("an old replay account is read with a balance", () => {
  const a = toBalance({ initial: 100000, cash: 98999.5, positions: { "BINANCE:BTCUSDT": { qty: 0.02, avg: 46416.87 } } });
  assert.equal(a.cash, undefined);
  assert.ok(Math.abs(a.balance - (98999.5 + 0.02 * 46416.87)) < 1e-9);
  const old = { cash: 1, positions: {} };
  toBalance(old);
  assert.equal(old.cash, 1, "the account itself is left as it is");
  const b = toBalance({ balance: 5, cash: 1, positions: {} });
  assert.equal(b.balance, 5);
});

// The replay account counts as the desktop's Replay Trading (internal/desktop/shell's
// TestPmReplayCountsAsThePage has the same numbers): an old 2 MES, at a point value of 1, isn't added to; a
// sell of 4 at 7,010 closes it (+20) and opens 2 short at 5, its 0.05 % fee the two parts'.
test("the replay account's crossing fill is the desktop's", async () => {
  const { addsToOld, applyFill } = await import("../js/paper.js");
  const a = { initial: 100000, balance: 100000, feePct: 0.05, positions: { "CME:MES1!": { qty: 2, avg: 7000 } }, orders: [], history: [] };
  assert.equal(addsToOld(a, "CME:MES1!", "buy"), true);
  assert.equal(addsToOld(a, "CME:MES1!", "sell"), false);
  const r = applyFill(a, "CME:MES1!", "sell", 4, 7010);
  const fee = (2 * 7010 + 2 * 7010 * 5) * 0.0005;
  assert.ok(Math.abs(r.fee - fee) < 1e-9 && Math.abs(r.realized - (20 - fee)) < 1e-9, JSON.stringify(r));
  assert.equal(r.pointValue, 5);
  assert.deepEqual(a.positions["CME:MES1!"], { qty: -2, avg: 7010, pointValue: 5 });
  assert.ok(Math.abs(a.balance - (100000 + 20 - fee)) < 1e-9);
  assert.equal(addsToOld(a, "CME:MES1!", "sell"), false);
});

// The page's replay cancels a working order that would add to an old position when it is reached, as
// internal/paper does, and lets one that crosses it be.
test("a replay order that adds to an old position is cancelled when reached", async () => {
  const { cancelIfAddsToOld } = await import("../js/paper.js");
  const buy = { id: "b1", symbol: "CME:MES1!", side: "buy", type: "limit", price: 6900, qty: 1 };
  const stop = { id: "b1s", symbol: "CME:MES1!", side: "sell", type: "stop", price: 6800, qty: 1, bracket: true, parent: "b1" };
  const sell = { id: "s1", symbol: "CME:MES1!", side: "sell", type: "limit", price: 7100, qty: 3 };
  const a = { balance: 100000, feePct: 0, positions: { "CME:MES1!": { qty: 2, avg: 7000 } }, orders: [buy, stop, sell], history: [] };
  assert.equal(cancelIfAddsToOld(a, sell, 1, 7100), false);
  assert.equal(cancelIfAddsToOld(a, buy, 1000, 6895), true);
  assert.deepEqual(a.orders.map((o) => o.id), ["s1"]);
  assert.equal(a.history[0].cancelled, true);
  assert.match(a.history[0].note, /close it first/);
  assert.equal(a.positions["CME:MES1!"].qty, 2);
});

// TradingView's paper account refuses NSE symbols, as internal/paper's Tradable and refuseOpening do.
test("NSE symbols are not tradable on the live paper account", async () => {
  const { tradable, refusesOpening, NON_TRADABLE } = await import("../js/paper.js");
  assert.equal(NON_TRADABLE, "Non-tradable symbol");
  for (const [sym, want] of Object.entries({ "NSE:RELIANCE": false, "YAHOO:RELIANCE.NS": false, "yahoo:tcs.ns": false, "NASDAQ:AAPL": true, "BSE:RELIANCE": true, "YAHOO:AAPL": true, "YAHOO:^NSEI": true })) {
    assert.equal(tradable(sym), want, sym);
  }
  const acct = { positions: { "NSE:TCS": { qty: 2 } } };
  assert.equal(refusesOpening(acct, "NSE:RELIANCE", "buy", 1), "Non-tradable symbol: NSE:RELIANCE");
  assert.equal(refusesOpening(acct, "NSE:TCS", "buy", 1), "Non-tradable symbol: NSE:TCS", "adding to a long");
  assert.equal(refusesOpening(acct, "NSE:TCS", "sell", 2), "", "closing it");
  assert.equal(refusesOpening(acct, "NSE:TCS", "sell", 2 * (1 + 1e-10)), "", "closing it, to rounding");
  assert.equal(refusesOpening(acct, "NSE:TCS", "sell", 2.5), "Non-tradable symbol: NSE:TCS", "past it");
  assert.equal(refusesOpening(acct, "NASDAQ:AAPL", "buy", 5), "");
});

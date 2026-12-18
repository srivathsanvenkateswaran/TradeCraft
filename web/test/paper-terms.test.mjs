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

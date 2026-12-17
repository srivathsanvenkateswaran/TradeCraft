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

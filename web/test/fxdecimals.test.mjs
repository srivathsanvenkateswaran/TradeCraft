import { test } from "node:test";
import assert from "node:assert/strict";
import { fmtPrice, fxDecimals } from "../js/api.js";
import { dropPrice, priceDecimals } from "../js/paper.js";

// A forex pair's prices have tradingview.com's 5 decimals, 3 against the yen (series.MarketDecimals), whatever
// their size: the page's legend wrote 4 for FX:EURUSD (dogfood, 21 Dec 2026).
test("a forex pair's price has its market's decimals", () => {
  assert.equal(fxDecimals("FX:EURUSD"), 5);
  assert.equal(fxDecimals("FX:USDJPY"), 3);
  assert.equal(fxDecimals("FX:XAUUSD"), null);
  assert.equal(fxDecimals("BINANCE:BTCUSDT"), null);
  assert.equal(fmtPrice(1.06803, "FX:EURUSD"), "1.06803");
  assert.equal(fmtPrice(1.0680338144302368, "FX:EURUSD"), "1.06803");
  assert.equal(fmtPrice(1.068, "FX:EURUSD"), "1.06800");
  assert.equal(fmtPrice(161.5281, "FX:USDJPY"), "161.528");
  assert.equal(fmtPrice(1.06803), "1.068");
  assert.equal(priceDecimals(1.06803, "FX:EURUSD"), 5);
  assert.equal(priceDecimals(1.06803), 4);
  assert.equal(dropPrice(1.0845678, 1.09, "FX:EURUSD"), 1.08457);
});

// The paper panels write each price with its symbol, so a forex pair's ticket, positions, orders, history,
// confirmations and toasts have its 5 decimals (3 against the yen), as the chart does (re-review, 21 Dec 2026).
test("the paper panels write prices with their symbol's decimals", async () => {
  const { readFile } = await import("node:fs/promises");
  for (const f of ["panels.js", "app.js", "ptq.js"]) {
    const src = await readFile(new URL(`../js/${f}`, import.meta.url), "utf8");
    const bare = src.match(/fmtPrice\((x\.avg|px|o\.price|h\.price|pos\.avg|order\.price|x\.price|t\.exitPrice|t\.entryPrice|j\.fillPrice \?\? j\.limitPrice|p\.avgPrice \?\? p\.entry \?\? p\.avgEntryPrice)\)/g);
    assert.equal(bare, null, `${f} writes ${bare} without its symbol`);
  }
});

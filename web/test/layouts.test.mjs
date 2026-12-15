import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { GRIDS, LAYOUTS, chartCount, gridFor, panesFor } from "../js/layouts.js";

test("a TradingView grid id shows its count", () => {
  assert.equal(chartCount("2-3-l"), 5);
  assert.equal(chartCount("16c8"), 16);
  assert.equal(chartCount("3h"), 3);
  assert.equal(chartCount("7s"), 7);
  assert.equal(chartCount("12c4"), 12);
  // The page's own eight are as they were.
  assert.deepEqual(GRIDS, { 1: 1, "2v": 2, "2h": 2, 3: 3, 4: 4, 6: 6, 8: 8, 16: 16 });
  for (const [id, count] of Object.entries(GRIDS)) assert.equal(chartCount(id), count);
  assert.equal(chartCount(1), 1);
});

test("an unknown id shows one chart", () => {
  for (const id of ["zz", "5x", "", undefined, null, "toString", "constructor", "s", "16c4"]) {
    assert.equal(chartCount(id), 1, String(id));
    assert.equal(gridFor(id), "1", String(id));
  }
});

test("a grid of TradingView's is drawn in the nearest of the page's eight that holds its charts", () => {
  const want = { "3v": "3", "2-1": "3", "4h": "4", "2-2": "4", "1-4": "6", "2-3-l": "6", "6c": "6", "7h": "8", "4-3": "8", "8c": "8", "9s": "16", "10c5": "16", "12h": "16", "14c7": "16", "16c8": "16" };
  for (const [id, grid] of Object.entries(want)) {
    assert.equal(gridFor(id), grid, id);
    assert.ok(GRIDS[grid] >= chartCount(id), id);
  }
  for (const id of Object.keys(GRIDS)) assert.equal(gridFor(id), id);
});

// The ids are the desktop app's: every grid of its catalogue that the mirror passes on as it is has its
// count here, and the five it translates are this page's own.
test("the page knows every grid the mirror can carry", () => {
  const go = readFileSync(new URL("../../internal/desktop/layouts/grids.go", import.meta.url), "utf8");
  const ids = [...go.matchAll(/^\t(?:grid|pictured)\("([^"]+)"/gm)].map((m) => m[1]);
  assert.equal(ids.length, 55);
  const translated = { s: "1", "2h": "2v", "2v": "2h", "3s": "3", "16c4": "16" };
  const others = ids.filter((id) => !Object.hasOwn(translated, id));
  assert.equal(others.length, 50);
  assert.equal(others.filter((id) => !Object.hasOwn(GRIDS, id)).length, 47);
  for (const id of others) {
    const digits = id.split("-").reduce((n, part) => n + Number(part.match(/^\d+/)?.[0] ?? 0), 0);
    const count = /-[lr]$/.test(id) || /^\d+-\d+(-\d+)?$/.test(id) ? digits : Number(id.match(/^\d+/)[0]);
    assert.equal(LAYOUTS[id], count, id);
  }
  assert.equal(Object.keys(LAYOUTS).length, 8 + 47);
});

// A cell that a larger grid adds starts like the first chart on another interval, without the first chart's own
// drawings, pane heights, compare settings and sync tag: those are that chart's.
test("a new grid cell doesn't copy the first chart's drawings and heights", () => {
  const first = {
    symbol: "BINANCE:BTCUSDT", tf: "1h", type: "candles", indicators: [{ uid: "r1", id: "rsi" }],
    compare: ["US:SPY"], compareOpts: { "US:SPY": { scale: "pane" } }, heights: { "": 1, r1: 0.4 },
    drawings: [{ id: "c1", type: "hline", points: [{ time: 1, price: 2 }] }], syncGroup: "a",
  };
  const panes = panesFor("4", [first]);
  assert.equal(panes.length, 4);
  assert.equal(panes[0], first);
  for (const p of panes.slice(1)) {
    for (const k of ["drawings", "heights", "compareOpts", "syncGroup"]) assert.equal(Object.hasOwn(p, k), false, k);
    assert.deepEqual(p.indicators, []);
    assert.equal(p.symbol, first.symbol);
  }
  assert.notEqual(panes[1].tf, first.tf);
});

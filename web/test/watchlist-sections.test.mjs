import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { isSection, listSymbols, moveSymbol } from "../js/watchlist.js";
import { snapshot, changedKeys } from "../js/persist.js";

// The desktop's lists may have TradingView's sections, "###NAME" entries among the symbols.
const sectioned = () => ({ Main: ["US:SPY", "###TECH", "US:AAPL", "US:NVDA", "###CRYPTO", "BINANCE:BTCUSDT"] });

test("the browser skips sections", () => {
  assert.equal(isSection("###TECH"), true);
  assert.equal(isSection("US:AAPL"), false);
  assert.deepEqual(listSymbols(sectioned().Main), ["US:SPY", "US:AAPL", "US:NVDA", "BINANCE:BTCUSDT"]);
  // The rows and the quotes it asks for are of symbols only.
  const panels = readFileSync(new URL("../js/panels.js", import.meta.url), "utf8");
  assert.match(panels, /listSymbols\(lists\[l\]\)\.map\(\(s\) => row\(s, l\)\)/);
  assert.match(panels, /flatMap\(\(l\) => listSymbols\(app\.state\.watchlists\[l\]\)\)/);
});

test("a move in the browser keeps the sections where they are", () => {
  const lists = sectioned();
  assert.equal(moveSymbol(lists, "Main", "US:SPY", "Main", "BINANCE:BTCUSDT"), true);
  assert.deepEqual(lists.Main, ["###TECH", "US:AAPL", "US:NVDA", "###CRYPTO", "US:SPY", "BINANCE:BTCUSDT"]);
});

test("the browser keeps watchlistFlags", () => {
  const s = { watchlists: sectioned(), watchlistFlags: { red: ["US:AAPL"], "x-later": ["A"] }, settings: {} };
  const sent = snapshot(s);
  s.watchlists.Main = s.watchlists.Main.filter((x) => x !== "US:SPY");
  // Only the list that changed is sent; the flags, which the page doesn't know, aren't, so the server keeps them.
  const { patch } = changedKeys(sent, s);
  assert.deepEqual(Object.keys(patch), ["listsChanged"]);
  assert.deepEqual(Object.keys(patch.listsChanged), ["watchlists"]);
  assert.deepEqual(s.watchlistFlags, { red: ["US:AAPL"], "x-later": ["A"] });
});

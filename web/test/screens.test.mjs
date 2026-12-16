import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { snapshot, changedKeys } from "../js/persist.js";

// The desktop's screener saves its screens in state.json's "screens", by id. Today's browser version has
// no such key: its screener is the bottom tab it always was.

// A state as the desktop writes it after a screen was saved, with a key of a later version in the screen.
const withScreens = () => ({
  watchlists: { Main: ["US:SPY", "US:AAPL"] },
  activeWatchlist: "Main",
  settings: { theme: "dark" },
  screens: {
    s1: {
      id: "s1",
      name: "Large and dear",
      market: "us",
      tab: "overview",
      columns: ["close", "change", "volume", "market_cap", "sector"],
      filters: [{ column: "market_cap", op: ">=", value: 200000000000 }, { column: "close", op: ">", value: 100 }],
      sort: "change",
      desc: true,
      "x-later": { view: "chart" },
    },
  },
});

test("the browser keeps screens", () => {
  const s = withScreens();
  const before = JSON.stringify(s.screens);
  const sent = snapshot(s);
  // The page changes what it knows: a list and a setting.
  s.watchlists.Main.push("US:NVDA");
  s.settings.theme = "light";
  const { patch } = changedKeys(sent, s);
  // What it sends has no screens, so the server keeps them as they are; and it changed none in its own copy.
  assert.equal(JSON.stringify(patch).includes("screens"), false);
  assert.equal(JSON.stringify(patch).includes("Large and dear"), false);
  assert.equal(JSON.stringify(s.screens), before);
});

test("no file of the browser version writes screens", () => {
  const dir = new URL("../js/", import.meta.url);
  for (const name of readdirSync(dir)) {
    if (!name.endsWith(".js")) continue;
    const src = readFileSync(new URL(name, dir), "utf8");
    assert.doesNotMatch(src, /state\.screens\b|["']screens["']/, `${name} names the state's screens`);
  }
});

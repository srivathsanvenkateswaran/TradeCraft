import { test } from "node:test";
import assert from "node:assert/strict";
import { activeList, addSymbol } from "../js/watchlist.js";

test("the active list is one that exists", () => {
  const lists = { Main: ["A"], Other: [] };
  assert.equal(activeList(lists, "Other"), "Other");
  assert.equal(activeList(lists, "Tech"), "Main");
  assert.equal(activeList(lists, "constructor"), "Main");
  assert.equal(activeList(lists, undefined), "Main");
  assert.equal(activeList({}, "Tech"), undefined);
});

test("a symbol goes to the active list, once", () => {
  const s = { watchlists: { Main: ["A"], Other: [] }, activeWatchlist: "Other" };
  addSymbol(s, "B");
  addSymbol(s, "B");
  assert.deepEqual(s, { watchlists: { Main: ["A"], Other: ["B"] }, activeWatchlist: "Other" });
});

test("a symbol for a list that isn't there goes to the first one", () => {
  const s = { watchlists: { Main: ["A"], Other: [] }, activeWatchlist: "Tech" };
  addSymbol(s, "B");
  assert.deepEqual(s, { watchlists: { Main: ["A", "B"], Other: [] }, activeWatchlist: "Main" });
});

test("a symbol without any list makes one", () => {
  const s = { watchlists: {}, activeWatchlist: "Tech" };
  addSymbol(s, "B");
  assert.deepEqual(s, { watchlists: { Tech: ["B"] }, activeWatchlist: "Tech" });
  const none = { watchlists: {}, activeWatchlist: undefined };
  addSymbol(none, "B");
  assert.deepEqual(none, { watchlists: { Main: ["B"] }, activeWatchlist: "Main" });
});

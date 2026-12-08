import { test } from "node:test";
import assert from "node:assert/strict";
import { chartLook, LOOK_DEFAULTS } from "../lib/look.js";

// The price scale's margins are the desktop app's setting too (Settings, Canvas, Margins): whole percents
// of the pane's height, TradingView's 10 and 8 unless the state says otherwise.
test("the margins default to TradingView's 10% and 8%", () => {
  assert.deepEqual(chartLook().scaleMargins, { top: 0.1, bottom: 0.08 });
  assert.equal(LOOK_DEFAULTS.marginTop, 10);
  assert.equal(LOOK_DEFAULTS.marginBottom, 8);
});

test("the margins the state has are used, within 0 to 50", () => {
  assert.deepEqual(chartLook({ marginTop: 25, marginBottom: 0 }).scaleMargins, { top: 0.25, bottom: 0 });
  assert.deepEqual(chartLook({ marginTop: 90, marginBottom: -4 }).scaleMargins, { top: 0.5, bottom: 0 });
});

test("a margin that is no number is the default", () => {
  assert.deepEqual(chartLook({ marginTop: "high", marginBottom: null }).scaleMargins, { top: 0.1, bottom: 0.08 });
});

test("the rest of the look is as it was", () => {
  const l = chartLook({ grid: "vert", borders: true }, { up: "#089981", down: "#f23645", bg: "#000000" });
  assert.equal(l.vertGrid, true);
  assert.equal(l.horzGrid, false);
  assert.equal(l.borders, true);
  assert.equal(l.up, "#089981");
});

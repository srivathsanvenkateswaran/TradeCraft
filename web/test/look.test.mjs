import { test } from "node:test";
import assert from "node:assert/strict";
import { chartLook, legendVolume, LOOK_DEFAULTS } from "../lib/look.js";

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

// Status line › Volume of the desktop app's Settings: settings.look.legendVolume puts the bar's volume at
// the end of the legend's line of prices, as tradingview.com's does. It is off without the key.
test("the legend's volume is off unless the state has it on", () => {
  assert.equal(chartLook().legendVolume, false);
  assert.equal(chartLook({ legendVolume: true }).legendVolume, true);
  assert.equal(chartLook({ legendVolume: "yes" }).legendVolume, false);
});

test("the legend's volume is written as the desktop app writes it", () => {
  const html = (v) => legendVolume({ legendVolume: true }, { volume: v });
  assert.equal(html(6970), "<span><b>Vol</b> 6.97 K</span>");
  assert.equal(html(470820), "<span><b>Vol</b> 470.82 K</span>");
  assert.equal(html(999.996), "<span><b>Vol</b> 1.00 K</span>");
  assert.equal(html(12.5), "<span><b>Vol</b> 12.5</span>");
  assert.equal(html(3_100_000_000), "<span><b>Vol</b> 3.10 B</span>");
  assert.equal(html(undefined), "<span><b>Vol</b> —</span>");
  assert.equal(legendVolume({}, { volume: 6970 }), "");
  assert.equal(legendVolume({ legendVolume: true }, null), "");
});

test("a margin that is no whole number is the default, as the desktop app reads it", () => {
  assert.deepEqual(chartLook({ marginTop: 12.5, marginBottom: 8 }).scaleMargins, { top: 0.1, bottom: 0.08 });
  assert.deepEqual(chartLook({ marginTop: 50, marginBottom: 50 }).scaleMargins, { top: 0.5, bottom: 0.5 });
});

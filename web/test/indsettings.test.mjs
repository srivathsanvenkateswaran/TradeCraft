// The desktop app's indicator settings dialog writes params, colors and tf into state.json; this reads what
// it wrote with the browser's own code. internal/desktop/shell's TestTheBrowserReadsWhatTheSettingsWrite
// keeps the file the dialog's: it fails when the dialog writes something else.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

globalThis.window = { LightweightCharts: {} }; // chart.js reads it when it loads; nothing here draws
const { ChartPane } = await import("../js/chart.js");
const { BY_ID } = await import("../lib/indicators.js");
const { snapshot, changedKeys } = await import("../js/persist.js");

const file = JSON.parse(
  readFileSync(new URL("../../internal/desktop/shell/testdata/settings-written.json", import.meta.url), "utf8"),
);
const paneOf = (cfg) =>
  Object.assign(Object.create(ChartPane.prototype), {
    cfg: { symbol: "BINANCE:BTCUSDT", tf: "1D", type: "candles", indicators: [], compare: [], log: false, ...cfg },
  });
const byUid = Object.fromEntries(file.state.panes[0].indicators.map((x) => [x.uid, x]));

test("params are what the browser's own Apply writes: every input, numbers as numbers", () => {
  for (const ind of [byUid.e1, byUid.a1]) {
    const def = BY_ID[ind.id];
    assert.deepEqual(Object.keys(ind.params).sort(), def.inputs.map((i) => i.key).sort(), ind.uid);
    for (const i of def.inputs) {
      const v = ind.params[i.key];
      // openIndicatorSettings: Number(el.value) for int, float and time, the select's value otherwise.
      assert.equal(typeof v, i.type === "select" || i.type === "source" ? "string" : "number", `${ind.uid}.${i.key}`);
    }
  }
  assert.equal(byUid.e1.params.length, 50);
  assert.equal(byUid.e1.params.source, "ind:r1:value");
  assert.equal(byUid.a1.params.band1, 1.5);
  assert.equal(byUid.a1.params.anchor, 1767614400);
});

test("colours are #rrggbb for outputs the indicator has, as a colour input gives them", () => {
  for (const ind of [byUid.e1, byUid.a1]) {
    const keys = BY_ID[ind.id].outputs.map((o) => o.key);
    for (const [k, c] of Object.entries(ind.colors)) {
      assert.ok(keys.includes(k), `${ind.uid}.${k}`);
      assert.match(c, /^#[0-9a-f]{6}$/);
      // The dialog's own read: (ind.colors?.[o.key] || o.color).slice(0, 7)
      assert.equal((ind.colors?.[k] || "").slice(0, 7), c);
    }
  }
  assert.equal(byUid.e1.colors.value, "#ff9800");
});

test("the timeframe is where the browser reads it, and absent for the chart's", () => {
  assert.equal(byUid.e1.tf, "1D");
  assert.equal("tf" in byUid.a1, false);
  assert.equal("tf" in byUid.b1, false);
});

// The browser's own Defaults keeps tf; "Reset settings" is TradingView's and takes the timeframe back too.
test("Reset settings leaves empty params and colours, and no timeframe", () => {
  assert.deepEqual(byUid.b1.params, {});
  assert.deepEqual(byUid.b1.colors, {});
});

test("what the dialog didn't touch is as it was", () => {
  assert.deepEqual(byUid.r1, { uid: "r1", id: "rsi", params: {}, note: "kept" });
  assert.deepEqual(byUid.x1, { uid: "x1", id: "custom:gone", params: { x: 1 } });
});

test("the legend's labels are the browser's", () => {
  const pane = paneOf(structuredClone(file.state.panes[0]));
  for (const ind of pane.cfg.indicators) {
    if (!BY_ID[ind.id] || ind.uid === "a1") continue;
    assert.equal(pane.indicatorParamsLabel(ind), file.labels[ind.uid], ind.uid);
  }
  // The anchor's date is written in the reader's time zone; midday UTC is the same day in most.
  assert.match(pane.indicatorParamsLabel(byUid.a1), / 1\.5 2$/);
});

test("the browser saves the indicators back unchanged", () => {
  const state = structuredClone(file.state);
  const sent = snapshot(state);
  state.settings = { theme: "dark", volume: true, bars: 3000, utc: false, ...state.settings };
  state.panes = state.panes.map((p) => paneOf(p).cfg);
  // They are as the file has them, so they aren't sent.
  const { patch } = changedKeys(sent, state);
  assert.deepEqual(state.panes[0].indicators, file.state.panes[0].indicators);
  assert.equal(patch?.panesChanged?.[0]?.indicators, undefined);
  assert.equal(Object.hasOwn(patch || {}, "panes"), false);
});

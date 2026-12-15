// The desktop app's shell writes the chart's indicators into state.json; this reads what it wrote with the
// browser's own code. internal/desktop/shell's TestTheBrowserReadsWhatTheShellWrites keeps the file the
// shell's: it fails when the shell writes something else.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

globalThis.window = { LightweightCharts: {} }; // chart.js reads it when it loads; nothing here draws
const { ChartPane } = await import("../js/chart.js");
const { BY_ID } = await import("../lib/indicators.js");
const { snapshot, changedKeys } = await import("../js/persist.js");

const file = JSON.parse(
  readFileSync(new URL("../../internal/desktop/shell/testdata/indicators-written.json", import.meta.url), "utf8"),
);

// A ChartPane with the cfg its constructor makes from the state's pane, without its page.
const paneOf = (cfg) =>
  Object.assign(Object.create(ChartPane.prototype), {
    cfg: { symbol: "BINANCE:BTCUSDT", tf: "1D", type: "candles", indicators: [], compare: [], log: false, ...cfg },
  });

test("every entry the shell wrote is the browser's as it is", () => {
  const written = file.state.panes[0];
  const pane = paneOf(structuredClone(written));
  assert.deepEqual(pane.cfg.indicators, written.indicators);
  // The one the browser doesn't know either is skipped when it draws, and kept.
  assert.equal(BY_ID["custom:gone"], undefined);
  assert.deepEqual(pane.cfg.indicators[0], { uid: "i1", id: "custom:gone", params: { x: 1 }, extra: true });
  // Hidden, colours and timeframe are where the browser reads them.
  const [, ema, rsi] = pane.cfg.indicators;
  assert.equal(ema.hidden, true);
  assert.equal(ema.colors?.value, "#ff0000");
  assert.equal(rsi.tf, "4h");
});

test("the legend's labels are the browser's", () => {
  const pane = paneOf(structuredClone(file.state.panes[0]));
  for (const ind of pane.cfg.indicators) {
    if (!BY_ID[ind.id]) continue;
    assert.equal(pane.indicatorParamsLabel(ind), file.labels[ind.uid], ind.uid);
  }
});

test("the browser saves the indicators and the volume setting back unchanged", () => {
  const state = structuredClone(file.state);
  const sent = snapshot(state);
  // init: the settings with the browser's defaults under what the state has; collectPanes: the panes' cfg.
  state.settings = { theme: "dark", volume: true, bars: 3000, utc: false, ...state.settings };
  state.panes = state.panes.map((p) => paneOf(p).cfg);
  // The indicators and the volume setting are as the file has them, so neither is sent: only the defaults
  // that the settings didn't have.
  const { patch } = changedKeys(sent, state);
  assert.deepEqual(state.panes[0].indicators, file.state.panes[0].indicators);
  assert.equal(patch.panesChanged?.[0]?.indicators, undefined);
  assert.equal(state.settings.volume, false);
  assert.equal(Object.hasOwn(patch.settingsChanged, "volume"), false);
  assert.equal(Object.hasOwn(patch, "panes") || Object.hasOwn(patch, "settings"), false);
});

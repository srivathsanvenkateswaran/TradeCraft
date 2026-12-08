import { test } from "node:test";
import assert from "node:assert/strict";

globalThis.window = { LightweightCharts: {} }; // chart.js reads it when it loads; nothing here draws
const { ChartPane } = await import("../js/chart.js");

// A pane as its constructor makes it from the state's pane, without its page and its chart.
class BarePane extends ChartPane {
  createChart() {}
}
const page = { innerHTML: "", querySelector: () => ({}), addEventListener() {} };

// The desktop app writes a pane's percent scale as scale: "percent" and its inverted scale as
// inverted: true. This version reads neither. It has to write both back: App.collectPanes saves each
// pane's cfg, which is the saved pane with the defaults under it.
test("a pane keeps the desktop's scale and inverted", () => {
  const saved = {
    symbol: "US:AAPL", tf: "1h", type: "candles", indicators: [], compare: [], log: false,
    scale: "percent", inverted: true, "x-later": { a: 1 },
  };
  const pane = new BarePane({ setActive() {} }, page, structuredClone(saved));
  assert.deepEqual(JSON.parse(JSON.stringify(pane.cfg)), saved);
  pane.cfg.log = !pane.cfg.log; // the Log button (app.js)
  assert.deepEqual(JSON.parse(JSON.stringify(pane.cfg)), { ...saved, log: true });
});

test("a pane without them gets neither", () => {
  const pane = new BarePane({ setActive() {} }, page, { symbol: "US:AAPL" });
  assert.equal("scale" in pane.cfg, false);
  assert.equal("inverted" in pane.cfg, false);
});

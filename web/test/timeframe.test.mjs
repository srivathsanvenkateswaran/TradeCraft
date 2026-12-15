// An indicator on a higher timeframe in the browser: the numbers of internal/desktop/indicators' mtf_test.go, which
// tests the desktop's MapToChart on the same bars, and the chart's own run of it in a replay.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

globalThis.window = { LightweightCharts: {} }; // chart.js reads it when it loads; nothing here draws
const { ChartPane } = await import("../js/chart.js");
const { ema } = await import("../lib/indicators.js");
const { mapToChart } = await import("../lib/series.js");

const _ = NaN,
  H = 3600;
const bars = (...ts) => ts.map((time) => ({ time }));
const at = (m, d, h) => Date.UTC(2024, m - 1, d, h) / 1000;

test("a 4h value is on the hour that closes it, and the forming one on the newest bar alone", () => {
  const hb = bars(0, 4 * H, 8 * H),
    cb = bars(...Array.from({ length: 11 }, (_x, i) => i * H)),
    res = { value: [10, 20, 30], breaks: [true, true, false], markers: [{ time: 0 }], short: [1, 2], note: "kept" },
    asOf = 10.5 * H;
  const on = mapToChart(res, hb, "4h", cb, "1h", { asOf });
  assert.deepEqual(on.value, [_, _, _, 10, _, _, _, 20, _, _, _]);
  assert.deepEqual(on.through, [true, true, true, false, true, true, true, false, true, true, true]);
  assert.deepEqual(on.known.value, [_, _, _, 10, 10, 10, 10, 20, 20, 20, 20]);
  const live = mapToChart(res, hb, "4h", cb, "1h", { wait: false, asOf });
  assert.deepEqual(live.value, [_, _, _, 10, 10, 10, 10, 20, 20, 20, 30]);
  assert.deepEqual(live.breaks.map(Number), [0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0]);
  assert.deepEqual([live.short, live.note, live.markers, live.through], [[1, 2], "kept", undefined, undefined]);
  cb.push({ time: 11 * H });
  assert.equal(mapToChart(res, hb, "4h", cb, "1h", { asOf: 12 * H - 1 }).value[11], _);
  assert.equal(mapToChart(res, hb, "4h", cb, "1h", { asOf: 12 * H }).value[11], 30);
});

test("a stock's day ends with its last bar, a month with its own last day, a day of 25 hours with its 25th", () => {
  const day = { value: [1, 2, 3] };
  let hb = bars(at(1, 4, 14), at(1, 5, 14), at(1, 8, 14)),
    cb = bars(at(1, 4, 14), at(1, 4, 15), at(1, 4, 16), at(1, 5, 14), at(1, 5, 15), at(1, 5, 16), at(1, 8, 14), at(1, 8, 15));
  const asOf = at(1, 8, 15) + 60;
  assert.deepEqual(mapToChart(day, hb, "1D", cb, "1h", { asOf }).value, [_, _, 1, _, _, 2, _, _]);
  assert.deepEqual(mapToChart(day, hb, "1D", cb, "1h", { wait: false, asOf }).value, [_, _, 1, 1, 1, 2, 2, 3]);
  hb = bars(at(1, 1, 0), at(2, 1, 0), at(3, 1, 0));
  cb = bars(at(1, 30, 0), at(1, 31, 0), at(2, 1, 0), at(2, 28, 0), at(2, 29, 0), at(3, 1, 0));
  assert.deepEqual(mapToChart(day, hb, "1M", cb, "1D", { asOf: at(3, 1, 12) }).value, [_, 1, _, _, 2, _]);
  hb = bars(at(11, 2, 4), at(11, 3, 4), at(11, 4, 5));
  cb = bars(at(11, 4, 2), at(11, 4, 3), at(11, 4, 4), at(11, 4, 5));
  assert.deepEqual(mapToChart(day, hb, "1D", cb, "1h", { asOf: at(11, 4, 6) }).value, [_, _, 2, _]);
  hb = bars(0, 3600, 7200);
  cb = bars(0, 1800, 7200);
  assert.deepEqual(mapToChart(day, hb, "1h", cb, "30m", { wait: false, asOf: 7300 }).value, [_, 1, 3]);
});

test("in a replay no bar has a value from after its own end, and an indicator built on one reads what was known", () => {
  const close = (i) => 100 + 10 * Math.sin(i / 5);
  const hour = Array.from({ length: 120 }, (_x, i) => ({ time: i * H, open: 1, high: 200, low: 1, close: close(i), volume: 1 }));
  const four = Array.from({ length: 30 }, (_x, i) => ({ time: 4 * i * H, open: 1, high: 200, low: 1, close: close(4 * i + 3), volume: 1 }));
  const want = ema(four.map((b) => b.close), 5);
  for (const tfWait of [undefined, false]) {
    for (const n of [50, 51, 52, 53]) {
      const pane = Object.assign(Object.create(ChartPane.prototype), {
        cfg: { tf: "1h", indicators: [] },
        replay: true,
        mtf: { "4h": { bars: four, asked: 120 * H * 1000 } },
        indResults: {},
      });
      const shown = hour.slice(0, n);
      const res = pane.computeIndicator({ id: "ema", uid: "a", tf: "4h", params: { length: 5 }, tfWait }, shown);
      const known = shown.map((_b, i) => want[Math.floor((i + 1) / 4) - 1] ?? NaN);
      assert.deepEqual(res.value, tfWait === false ? known : known.map((v, i) => ((i + 1) % 4 ? NaN : v)));
      pane.indResults.a = res;
      const child = pane.computeIndicator({ id: "sma", uid: "b", params: { length: 1, source: "ind:a:value" } }, shown);
      assert.deepEqual(child.value, known);
    }
  }
});

test("the old app's copies of the formulas are this one's", () => {
  for (const name of ["indicators.js", "series.js"]) {
    const read = (dir) => readFileSync(new URL(`../../${dir}/${name}`, import.meta.url), "utf8");
    assert.equal(read("web/lib"), read("quant-terminal/public/lib"), name);
  }
});

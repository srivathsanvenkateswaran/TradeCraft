// The interval that indicators are told, in the browser: internal/desktop/indicators' interval_test.go and
// session_test.go test the same of the desktop, and internal/customjs' interval_test.go of custom indicators.
import { test } from "node:test";
import assert from "node:assert/strict";

globalThis.window = { LightweightCharts: {} }; // chart.js reads it when it loads; nothing here draws
const { ChartPane } = await import("../js/chart.js");
const { compute, registerIndicator } = await import("../lib/indicators.js");
const { barEnd, lateness, lineBreak, parseTf, renko, resample } = await import("../lib/series.js");
const { conditionFn, backtest } = await import("../lib/backtest.js");

const monday = 1_600_041_600;
const walk = (n, start, step) => {
  let seed = 7,
    price = 100;
  return Array.from({ length: n }, (_x, i) => {
    seed = (seed * 48271) % 2147483647;
    const open = price;
    price = Math.max(5, price + (seed / 2147483647 - 0.5) * 3);
    return { time: start + i * step, open, high: Math.max(open, price) + 0.2, low: Math.min(open, price) - 0.2, close: price, volume: 1 };
  });
};
const paneOf = (tf, more = {}) => Object.assign(Object.create(ChartPane.prototype), { cfg: { tf, indicators: [] }, mtf: {}, indResults: {}, ...more });

test("automatic pivots and HV go by the chart's interval on every chart type", () => {
  for (const [tf, period, year] of [["1h", "week", 365], ["1D", "month", 365], ["1W", "month", 365 / 7]]) {
    const raw = walk(1500, monday, parseTf(tf).seconds);
    for (const [type, bars] of Object.entries({ candles: raw, renko: renko(raw), lineBreak: lineBreak(raw) })) {
      const pane = paneOf(tf);
      const p = pane.computeIndicator({ id: "pivots", uid: "p", params: {} }, bars);
      assert.deepEqual(p.p, compute("pivots", bars, { period }).p, `${type} ${tf}`);
      const hv = pane.computeIndicator({ id: "hv", uid: "h", params: {} }, bars).value.at(-1);
      const lr = bars.slice(-10).map((b, i) => Math.log(b.close / bars[bars.length - 11 + i].close));
      const mean = lr.reduce((a, b) => a + b, 0) / 10;
      const want = 100 * Math.sqrt((lr.reduce((a, b) => a + (b - mean) ** 2, 0) / 10) * year);
      assert.ok(Math.abs(hv - want) < 1e-9 * want, `${type} ${tf}: ${hv}, want ${want}`);
    }
  }
});

test("rules, the tester and custom indicators are told it too", () => {
  registerIndicator({
    id: "custom:interval",
    name: "Interval",
    outputs: [{ key: "told" }, { key: "same" }, { key: "part" }, { key: "given" }],
    calc: (bars, p, ta) => ({
      told: bars.map(() => ta.interval ?? -1),
      inputs: Object.keys(p).length,
      same: ta.compute("hv", bars).value,
      part: [...ta.compute("hv", bars.slice(1)).value, NaN],
      given: ta.compute("hv", bars, {}, 604800).value,
    }),
  });
  const bars = walk(60, monday, 3600);
  const hv = (step) => compute("hv", bars, {}, step).value[59];
  assert.notEqual(hv(3600), hv(604800));
  for (const [step, told, same] of [[604800, 604800, hv(604800)], [3600, 3600, hv(3600)], [undefined, -1, hv(3600)]]) {
    const r = compute("custom:interval", bars, {}, step);
    const got = [r.told[59], r.inputs, r.same[59], r.part[58], r.given[59]];
    [told, 0, same, hv(3600), hv(604800)].forEach((v, i) => assert.ok(Math.abs(got[i] - v) < 1e-9, `${step}: ${got}`));
  }
  const indicators = { s: { id: "custom:interval" } },
    rule = { left: "s", op: ">", right: 604799 };
  assert.equal(conditionFn(bars, indicators, {}, 604800)(rule)(5), true);
  assert.equal(conditionFn(bars, indicators)(rule)(5), false);
  const strategy = { indicators, entryLong: [rule] };
  assert.ok(backtest(bars, strategy, { step: 604800 }).openTrade, "the long is open at the end");
  assert.equal(backtest(bars, strategy).openTrade, null);
});

test("a stock's 4h value is on the bar that has its last price, live and in a replay", () => {
  const H = 3600;
  for (const [open, hours, late] of [[14.5, 7, 1800], [3.75, 7, 2700], [0, 24, 0]]) {
    const hour = walk(10 * hours, 0, 1).map((b, i) => ({ ...b, time: monday + Math.floor(i / hours) * 24 * H + (open + (i % hours)) * H }));
    for (const htf of ["2h", "4h"]) {
      const hb = resample(hour, htf),
        sec = parseTf(htf).seconds;
      assert.equal(lateness(hour, "1h", htf), late);
      const ind = { id: "sma", uid: "c", tf: htf, params: { length: 1 } };
      const mtf = { [htf]: { bars: hb, late, asked: 1e15 } };
      const closes = (i) => Math.floor(hour[i].time / sec) !== Math.floor((hour[i + 1]?.time ?? Infinity) / sec);
      // Each hour in quarters, of which only the last has its close.
      const quarters = hour.flatMap((b) => [0, 1, 2, 3].map((q) => ({ ...b, time: b.time + q * 900, close: q < 3 ? b.open : b.close })));
      for (const [tf, shown, per] of [["1h", hour, 1], ["15m", quarters, 4]]) {
        const want = shown.map((b, i) => (i % per === per - 1 && closes(Math.floor(i / per)) ? b.close : NaN));
        assert.deepEqual(paneOf(tf, { mtf }).computeIndicator(ind, shown).value, want, `${open} ${htf} on ${tf}`);
        for (let n = 3 * hours * per; n < 5 * hours * per; n++) {
          const got = paneOf(tf, { mtf, replay: { index: n - 1 } }).computeIndicator(ind, shown.slice(0, n)).value;
          assert.deepEqual(got.slice(0, -1), want.slice(0, n - 1), `${open} ${htf} on ${tf}, replay ${n}`);
          // The newest bar may wait for a higher bar whose hours aren't over.
          const bar = hour[Math.floor((n - 1) / per)].time;
          const over = barEnd(shown[n - 1].time, tf) >= (Math.floor(bar / sec) + 1) * sec + late;
          assert.deepEqual(got.at(-1), over ? want[n - 1] : NaN, `${open} ${htf} on ${tf}, newest of ${n}`);
          // Without the wait it shows the last close there was, and none to come.
          const now = paneOf(tf, { mtf, replay: { index: n - 1 } }).computeIndicator({ ...ind, tfWait: false }, shown.slice(0, n)).value.at(-1);
          assert.equal(now, want.slice(0, over ? n : n - 1).findLast(Number.isFinite), `${open} ${htf} on ${tf}, no wait, newest of ${n}`);
        }
      }
    }
  }
});

test("a newest bar at the time of its last trade isn't late, on a whole minute either", () => {
  const H = 3600;
  for (const [first, want] of [[0, 0], [14.5 * H, 1800]]) {
    const bars = walk(7, monday + first, H);
    const trade = { ...bars[0], time: monday + 24 * H + 15 * H + 42 * 60 };
    assert.equal(lateness([...bars, trade], "1h", "4h"), want);
    assert.equal(lateness([...bars, { ...trade, time: trade.time + 7 }], "1h", "4h"), want);
  }
});

test("the legend leaves out what 365 becomes on weekly charts", () => {
  const pane = paneOf("1W");
  assert.equal(pane.indicatorParamsLabel({ id: "hv", uid: "h", params: {} }), "10 365");
  assert.equal(pane.indicatorParamsLabel({ id: "hv", uid: "h", params: { length: 20, weekly: "365" } }), "20 365");
});

test("a bar of several days ends at the new year, where the server starts the next one", () => {
  const dec30 = Date.UTC(2026, 11, 30) / 1000;
  assert.equal(barEnd(dec30, "3D"), Date.UTC(2027, 0, 1) / 1000);
  assert.equal(barEnd(Date.UTC(2026, 11, 18) / 1000, "3D"), Date.UTC(2026, 11, 21) / 1000);
});

test("a 3D chart folds the stream's days into its bar, and starts again on 1 January", async () => {
  const { dayFolder, bucketStart } = await import("../lib/series.js");
  const d = (s) => Date.parse(s + "T00:00:00Z") / 1000;
  assert.equal(bucketStart(d("2026-12-20"), "3D"), d("2026-12-18"));
  assert.equal(bucketStart(d("2027-01-02"), "3D"), d("2027-01-01"));
  const f = dayFolder("3D");
  assert.equal(f.fold({ time: d("2026-12-19"), open: 1, high: 1, low: 1, close: 1, volume: 1 }), null);
  f.seed([
    { time: d("2026-12-18"), open: 10, high: 12, low: 9, close: 11, volume: 5 },
    { time: d("2026-12-19"), open: 11, high: 13, low: 10, close: 12, volume: 3 },
  ]);
  assert.deepEqual(f.fold({ time: d("2026-12-19"), open: 11, high: 15, low: 10, close: 14, volume: 4 }),
    { time: d("2026-12-18"), open: 10, high: 15, low: 9, close: 14, volume: 9 });
  assert.deepEqual(f.fold({ time: d("2026-12-20"), open: 14, high: 14, low: 8, close: 9, volume: 2 }),
    { time: d("2026-12-18"), open: 10, high: 15, low: 8, close: 9, volume: 11 });
  assert.equal(f.fold({ time: d("2026-12-21"), open: 9, high: 9, low: 9, close: 9, volume: 1 }).time, d("2026-12-21"));
});

test("a 3D chart's folder asks for its days again after a failure, at most every 5 seconds", async () => {
  const { dayFolder, seeder } = await import("../lib/series.js");
  const d = (s) => Date.parse(s + "T00:00:00Z") / 1000;
  const f = dayFolder("3D");
  let clock = 0, asked = 0;
  const seed = seeder(f, () => {
    if (++asked === 1) throw new Error("Binance is busy");
    return [{ time: d("2026-12-18"), open: 10, high: 12, low: 9, close: 11, volume: 5 }, { time: d("2026-12-19"), open: 11, high: 13, low: 10, close: 12, volume: 3 }];
  }, 5000, () => clock);
  await seed(); // the socket opens: the request fails
  assert.equal(f.seeded, false);
  clock = 1000;
  assert.equal(seed(), undefined); // the next day, too soon: nothing is asked
  assert.equal(asked, 1);
  clock = 6000;
  await seed();
  assert.equal(asked, 2);
  assert.equal(f.seeded, true);
  assert.equal(f.fold({ time: d("2026-12-19"), open: 11, high: 15, low: 10, close: 14, volume: 4 }).close, 14);
  assert.equal(seed(), undefined); // seeded: nothing more is asked
  assert.equal(asked, 2);
});

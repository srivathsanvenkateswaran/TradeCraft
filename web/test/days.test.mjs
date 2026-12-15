// The exchange's trading days in the browser: the server sends them with the bars (/api/candles?days=1), and the page
// has no hours or holidays of its own. internal/ta's parity test compares the calculations with Go's on every exchange;
// this is that the chart, the tester, the profiles and custom indicators are given them.
import { test } from "node:test";
import assert from "node:assert/strict";

globalThis.window = { LightweightCharts: {} }; // chart.js reads it when it loads; nothing here draws
const { ChartPane } = await import("../js/chart.js");
const { SessionVolumeProfile } = await import("../js/volume-profile.js");
const { barDays, compute, registerIndicator } = await import("../lib/indicators.js");
const { backtest } = await import("../lib/backtest.js");
const { quantChecks } = await import("../lib/robustness.js");

const H = 3600;
// Nasdaq futures from Sunday 2026-12-13 17:00 Chicago (23:00 UTC): Monday's 23 hours, and Tuesday's.
const sunday = Date.UTC(2026, 11, 13, 23) / 1000;
const price = (i) => 100 + ((i * i) % 17);
const bars = [...Array(23).keys(), ...[...Array(23).keys()].map((i) => i + 24)].map((h, i) => ({ time: sunday + h * H, open: price(i), high: price(i), low: price(i), close: price(i), volume: 1 + (i % 3) }));
const days = [{ from: sunday, date: "2026-12-14" }, { from: sunday + 24 * H, date: "2026-12-15" }];
const paneOf = (more = {}) => Object.assign(Object.create(ChartPane.prototype), { cfg: { tf: "1h", indicators: [] }, mtf: {}, indResults: {}, days, ...more });

test("VWAP begins with the exchange's day on the chart, on another's line, in a custom indicator and in rules", () => {
  const vwap = (from, to) => bars.slice(from, to + 1).reduce((s, b) => s + b.close * b.volume, 0) / bars.slice(from, to + 1).reduce((s, b) => s + b.volume, 0);
  const want = bars.map((_b, i) => vwap(i < 23 ? 0 : 23, i));
  const near = (got, what) => got.forEach((v, i) => assert.ok(Math.abs(v - want[i]) < 1e-9, `${what}, bar ${i}: ${v}, want ${want[i]}`));
  const pane = paneOf();
  near(pane.computeIndicator({ id: "vwap", uid: "v", params: {} }, bars).value, "the chart");
  pane.indResults.e = { value: bars.map((b) => b.close) };
  near(pane.computeIndicator({ id: "vwap", uid: "v", params: { source: "ind:e:value" } }, bars).value, "a line");
  registerIndicator({ id: "custom:days", name: "Days", outputs: [{ key: "value" }], calc: (b, p, ta) => ({ value: ta.compute("vwap", b).value }) });
  near(compute("custom:days", bars, {}, H, days).value, "a custom indicator");
  const indicators = { v: { id: "vwap" } };
  const strategy = { indicators, entryLong: [{ left: "close", op: ">", right: "v" }], exitLong: [{ left: "close", op: "<", right: "v" }] };
  const trades = (opts) => JSON.stringify(backtest(bars, strategy, opts).trades);
  assert.notEqual(trades({ step: H, days }), trades({ step: H }));
  assert.doesNotThrow(() => quantChecks(bars, strategy, { step: H, days, mcRuns: 10 }));
});

test("a session profile is the exchange's day, and without days UTC's", () => {
  const split = (list) => { const d = barDays(list, H); return SessionVolumeProfile.sessions(bars, "day", (t, p) => d.period(t, p)); };
  assert.deepEqual(split(days), [{ from: 0, to: 22 }, { from: 23, to: 45 }]);
  assert.deepEqual(split(undefined), [{ from: 0, to: 0 }, { from: 1, to: 23 }, { from: 24, to: 45 }]);
});

test("a stock's daily value ends with its session, live and in a replay", () => {
  // Monday and Tuesday in New York, 14:30 to 21:00 UTC, by half hours.
  const monday = Date.UTC(2026, 11, 14) / 1000;
  const shown = [0, 1].flatMap((d) => Array.from({ length: 13 }, (_x, i) => ({ time: monday + d * 24 * H + 14.5 * H + i * 1800, open: 1, high: 1, low: 1, close: 1, volume: 1 })));
  const hb = [201, 202].map((close, d) => ({ time: monday + d * 24 * H, open: close, high: close, low: close, close, volume: 1 }));
  const closes = [0, 1].map((d) => monday + d * 24 * H + 21 * H);
  const ind = { id: "sma", uid: "d", tf: "1D", params: { length: 1 } };
  const at = (asked, more = {}) => paneOf({ cfg: { tf: "30m", indicators: [] }, mtf: { "1D": { bars: hb, closes, asked: asked * 1000 } }, ...more }).computeIndicator(ind, more.replay ? shown.slice(0, more.replay.index + 1) : shown).value;
  assert.deepEqual([at(closes[1])[12], at(closes[1])[25]], [201, 202]);
  assert.deepEqual([at(closes[1] - 1)[12], at(closes[1] - 1)[25]], [201, NaN]);
  assert.equal(at(1e12, { replay: { index: 12 } })[12], 201);
  assert.equal(at(1e12, { replay: { index: 11 } }), undefined); // no day has closed
});

test("the daily bars are asked for again a minute after the close, once more half an hour later, and less and less of a source that fails", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: 1_000_000_000 });
  const close = 1_000_000 + 3600,
    due = close * 1000 + 60000;
  let asked = [],
    answer = { candles: [], closes: [0, close], freshness: { kind: "unknown-delay" } };
  globalThis.fetch = async () => {
    asked.push(Date.now());
    if (!answer) throw new Error("no answer");
    return { ok: true, status: 200, headers: new Map(), json: async () => answer, text: async () => JSON.stringify(answer) };
  };
  const settle = async () => { for (let i = 0; i < 20; i++) await Promise.resolve(); await new Promise((r) => setImmediate(r)); };
  const until = async (ms) => { while (Date.now() < ms) { t.mock.timers.tick(Math.min(30000, ms - Date.now())); await settle(); } };
  const pane = paneOf({ render() {} });
  await pane.loadMtf("1D");
  assert.equal(pane.mtf["1D"].delay, 20 * 60000); // what Yahoo says of London, Tokyo and Sydney, the latest there are
  asked = [];
  const first = due + 20 * 60000;
  await until(first - 1);
  assert.deepEqual(asked, []);
  await until(first);
  assert.deepEqual(asked, [first]);
  await until(first + 864e5);
  assert.deepEqual(asked, [first, first + 30 * 60000]);

  // The next day's close, at a source that fails.
  const next = close + 86400 * 2,
    from = next * 1000 + 60000 + 20 * 60000;
  pane.mtf["1D"].closes = [close, next];
  pane.mtf["1D"].bars = ["kept"];
  answer = null;
  asked = [];
  pane.watchCloses();
  await until(from + 46 * 60000);
  assert.deepEqual(asked.map((x) => (x - from) / 60000), [0, 1, 3, 7, 15, 30, 45]);
  assert.deepEqual(pane.mtf["1D"].bars, ["kept"]);
});

test("a live refresh that fails five minutes before the close keeps the daily bars, and they are asked for after it", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: 1_000_000_000 });
  const close = 1_000_000 + 3600,
    due = close * 1000 + 60000;
  let asked = [],
    fail = false;
  const answer = { candles: [{ time: close - 86400, close: 201 }], closes: [close], freshness: { kind: "live" } };
  globalThis.fetch = async () => {
    asked.push(Date.now());
    if (fail) throw new Error("no answer");
    return { ok: true, status: 200, headers: new Map(), json: async () => answer, text: async () => JSON.stringify(answer) };
  };
  const settle = async () => { for (let i = 0; i < 20; i++) await Promise.resolve(); await new Promise((r) => setImmediate(r)); };
  const until = async (ms) => { while (Date.now() < ms) { t.mock.timers.tick(Math.min(30000, ms - Date.now())); await settle(); } };
  const bar = { time: close - 3600, open: 1, high: 1, low: 1, close: 1, volume: 1 };
  const pane = paneOf({ render() {}, app: { onPrice() {} }, bars: [bar], cfg: { tf: "5m", type: "renko", indicators: [] } });
  await until(close * 1000 - 7 * 60000);
  await pane.loadMtf("1D");
  asked = [];
  fail = true;
  await until(close * 1000 - 5 * 60000);
  pane.merge([{ ...bar, time: close - 300 }]);
  await settle();
  assert.equal(asked.length, 1);
  assert.deepEqual(pane.mtf["1D"].bars, answer.candles);
  fail = false;
  await until(due + 60000);
  assert.deepEqual(asked.map((x) => (x - close * 1000) / 60000), [-5, 1]); // minutes from the close
  assert.deepEqual(pane.mtf["1D"].bars, answer.candles);
  assert.equal(pane.mtf["1D"].error, undefined);
});

test("a history cut in the middle of a day doesn't take that day for a whole one", () => {
  // The days are the whole chart's, the bars a part of it (a custom indicator's, a replay's).
  const all = [{ from: sunday - 72 * H, date: "2026-12-11" }, ...days, { from: sunday + 48 * H, date: "2026-12-16" }];
  assert.equal(barDays(all, H).opens(sunday, "day"), true);
  assert.equal(barDays(all, H).opens(sunday + 5 * H, "day"), false);
  const pdh = (list) => compute("pivots", list, { period: "day" }, H, all).p[list.findIndex((b) => b.time === sunday + 24 * H)];
  assert.ok(Number.isFinite(pdh(bars)));
  assert.ok(Number.isNaN(pdh(bars.slice(5))));
});

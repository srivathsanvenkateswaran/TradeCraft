// Times the JS backtest and quantChecks on the bars BenchmarkBacktest10y and BenchmarkQuantChecks10y
// use (3650 daily bars from mulberry32(42)), to compare with the Go benchmarks.
//   node internal/quant/testdata/bench.mjs quant-terminal/public/lib
import { pathToFileURL } from "node:url";
import path from "node:path";

const lib = path.resolve(process.argv[2]);
const B = await import(pathToFileURL(`${lib}/backtest.js`).href);
const Q = await import(pathToFileURL(`${lib}/quant.js`).href);

let a = 42;
const rand = () => {
  a = (a + 0x6d2b79f5) >>> 0;
  let t = a;
  t = Math.imul(t ^ (t >>> 15), t | 1);
  t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
};
const bars = [];
let price = 100;
for (let i = 0; i < 3650; i++) {
  const o = price;
  const c = o * (1 + (rand() - 0.5) * 0.04);
  const h = Math.max(o, c) * (1 + rand() * 0.015);
  const l = Math.min(o, c) * (1 - rand() * 0.015);
  bars.push({ time: 1500000000 + i * 86400, open: o, high: h, low: l, close: c, volume: 1000 });
  price = c;
}

const time = (label, fn) => {
  for (let i = 0; i < 3; i++) fn(); // warm up the JIT
  let n = 0;
  const start = performance.now();
  while (performance.now() - start < 2000) {
    fn();
    n++;
  }
  console.log(`${label}\t${((performance.now() - start) / n).toFixed(2)} ms/op\t(${n} runs)`);
};
for (const [name, key] of [["EMA", "EMA cross (9/21)"], ["MACD", "MACD + 200 EMA trend filter"]]) {
  const s = B.EXAMPLE_STRATEGIES[key];
  time(`backtest/${name}`, () => B.backtest(bars, s));
  time(`quantChecks/${name}`, () => Q.quantChecks(bars, s));
}

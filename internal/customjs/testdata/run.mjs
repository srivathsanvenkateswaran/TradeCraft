// Runs custom indicator files the way server.js does (import, registerIndicator({ ...mod.default, id }),
// compute) for the parity tests in this package.
//   node run.mjs <path to indicators.js> <input.json> <output.json>
// input:  { barSets: { name: [bars] }, cases: [{ file, set, params }], bench?: { file, set, params, runs } }
// output: { results: [{ loadError } | { error } | { keys... }], bench?: { nsPerOp } }
// Numbers JSON can't hold are written as strings ("NaN", "Infinity", "-Infinity", "undefined").
import { readFileSync, writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const [lib, inFile, outFile] = process.argv.slice(2);
const I = await import(pathToFileURL(lib).href);
const input = JSON.parse(readFileSync(inFile, "utf8"));

const enc = (v) => {
  if (v === undefined) return "undefined";
  if (typeof v === "number" && !Number.isFinite(v)) return String(v);
  return v;
};
const encode = (res) => {
  const out = {};
  for (const [k, v] of Object.entries(res)) {
    if (Array.isArray(v) && v.every((x) => x == null || typeof x === "number" || typeof x === "boolean")) {
      out[k] = Array.from(v, (x) => (typeof x === "boolean" ? (x ? 1 : 0) : enc(x)));
    } else out[k] = v;
  }
  return out;
};

const ids = new Map();
async function load(file) {
  if (!ids.has(file)) {
    const id = `custom:node-${ids.size}`;
    try {
      const mod = await import(pathToFileURL(file).href);
      I.registerIndicator({ ...mod.default, id });
      ids.set(file, { id });
    } catch (e) {
      ids.set(file, { error: e.message });
    }
  }
  return ids.get(file);
}

const results = [];
for (const { file, set, params } of input.cases || []) {
  const l = await load(file);
  if (l.error) {
    results.push({ loadError: l.error });
    continue;
  }
  try {
    results.push(encode(I.compute(l.id, input.barSets[set], params)));
  } catch (e) {
    results.push({ error: String(e.message) });
  }
}

let bench;
if (input.bench) {
  const { file, set, params, runs } = input.bench;
  const { id } = await load(file);
  const bars = input.barSets[set];
  for (let i = 0; i < 5; i++) I.compute(id, bars, params); // warm up the JIT
  const t0 = process.hrtime.bigint();
  for (let i = 0; i < runs; i++) I.compute(id, bars, params);
  bench = { nsPerOp: Number(process.hrtime.bigint() - t0) / runs };
}
writeFileSync(outFile, JSON.stringify({ results, bench }));

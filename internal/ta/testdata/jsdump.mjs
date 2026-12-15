// Runs the JS indicator engine for TestParityWithJS.
//   node jsdump.mjs <path to indicators.js> <input.json> <output.json>
// input:  { barSets: { name: [bars] }, cases: [{ id, set, params, step, days }], meta: true }
// output: { meta: [defs without calc], api: GET /api/indicators body for the built-ins,
//          results: [{ error } | { keys... }] }
// Numbers that JSON can't hold are written as strings: "NaN", "Infinity", "-Infinity", and
// "undefined" for holes, so the Go side can tell them apart.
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
    if (Array.isArray(v) && v.every((x) => x == null || typeof x === "number")) {
      out[k] = Array.from(v, enc); // Array.from visits holes too
    } else out[k] = v;
  }
  return out;
};

const results = input.cases.map(({ id, set, params, step, days }) => {
  try {
    return encode(I.compute(id, input.barSets[set], params, step, days ?? undefined));
  } catch (e) {
    return { error: String(e.message) };
  }
});
const meta = I.INDICATORS.filter((d) => !d.id.startsWith("custom:")).map(({ calc, ...d }) => d);
// server.js's mapping for GET /api/indicators, as the bytes it sends.
const api = JSON.stringify(
  I.INDICATORS.filter((d) => !d.id.startsWith("custom:")).map((d) => ({
    id: d.id,
    name: d.name,
    inputs: (d.inputs || []).map(({ key, type, default: def, options }) => ({ key, type, default: def, ...(options ? { options } : {}) })),
    outputs: (d.outputs || []).map((o) => o.key),
  })),
);
writeFileSync(outFile, JSON.stringify({ meta, api, results }));

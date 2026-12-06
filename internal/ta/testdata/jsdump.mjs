// Runs the JS indicator engine for TestParityWithJS.
//   node jsdump.mjs <path to indicators.js> <input.json> <output.json>
// input:  { barSets: { name: [bars] }, cases: [{ id, set, params }], meta: true }
// output: { meta: [defs without calc], results: [{ error } | { keys... }] }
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

const results = input.cases.map(({ id, set, params }) => {
  try {
    return encode(I.compute(id, input.barSets[set], params));
  } catch (e) {
    return { error: String(e.message) };
  }
});
const meta = I.INDICATORS.filter((d) => !d.id.startsWith("custom:")).map(({ calc, ...d }) => d);
writeFileSync(outFile, JSON.stringify({ meta, results }));

// Runs the chart-type transforms of web/lib/series.js for TestTransformsMatchSeriesJS.
//   node seriesdump.mjs <path to series.js> <input.json> <output.json>
// input:  { barSets: { name: [bars] }, cases: [{ fn, set, args }] }
// output: [[rows] per case], each row as the function returned it
// Numbers that JSON can't hold are written as strings: "NaN", "Infinity", "-Infinity".
import { readFileSync, writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const [lib, inFile, outFile] = process.argv.slice(2);
const S = await import(pathToFileURL(lib).href);
const input = JSON.parse(readFileSync(inFile, "utf8"));

const enc = (_, v) => (typeof v === "number" && !Number.isFinite(v) ? String(v) : v);
const results = input.cases.map(({ fn, set, args }) => S[fn](input.barSets[set], ...args));
writeFileSync(outFile, JSON.stringify(results, enc));

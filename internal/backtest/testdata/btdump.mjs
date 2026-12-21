// Runs the JS strategy tester and quant checks for the Go parity tests.
//   node btdump.mjs <quant-terminal/public/lib> <input.json> <output.json>
// input:  { barSets: { name: [bars] }, cases: [{ set, strategy, sub?, quant?, mcRuns?, csv? }] }
// output: { examples, results: [{ backtest | backtestError, csv?, quant? | quantError? }] }, each
//         result as the JSON.stringify text the Node server would send, so Go can compare bytes.
//         The strategy arrives as JSON text so its key order is the one the case wrote.
import { readFileSync, writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const [lib, inFile, outFile] = process.argv.slice(2);
const B = await import(pathToFileURL(`${lib}/backtest.js`).href);
const Q = await import(pathToFileURL(`${lib}/quant.js`).href);
const input = JSON.parse(readFileSync(inFile, "utf8"));

const results = input.cases.map(({ set, strategy, sub, quant, mcRuns, csv, pointValue }) => {
  const bars = input.barSets[set];
  const subBars = sub ? input.barSets[sub] : null;
  const strat = JSON.parse(strategy);
  const out = {};
  try {
    const r = B.backtest(bars, strat, pointValue ? { subBars, pointValue } : { subBars });
    out.backtest = JSON.stringify(r);
    if (csv) out.csv = B.tradesCsv(r.trades);
  } catch (e) {
    out.backtestError = String(e.message);
  }
  if (quant) {
    try {
      out.quant = JSON.stringify(Q.quantChecks(bars, strat, { subBars, ...(mcRuns ? { mcRuns } : {}) }));
    } catch (e) {
      out.quantError = String(e.message);
    }
  }
  return out;
});
writeFileSync(outFile, JSON.stringify({ examples: JSON.stringify(B.EXAMPLE_STRATEGIES), results }));

// Package ta is the technical-indicator engine: a Go port of quant-terminal/public/lib/indicators.js
// (the browser keeps its own JS copy, web/lib/indicators.js, for charting). The server uses it for the
// screener's technical filter, the backtest API, alert evaluation and the PTQ translator.
//
// # Series and missing values
//
// A series is a []float64 the same length as the bars (a few overlay lines are longer; see
// Result.ExtendBars). JS marks a missing value with NaN, and reading past either end of an array gives
// undefined, which turns into NaN as soon as it is used in arithmetic. Both map to NaN here, so
// math.IsNaN is the Go spelling of the JS isNum check. No numeric indicator output is ever JS null;
// the only null the JS returns is in barColors, which is "" here. ±Infinity stays ±Inf (division by
// zero gives the same Inf or NaN in Go as in JS). jsonx.F, or Result's MarshalJSON, writes NaN and
// ±Inf as null, which is what JSON.stringify does.
//
// # Matching the JS
//
// Every formula keeps the JS order of operations, so results agree to the last bit or two. Products
// that feed an addition are written float64(a*b) + c: the explicit conversion stops the compiler from
// fusing them into one FMA instruction (it does on arm64), which JS never does. Math functions (log,
// exp, pow, acos, log10) can differ from V8's by one ulp. TestParityWithJS runs the JS through node, when
// it is installed, and compares every output of every built-in.
//
// Highest, Lowest and the "whole window" check run in O(n) where the JS rescans each window; the
// values are the same. Other windows (WMA, ALMA, LinReg, Dev) keep the JS loops so rounding matches.
//
// # Params
//
// Compute merges params over the indicator's defaults the way JS's {...defaults, ...params} does,
// except that a nil value keeps the default (JS would use null). Numbers may be any Go numeric type or
// a numeric string. Int inputs truncate toward zero: JS would use a fractional length such as 2.5 as
// it is, which leaves most windows all NaN. Zero and negative lengths behave as in JS.
//
// # The JS ta object
//
// Custom JS indicators get a `ta` object with these helpers; a goja adapter can expose the Go ones:
//
//	sma SMA, ema EMA, rma RMA, wma WMA, vwma VWMA, hma HMA, dema DEMA, tema TEMA, alma ALMA,
//	linreg LinReg, stdev Stdev, dev Dev, highest Highest, lowest Lowest, change Change, sum Sum,
//	rsi RSI, atr ATR, tr TR, crossover Crossover/CrossoverValue, crossunder Crossunder/CrossunderValue,
//	compute Compute, source Source, macd MACD, supertrend Supertrend, psar PSAR, dmi DMI
package ta

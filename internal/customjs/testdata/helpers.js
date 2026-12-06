// Calls every ta helper with ordinary and odd arguments, for the parity test against node.
export default {
  name: "Helper probe",
  calc(bars, p, ta) {
    const out = { value: ta.source(bars) };
    const src = ta.source(bars, p.source || "close");
    const lengths = { u: undefined, n1: 1, n2: 2, n14: 14, n0: 0, neg: -3, frac: 2.5, str: "14", nan: NaN, nul: null, yes: true, big: 5000 };
    const win = ["sma", "ema", "rma", "wma", "hma", "dema", "tema", "stdev", "dev", "highest", "lowest", "sum", "change", "linreg", "alma", "rsi"];
    for (const f of win)
      for (const [k, n] of Object.entries(lengths)) {
        if ((f === "wma" || f === "hma") && k === "str") continue; // JS gives meaningless values there
        out[`${f}_${k}`] = ta[f](src, n);
      }
    for (const [k, n] of Object.entries(lengths)) out[`atr_${k}`] = ta.atr(bars, n);
    out.vwma = ta.vwma(src, ta.source(bars, "volume"), 10);
    out.vwma_frac = ta.vwma(src, ta.source(bars, "volume"), 1.5);
    out.alma_opts = ta.alma(src, 9, 0.5, 3);
    out.alma_str = ta.alma(src, "9", "0.5", 3);
    out.linreg_off = ta.linreg(src, 20, 2);
    out.tr = ta.tr(bars);
    const fast = ta.ema(src, 5), slow = ta.ema(src, 13);
    out.xover = ta.crossover(fast, slow);
    out.xunder = ta.crossunder(fast, slow);
    out.xover_k = ta.crossover(ta.rsi(src), 50);
    out.xunder_k = ta.crossunder(ta.rsi(src), "50");
    out.xover_u = ta.crossover(fast);
    out.xover_short = ta.crossover(fast, slow.slice(0, 50));
    for (const [k, args] of Object.entries({ d: [], c: [5, 13, 4], f: [5, 2.5, 4] })) {
      const m = ta.macd(src, ...args);
      out[`macd_${k}_macd`] = m.macd;
      out[`macd_${k}_signal`] = m.signal;
      out[`macd_${k}_hist`] = m.hist;
      out[`macd_${k}_colors`] = m.colors.map((c) => ["#1c9f77", "rgba(28,159,119,0.45)", "#e0506a", "rgba(224,80,106,0.45)"].indexOf(c));
    }
    for (const [k, args] of Object.entries({ d: [], c: [2, 7], f: [3, 7.5] })) {
      const s = ta.supertrend(bars, ...args);
      out[`st_${k}_st`] = s.st;
      out[`st_${k}_dir`] = s.dir;
    }
    out.psar = ta.psar(bars);
    out.psar_c = ta.psar(bars, 0.01, 0.03, 0.3);
    for (const [k, args] of Object.entries({ d: [], c: [7, 5], fa: [7, 5.5], fd: [7.5, 5] })) {
      const d = ta.dmi(bars, ...args);
      out[`dmi_${k}_plus`] = d.plus;
      out[`dmi_${k}_minus`] = d.minus;
      out[`dmi_${k}_adx`] = d.adx;
    }
    for (const f of ["open", "high", "low", "volume", "hl2", "hlc3", "ohlc4", "hlcc4", "nope"]) out[`src_${f}`] = ta.source(bars, f);
    // compute: a built-in with params, and its extras
    const bb = ta.compute("bb", bars, { length: 10 });
    out.bb_upper = bb.upper;
    out.bb_basis = bb.basis;
    out.macd_hist_colors = ta.compute("macd", bars).colors.map((c) => c.length);
    out.bars_slice = ta.sma(ta.source(bars.slice(10)), 3);
    out.plain_array = ta.sma([1, 2, null, 4, "5", 6, undefined, 8], 2);
    return out;
  },
};

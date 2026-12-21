// Timeframes, resampling and chart-type transforms. Shared by the browser and the server.

const UNIT_SEC = { s: 1, m: 60, h: 3600, D: 86400, W: 604800, M: 2592000 };

// "15m" -> { n: 15, unit: 'm', seconds: 900 }. Accepts 1s..59s, minutes, hours, D, W, M.
// Most bars one chart loads. Binance, Bybit and BloFin page back this far; the chart draws only what's on screen.
export const MAX_BARS = 50000;

export function parseTf(tf) {
  const m = /^(\d+)?([smhDWM])$/.exec(String(tf).trim());
  if (!m)
    throw new Error(
      `Bad timeframe "${tf}". Use forms like 1s, 5m, 4h, 1D, 1W, 1M.`,
    );
  const n = Number(m[1] || 1);
  if (n < 1) throw new Error(`Bad timeframe "${tf}"`);
  return { n, unit: m[2], seconds: n * UNIT_SEC[m[2]] };
}

export const isIntraday = (tf) => parseTf(tf).seconds < 86400;

// Start of the bucket a bar at time t (UTC seconds) belongs to.
export function bucketStart(t, tf) {
  const { n, unit } = parseTf(tf);
  if (unit === "M") {
    const d = new Date(t * 1000);
    const months = d.getUTCFullYear() * 12 + d.getUTCMonth();
    const start = months - (months % n);
    return Date.UTC(Math.floor(start / 12), start % 12, 1) / 1000;
  }
  if (unit === "W") {
    const day = Math.floor(t / 86400);
    const monday = day - ((day + 3) % 7); // 1970-01-01 was a Thursday
    const week = Math.floor(monday / 7);
    return (monday - (week % n) * 7) * 86400;
  }
  const size = n * UNIT_SEC[unit];
  if (unit === "D" && n > 1) {
    // Bars of several days count from 1 January, UTC, as the server's and TradingView's do.
    const jan1 = Date.UTC(new Date(t * 1000).getUTCFullYear(), 0, 1) / 1000;
    return jan1 + Math.floor((t - jan1) / size) * size;
  }
  return Math.floor(t / size) * size;
}

// A chart of several days kept up to date with a stream of days (Binance's kline_1d), as the desktop's
// live.Folder does: seed(days) with the forming bar's days, then fold(day) is the chart's bar that the day
// updates, or null before the seed and for an older day.
export function dayFolder(tf) {
  let seeded = false, bucket = 0, prior = null, cur = null;
  const merge = (a, b) => (a ? { ...a, high: Math.max(a.high, b.high), low: Math.min(a.low, b.low), close: b.close, volume: (a.volume || 0) + (b.volume || 0) } : { ...b });
  return {
    get seeded() {
      return seeded;
    },
    seed(days) {
      if (!days?.length) return;
      cur = days.at(-1);
      bucket = bucketStart(cur.time, tf);
      prior = null;
      for (const d of days.slice(0, -1)) if (bucketStart(d.time, tf) === bucket) prior = merge(prior, d);
      seeded = true;
    },
    fold(d) {
      if (!seeded || d.time < cur.time) return null;
      if (d.time > cur.time) {
        const b = bucketStart(d.time, tf);
        if (b === bucket) prior = merge(prior, cur);
        else (bucket = b), (prior = null);
      }
      cur = d;
      return { ...merge(prior, d), time: bucket };
    },
  };
}

// A function that asks load() for the days of folder (dayFolder) while it has none: when called, unless a request
// is under way or one went out less than `every` ms ago. A failed request leaves the folder as it was, and the next
// call, on the stream's next day, asks again.
export function seeder(folder, load, every = 5000, now = () => Date.now()) {
  let pending = false,
    at = -Infinity;
  return () => {
    if (folder.seeded || pending || now() - at < every) return;
    pending = true;
    at = now();
    return Promise.resolve()
      .then(load)
      .then((days) => folder.seed(days), () => {})
      .finally(() => (pending = false));
  };
}

// Merge bars into a larger timeframe. Bars must be sorted ascending.
export function resample(bars, tf) {
  const out = [];
  let cur = null;
  for (const b of bars) {
    const start = bucketStart(b.time, tf);
    if (!cur || cur.time !== start) {
      cur = {
        time: start,
        open: b.open,
        high: b.high,
        low: b.low,
        close: b.close,
        volume: b.volume || 0,
      };
      out.push(cur);
    } else {
      cur.high = Math.max(cur.high, b.high);
      cur.low = Math.min(cur.low, b.low);
      cur.close = b.close;
      cur.volume += b.volume || 0;
    }
  }
  return out;
}

// How many seconds past the end of its interval a bar that resample makes of bars, of the interval base, may have
// prices from. Bars that open on the hour fit a larger bucket; a US stock's 1h bars open at half past, so the 4h
// bar of 12:00 UTC has the one of 15:30 and its prices up to 16:30: 1800. The newest bar isn't asked when none before
// it opens as far into base: a source may stamp it at its last trade, 15:42. base is an interval or seconds.
export function lateness(bars, base, tf) {
  const sec = typeof base === "number" ? base : parseTf(base).seconds;
  if (sec >= 86400 || sec >= parseTf(tf).seconds) return 0;
  let late = 0;
  const last = bars.at(-1);
  const odd =
    bars.length > 1 &&
    !bars.some((b) => b !== last && b.time % sec === last.time % sec);
  for (const b of odd ? bars.slice(0, -1) : bars) {
    // The last moment of the bar is in the next bucket when the bar goes past the end of its own.
    const next = bucketStart(b.time + sec - 1, tf);
    if (next > bucketStart(b.time, tf)) late = Math.max(late, b.time + sec - next);
  }
  return late;
}

// The last limit bars of tf out of a source's bars of the interval base, with how late they are as `late`.
export function barsFor(bars, base, tf, limit) {
  const out = (base === tf ? bars : resample(bars, tf)).slice(-limit);
  out.late = lateness(bars, base, tf);
  return out;
}

// Pick the largest native timeframe that divides the requested one.
export function nativeBase(tf, natives) {
  const want = parseTf(tf);
  if (natives.includes(tf)) return tf;
  const candidates = natives
    .map((n) => ({ tf: n, ...parseTf(n) }))
    .filter((c) => {
      if (want.unit === "M")
        return c.unit === "M" ? want.n % c.n === 0 : c.seconds <= 86400;
      if (want.unit === "W")
        return c.unit === "W"
          ? want.n % c.n === 0
          : c.seconds <= 86400 && 86400 % c.seconds === 0;
      return (
        c.unit !== "M" &&
        c.unit !== "W" &&
        c.seconds <= want.seconds &&
        want.seconds % c.seconds === 0
      );
    })
    .sort((a, b) => b.seconds - a.seconds);
  return candidates[0]?.tf || null;
}

export function heikinAshi(bars) {
  const out = [];
  bars.forEach((b, i) => {
    const close = (b.open + b.high + b.low + b.close) / 4;
    const open =
      i === 0
        ? (b.open + b.close) / 2
        : (out[i - 1].open + out[i - 1].close) / 2;
    out.push({
      time: b.time,
      open,
      close,
      high: Math.max(b.high, open, close),
      low: Math.min(b.low, open, close),
      volume: b.volume,
    });
  });
  return out;
}

// Renko from closes. boxSize 0 = ATR(14) of the last bar. Bricks get unique, increasing times.
export function renko(bars, boxSize = 0) {
  if (bars.length < 2) return [];
  let box = boxSize;
  if (!box) {
    let s = 0;
    const n = Math.min(14, bars.length - 1);
    for (let i = bars.length - n; i < bars.length; i++) {
      const p = bars[i - 1],
        b = bars[i];
      s += Math.max(
        b.high - b.low,
        Math.abs(b.high - p.close),
        Math.abs(b.low - p.close),
      );
    }
    box = s / n || bars.at(-1).close * 0.01;
  }
  const out = [];
  let base = bars[0].close,
    lastTime = -Infinity;
  const push = (t, open, close) => {
    const time = Math.max(t, lastTime + 1);
    lastTime = time;
    out.push({
      time,
      open,
      close,
      high: Math.max(open, close),
      low: Math.min(open, close),
    });
  };
  let dir = 0;
  for (const b of bars) {
    while (true) {
      if (b.close >= base + box * (dir === -1 ? 2 : 1)) {
        const open = dir === -1 ? base + box : base;
        push(b.time, open, open + box);
        base = open + box;
        dir = 1;
      } else if (b.close <= base - box * (dir === 1 ? 2 : 1)) {
        const open = dir === 1 ? base - box : base;
        push(b.time, open, open - box);
        base = open - box;
        dir = -1;
      } else break;
    }
  }
  return out.map((b) => ({ ...b, box }));
}

// Three-line break.
export function lineBreak(bars, lines = 3) {
  const out = [];
  let lastTime = -Infinity;
  for (const b of bars) {
    if (!out.length) {
      out.push({
        time: b.time,
        open: b.open,
        close: b.close,
        high: Math.max(b.open, b.close),
        low: Math.min(b.open, b.close),
      });
      lastTime = b.time;
      continue;
    }
    const recent = out.slice(-lines);
    const hi = Math.max(...recent.map((x) => x.high)),
      lo = Math.min(...recent.map((x) => x.low));
    const last = out.at(-1),
      up = last.close > last.open;
    let brick = null;
    if (b.close > (up ? last.close : hi))
      brick = { open: up ? last.close : last.open, close: b.close };
    else if (b.close < (up ? lo : last.close))
      brick = { open: up ? last.open : last.close, close: b.close };
    if (brick) {
      const time = Math.max(b.time, lastTime + 1);
      lastTime = time;
      out.push({
        time,
        ...brick,
        high: Math.max(brick.open, brick.close),
        low: Math.min(brick.open, brick.close),
      });
    }
  }
  return out;
}

// Chart data as CSV. With no options it writes the original layout: time, iso, open, high, low,
// close, volume, then the indicator columns. opts sets the layout:
//   time: "unix+iso" | "unix" | "unixms" | "iso" | "custom" (uses pattern)
//   pattern: tokens YYYY YY MM DD HH mm ss, e.g. "DD/MM/YYYY HH:mm" or "YYYY.MM.DD,HH:mm"
//            (a separator inside the pattern splits it into date and time columns)
//   utc: false formats custom times in this computer's time zone (default true)
//   delimiter: "," ";" "\t" "|"     decimals: round prices and indicators (default as is)
//   decimalComma: write 1234,5 instead of 1234.5     header: false drops the header row
//   columns: which of open, high, low, close, volume and the indicator keys to write (default all)
export function toCsv(bars, extraCols = {}, opts = {}) {
  const {
    time = "unix+iso",
    pattern = "YYYY-MM-DD HH:mm:ss",
    utc = true,
    delimiter = ",",
    decimals = null,
    decimalComma = false,
    header = true,
  } = opts;
  const base = ["open", "high", "low", "close", "volume"];
  const want = opts.columns ? new Set(opts.columns) : null;
  const cols = [...base, ...Object.keys(extraCols)].filter((k) => !want || want.has(k));
  const pad = (n, w = 2) => String(n).padStart(w, "0");
  const fmtTime = (t) => {
    const d = new Date(t * 1000);
    const g = (u, l) => (utc ? d[`getUTC${u}`]() : d[`get${l || u}`]());
    const parts = {
      YYYY: g("FullYear"),
      YY: pad(g("FullYear") % 100),
      MM: pad(g("Month") + 1),
      DD: pad(g("Date")),
      HH: pad(g("Hours")),
      mm: pad(g("Minutes")),
      ss: pad(g("Seconds")),
    };
    return pattern.replace(/YYYY|YY|MM|DD|HH|mm|ss/g, (k) => parts[k]);
  };
  const timeHead = {
    "unix+iso": ["time", "iso"],
    unix: ["time"],
    unixms: ["time"],
    iso: ["time"],
    custom: pattern.split(delimiter).length === 2 ? ["date", "time"] : ["time"],
  }[time] || ["time", "iso"];
  const timeCells = (t) =>
    time === "unix" ? [t]
    : time === "unixms" ? [t * 1000]
    : time === "iso" ? [new Date(t * 1000).toISOString()]
    : time === "custom" ? [fmtTime(t)]
    : [t, new Date(t * 1000).toISOString()];
  const num = (v) => {
    if (typeof v !== "number" || Number.isNaN(v)) return "";
    const s = decimals == null ? String(v) : v.toFixed(decimals);
    return decimalComma ? s.replace(".", ",") : s;
  };
  const value = (b, i, k) => (base.includes(k) ? b[k] : extraCols[k][i]);
  const rows = bars.map((b, i) =>
    [...timeCells(b.time), ...cols.map((k) => num(value(b, i, k)))].join(delimiter),
  );
  return (header ? [[...timeHead, ...cols].join(delimiter)] : []).concat(rows).join("\n");
}

// Average true range of the last 14 bars, the default box/range size for the price-only charts.
function recentAtr(bars, n = 14) {
  const k = Math.min(n, bars.length - 1);
  if (k < 1) return bars[0] ? bars[0].close * 0.01 : 1;
  let s = 0;
  for (let i = bars.length - k; i < bars.length; i++) {
    const p = bars[i - 1], b = bars[i];
    s += Math.max(b.high - b.low, Math.abs(b.high - p.close), Math.abs(b.low - p.close));
  }
  return s / k || bars.at(-1).close * 0.01;
}

const uniqueTimes = () => {
  let last = -Infinity;
  return (t) => (last = Math.max(t, last + 1));
};

// Range bars: a new bar starts each time price has covered `range` (default: ATR 14). Each source
// bar is walked open -> low -> high -> close (or open -> high -> low -> close on down bars).
export function rangeBars(bars, range = 0) {
  if (!bars.length) return [];
  const R = range || recentAtr(bars);
  const out = [], stamp = uniqueTimes();
  let cur = null;
  const emit = () => out.push({ ...cur, time: stamp(cur.time) });
  const feed = (price, time) => {
    if (!cur) { cur = { time, open: price, high: price, low: price, close: price, volume: 0 }; return; }
    for (;;) {
      if (price > cur.high && price - cur.low >= R) {
        const top = cur.low + R;
        Object.assign(cur, { high: top, close: top }); emit();
        cur = { time, open: top, high: top, low: top, close: top, volume: 0 };
      } else if (price < cur.low && cur.high - price >= R) {
        const bot = cur.high - R;
        Object.assign(cur, { low: bot, close: bot }); emit();
        cur = { time, open: bot, high: bot, low: bot, close: bot, volume: 0 };
      } else {
        cur.high = Math.max(cur.high, price); cur.low = Math.min(cur.low, price); cur.close = price;
        return;
      }
    }
  };
  for (const b of bars) {
    const path = b.close >= b.open ? [b.open, b.low, b.high, b.close] : [b.open, b.high, b.low, b.close];
    for (const p of path) feed(p, b.time);
    cur.volume += b.volume || 0;
  }
  emit();
  return out.map((b) => ({ ...b, range: R }));
}

// Kagi: turning points of the close, reversing after `reversal` (default ATR 14). Yang (green)
// once the line breaks the previous high, yin (red) once it breaks the previous low.
export function kagi(bars, reversal = 0) {
  if (bars.length < 2) return [];
  const R = reversal || recentAtr(bars);
  const stamp = uniqueTimes();
  const pts = [];
  let dir = 0, extreme = bars[0].close, extremeTime = bars[0].time, yang = true;
  let lastHigh = Infinity, lastLow = -Infinity;
  const push = (time, v) => pts.push({ time: stamp(time), value: v, yang });
  push(bars[0].time, bars[0].close);
  for (const b of bars.slice(1)) {
    const c = b.close;
    if (dir >= 0 && c > extreme) { extreme = c; extremeTime = b.time; if (dir === 0) dir = 1; if (c > lastHigh) yang = true; continue; }
    if (dir <= 0 && c < extreme) { extreme = c; extremeTime = b.time; if (dir === 0) dir = -1; if (c < lastLow) yang = false; continue; }
    if (dir === 1 && extreme - c >= R) { push(extremeTime, extreme); lastHigh = extreme; dir = -1; extreme = c; extremeTime = b.time; if (c < lastLow) yang = false; }
    else if (dir === -1 && c - extreme >= R) { push(extremeTime, extreme); lastLow = extreme; dir = 1; extreme = c; extremeTime = b.time; if (c > lastHigh) yang = true; }
  }
  push(extremeTime, extreme);
  return pts.map((p) => ({ time: p.time, open: p.value, high: p.value, low: p.value, close: p.value, color: p.yang ? '#089981' : '#f23645', reversal: R }));
}

// Point & figure from closes: X columns up, O columns down, a box of `box` (default ATR 14) and a
// `reversal`-box turn. Each column comes back as one candle spanning the column.
export function pointFigure(bars, box = 0, reversal = 3) {
  if (bars.length < 2) return [];
  const B = box || recentAtr(bars);
  const stamp = uniqueTimes();
  const fl = (v) => Math.floor(v / B + 1e-9) * B, ce = (v) => Math.ceil(v / B - 1e-9) * B;
  const cols = [];
  const base = fl(bars[0].close);
  let col = null;
  for (const b of bars) {
    const c = b.close;
    if (!col) {
      if (c >= base + B) col = { dir: 1, lo: base, hi: fl(c), time: b.time };
      else if (c <= base - B) col = { dir: -1, hi: base, lo: ce(c), time: b.time };
      continue;
    }
    if (col.dir === 1) {
      if (c >= col.hi + B) col.hi = fl(c);
      else if (c <= col.hi - reversal * B) { cols.push(col); col = { dir: -1, hi: col.hi - B, lo: ce(c), time: b.time }; }
    } else if (c <= col.lo - B) col.lo = ce(c);
    else if (c >= col.lo + reversal * B) { cols.push(col); col = { dir: 1, lo: col.lo + B, hi: fl(c), time: b.time }; }
  }
  if (col) cols.push(col);
  return cols.map((k) => ({
    time: stamp(k.time), open: k.dir === 1 ? k.lo : k.hi, close: k.dir === 1 ? k.hi : k.lo, high: k.hi, low: k.lo,
    boxes: Math.round((k.hi - k.lo) / B) + 1, box: B, dir: k.dir,
  }));
}

// When the bar that opens at t ends: its interval later, a month by the calendar, and a bar of several days at
// the new year when that is sooner (the server counts them from 1 January, as TradingView does).
export function barEnd(t, tf) {
  const { n, unit, seconds } = parseTf(tf);
  if (unit === "D" && n > 1) return Math.min(t + seconds, Date.UTC(new Date(t * 1000).getUTCFullYear() + 1, 0, 1) / 1000);
  if (unit !== "M") return t + seconds;
  const d = new Date(t * 1000);
  d.setUTCMonth(d.getUTCMonth() + n);
  return d.getTime() / 1000;
}

// Values computed on higher-timeframe bars hb put on the chart's bars cb, as TradingView's "Wait for timeframe
// closes" says (support/solutions/43000591555). A higher bar's value arrives on the chart bar that closes it, and
// no bar before that one ever has it. The last of hb has closed only when it ended by asOf (UTC seconds), the
// moment hb is from; every other one has, as another follows it.
// With wait a value is on that bar alone, and `through` marks the bars a line goes through to the next one.
// Without it the bars up to the next one have it too, and the newest chart bar has the value that is still forming.
// late is how many seconds past the end of their interval the higher bars may have prices from (lateness), and
// chartLate the chart's: a bar closes when the last of its prices is in.
// closes, when there is one, has when each of hb's last sessions closes, 0 where that isn't known (/api/candles with
// days=1): a stock's daily bar ends then, not at midnight UTC.
// `known` has the last value there was on each bar, which an indicator built on this one reads.
// This is internal/desktop/indicators' MapToChart, and the two are tested on the same numbers.
export function mapToChart(res, hb, htf, cb, ctf, { wait = true, asOf, late = 0, chartLate = 0, closes = null } = {}) {
  const slack = parseTf(htf).seconds >= 86400 ? 3600 : 0; // the day the clocks go back has 25 hours
  const end = (j) => {
    if (closes?.[j]) return closes[j];
    const e = barEnd(hb[j].time, htf),
      next = hb[j + 1]?.time;
    return (next <= e + slack ? next : e) + late; // a longer gap is a night, a weekend or a holiday
  };
  let closed = hb.length;
  if (closed && end(closed - 1) > asOf) closed--;
  const n = cb.length,
    arrives = new Array(n).fill(-1), // the higher bar whose value arrives on each chart bar
    on = new Array(n).fill(-1); // and on those its close falls on
  for (let j = 0, next = 0; j < closed; j++) {
    const e = end(j);
    while (next < n && cb[next].time + chartLate < e) next++;
    const i = next - 1;
    if (i >= 0 && cb[i].time >= hb[j].time) arrives[i] = on[i] = j;
    else if (next < n) {
      arrives[next] = j; // no chart bar inside it
      if (i >= 0) on[next] = j;
    }
  }
  let last = -1;
  const known = arrives.map((j) => (last = j >= 0 ? j : last));
  const spread = (idx, breaks) => {
    const out = {};
    for (const [k, v] of Object.entries(res)) {
      if (k === "markers") continue;
      const at = k === "breaks" ? breaks : idx;
      out[k] =
        Array.isArray(v) && v.length >= hb.length
          ? at.map((x) => (x >= 0 ? v[x] : k === "breaks" ? false : NaN))
          : v;
    }
    return out;
  };
  if (wait)
    return {
      ...spread(on, on),
      through: on.map((j) => j < 0),
      known: spread(known, arrives),
    };
  if (n && closed < hb.length && hb[closed].time < barEnd(cb[n - 1].time, ctf))
    known[n - 1] = arrives[n - 1] = closed;
  return spread(known, arrives);
}

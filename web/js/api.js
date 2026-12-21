// Thin wrapper over the local server. Writes carry the x-qt header the server requires, and the
// `headers` they are given besides. With a timeout (ms) a request that has no answer by then fails. The
// error of a refused request has the response's `status`, and `staleLayout` when the server said so
// (PATCH /api/state, for charts that can't be put in a layout), and `paper` when it refused the page's copy
// of the paper account, which only the server writes.
async function req(method, url, body, { timeout, ...init } = {}) {
  if (timeout) {
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(new Error("the server doesn't answer")), timeout);
    try {
      return await req(method, url, body, { ...init, signal: ctl.signal });
    } finally {
      clearTimeout(timer);
    }
  }
  const { headers, ...rest } = init;
  const res = await fetch(url, {
    ...rest,
    method,
    headers: {
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
      "x-qt": "1",
      ...headers,
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let data;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = text;
  }
  // A browser on another machine whose pairing was revoked: the pairing page, and back here after.
  if (res.status === 401 && globalThis.location)
    location.assign("/pair?next=" + encodeURIComponent(location.pathname + location.search));
  if (!res.ok)
    throw Object.assign(new Error(data?.error || data || `HTTP ${res.status}`), {
      status: res.status,
      staleLayout: data?.staleLayout === true,
      paper: data?.paper === true,
    });
  return data;
}

export const api = {
  get: (u, init) => req("GET", u, undefined, init),
  post: (u, b) => req("POST", u, b ?? {}),
  put: (u, b) => req("PUT", u, b ?? {}),
  patch: (u, b, init) => req("PATCH", u, b ?? {}, init),
  del: (u) => req("DELETE", u),
  // days=1 is for the exchange's trading days, which VWAP, pivots and the rest begin anew with (barDays).
  candles: (symbol, tf, limit = 3000) =>
    req(
      "GET",
      `/api/candles?symbol=${encodeURIComponent(symbol)}&tf=${encodeURIComponent(tf)}&limit=${limit}&days=1`,
    ),
  quotes: (symbols) =>
    req("GET", `/api/quotes?symbols=${encodeURIComponent(symbols.join(","))}`),
  search: (q) => req("GET", `/api/search?q=${encodeURIComponent(q)}`),
};

export function download(name, content, type = "text/csv") {
  const blob =
    content instanceof Blob ? content : new Blob([content], { type });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = name;
  document.body.appendChild(a);
  a.click();
  setTimeout(() => {
    URL.revokeObjectURL(a.href);
    a.remove();
  }, 1000);
}

// CURRENCIES are those of a forex pair, as internal/series/decimals.go has them.
const CURRENCIES = new Set("USD EUR GBP JPY CHF AUD NZD CAD SEK NOK DKK PLN CZK HUF TRY ZAR MXN SGD HKD CNH CNY INR KRW BRL ILS THB".split(" "));

// fxDecimals is how many decimals a forex pair's price has on tradingview.com: 5, or 3 against the yen
// (series.MarketDecimals). null for any other symbol.
export function fxDecimals(symbol) {
  const pair = typeof symbol === "string" && symbol.startsWith("FX:") ? symbol.slice(3) : "";
  if (pair.length !== 6 || !CURRENCIES.has(pair.slice(0, 3)) || !CURRENCIES.has(pair.slice(3))) return null;
  return pair.endsWith("JPY") ? 3 : 5;
}

// fmtPrice writes a price; with its symbol, a forex pair's has its market's decimals.
export function fmtPrice(v, symbol) {
  if (v == null || !Number.isFinite(v)) return "—";
  const fx = fxDecimals(symbol);
  if (fx != null) return v.toLocaleString(undefined, { minimumFractionDigits: fx, maximumFractionDigits: fx });
  const a = Math.abs(v);
  if (a >= 1e6) return fmtNum(v);
  const d = a >= 1000 ? 2 : a >= 1 ? (a >= 100 ? 2 : 4) : a >= 0.01 ? 6 : 8;
  return v.toLocaleString(undefined, {
    minimumFractionDigits: Math.min(d, 2),
    maximumFractionDigits: d,
  });
}

export function fmtNum(v, d = 2) {
  if (v == null || !Number.isFinite(v)) return "—";
  const a = Math.abs(v);
  if (a >= 1e12) return `${(v / 1e12).toFixed(2)}T`;
  if (a >= 1e9) return `${(v / 1e9).toFixed(2)}B`;
  if (a >= 1e6) return `${(v / 1e6).toFixed(2)}M`;
  if (a >= 1e4) return `${(v / 1e3).toFixed(1)}K`;
  return v.toFixed(d);
}

export const fmtPct = (v) =>
  v == null || !Number.isFinite(v)
    ? "—"
    : `${v >= 0 ? "+" : ""}${v.toFixed(2)}%`;
export const esc = (s) =>
  String(s ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
// "BINANCE:BTCUSDT" -> "BTCUSDT"; a spread "SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT" -> "BTCUSDT/ETHUSDT".
export const ticker = (id) => {
  const s = String(id || "");
  if (s.startsWith("SPREAD:")) return s.slice(7).split(" ").map((x) => (x.includes(":") ? x.split(":").pop() : x)).join("");
  return s.split(":").pop();
};
export const exchange = (id) => String(id || "").split(":")[0];

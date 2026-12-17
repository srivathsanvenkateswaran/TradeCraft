// Paper trading: keeps a position's stop loss and take profit orders the same size as the position.
// Scale out of part of a position and its stop and target shrink to what's left; close it and they go.

const isExit = (o) => o.bracket || o.note === "stop loss" || o.note === "take profit";

export function syncBrackets(acct, sym) {
  const working = new Set(acct.orders.map((o) => o?.id));
  const exits = knownOrders(acct).filter(
    (o) => o.symbol === sym && isExit(o) && !(o.parent && working.has(o.parent)),
  );
  if (!exits.length) return;
  const pos = acct.positions[sym]?.qty || 0;
  const held = Math.abs(pos);
  const closesPos = (o) => held > 0 && (o.side === "sell") === pos > 0;
  dropOrders(acct, (o) => exits.includes(o) && !closesPos(o));
  for (const type of ["stop", "limit"]) {
    const group = exits.filter((o) => o.type === type && closesPos(o));
    const total = group.reduce((a, o) => a + o.qty, 0);
    if (total > held) for (const o of group) o.qty *= held / total;
  }
}

const SIDES = ["buy", "sell"], TYPES = ["limit", "stop"];

// known reports whether this page can fill o. An order with another side or type is from a later version, or
// not from a page at all: it is left in the account, and neither drawn nor filled.
const known = (o) => SIDES.includes(o?.side) && TYPES.includes(o.type);

export const knownOrders = (acct) => acct.orders.filter(known);

// dropOrders takes the known orders that gone picks out of acct.
export function dropOrders(acct, gone) {
  acct.orders = acct.orders.filter((o) => !known(o) || !gone(o));
}

// ---------- terms: internal/paper/money.go's TermsOf, kept the same ----------

const CRYPTO = ["BINANCE", "COINBASE", "KRAKEN", "BYBIT", "BLOFIN"];
const CRYPTO_QUOTES = ["FDUSD", "USDT", "USDC", "BUSD", "TUSD", "USDE", "DAI", "USD", "EUR", "GBP", "TRY", "BRL", "JPY", "AUD", "BTC", "ETH", "BNB"];
const FUTURES = ["CME", "CME_MINI", "CBOT", "CBOT_MINI", "NYMEX", "COMEX"];
// A futures contract's multiplier by root: what a move of 1 in its price is worth for one contract.
const POINT_VALUES = {
  ES: 50, MES: 5, NQ: 20, MNQ: 2, YM: 5, MYM: 0.5, RTY: 50, M2K: 5,
  CL: 1000, MCL: 100, QM: 500, NG: 10000, QG: 2500, RB: 42000, HO: 42000,
  GC: 100, MGC: 10, SI: 5000, SIL: 1000, HG: 25000, PL: 50, PA: 100,
  ZB: 1000, ZN: 1000, ZF: 1000, ZT: 2000, UB: 1000,
  ZC: 50, ZS: 50, ZW: 50, ZL: 600, ZM: 100, LE: 400, HE: 400, GF: 500,
  "6E": 125000, "6J": 12500000, "6B": 62500, "6A": 100000, "6C": 100000, "6S": 125000,
  BTC: 5, MBT: 0.1, ETH: 50, MET: 0.1,
};
const YAHOO_SUFFIXES = {
  ".L": "GBX", ".DE": "EUR", ".F": "EUR", ".PA": "EUR", ".AS": "EUR", ".MI": "EUR", ".MC": "EUR", ".BR": "EUR",
  ".LS": "EUR", ".VI": "EUR", ".HE": "EUR", ".IR": "EUR", ".SW": "CHF", ".T": "JPY", ".HK": "HKD", ".TO": "CAD",
  ".V": "CAD", ".AX": "AUD", ".NZ": "NZD", ".KS": "KRW", ".KQ": "KRW", ".SS": "CNY", ".SZ": "CNY", ".SI": "SGD",
  ".NS": "INR", ".BO": "INR", ".ST": "SEK", ".OL": "NOK", ".CO": "DKK", ".SA": "BRL", ".MX": "MXN", ".JO": "ZAC",
  ".TW": "TWD",
};
const forex = (pair) => ({ currency: pair.length === 6 ? pair.slice(3) : "?", leverage: 20, pointValue: 0 });
const futures = (ticker) => {
  const root = ticker.endsWith("=F") ? ticker.slice(0, -2) : ticker.replace(/!$/, "").replace(/\d+$/, "");
  return { currency: "USD", leverage: 10, pointValue: POINT_VALUES[root] ?? -1 };
};

// termsOf is how a symbol trades on TradingView's paper account: the currency its prices are in ("?" when
// its id doesn't say), its market's leverage, and its point value (0 is 1; -1 a contract whose multiplier
// isn't known, which isn't traded).
export function termsOf(symbol) {
  const i = symbol.indexOf(":");
  if (i < 0) return { currency: "?", leverage: 1, pointValue: 0 };
  const ex = symbol.slice(0, i), t = symbol.slice(i + 1).toUpperCase();
  if (CRYPTO.includes(ex)) {
    let s = t.replace(/\.P$/, "").replace(/[-/]/g, "");
    if (ex === "KRAKEN") s = s.replace("XBT", "BTC");
    const q = CRYPTO_QUOTES.find((q) => s.length > q.length && s.endsWith(q));
    return { currency: q || "?", leverage: 2, pointValue: 0 };
  }
  if (["FX", "OANDA", "FX_IDC", "FXCM"].includes(ex)) return forex(t.replace(/_/g, ""));
  if (ex === "YAHOO" && t.endsWith("=X")) {
    const p = t.slice(0, -2);
    return forex(p.length === 3 ? "USD" + p : p);
  }
  if (["US", "NASDAQ", "NYSE", "AMEX", "ARCA", "BATS", "OTC"].includes(ex)) return { currency: "USD", leverage: 1, pointValue: 0 };
  if (FUTURES.includes(ex)) return futures(t);
  if (ex === "NSE" || ex === "BSE") return { currency: "INR", leverage: 1, pointValue: 0 };
  if (ex === "DERIV") return { currency: "USD", leverage: 1, pointValue: 0 };
  if (ex === "YAHOO" && !t.startsWith("^")) {
    const d = t.lastIndexOf(".");
    if (d > 0) return { currency: YAHOO_SUFFIXES[t.slice(d)] || "?", leverage: 1, pointValue: 0 };
    if (t.endsWith("=F")) return futures(t);
    return { currency: "USD", leverage: 1, pointValue: 0 };
  }
  return { currency: "?", leverage: 1, pointValue: 0 };
}

// pointValue is a position's or terms' multiplier: 1 where it has none.
export const pointValue = (x) => (x?.pointValue > 0 ? x.pointValue : 1);

// toBalance is an account written before balances, which kept cash (the balance less what its positions
// cost at 1:1), with its balance: that cash with the costs given back. acct itself is left as it is; an
// account with a balance is returned as it is.
export function toBalance(acct) {
  if (!acct || acct.balance !== undefined || typeof acct.cash !== "number") return acct;
  const { cash, ...rest } = acct;
  return { ...rest, balance: cash + Object.values(acct.positions || {}).reduce((a, p) => a + p.qty * p.avg, 0) };
}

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

// addsToOld is whether an order on side would add to acct's position in sym that was opened before point
// values counted (its point value isn't its contract's): such a position can be closed or reversed, not
// added to, as internal/paper refuses it.
export function addsToOld(acct, sym, side) {
  const pos = acct.positions[sym];
  return !!pos && pos.qty !== 0 && (pos.qty > 0) === (side === "buy") && pointValue(pos) !== pointValue(termsOf(sym));
}

// applyFill is a replay fill of qty of sym on side at px in acct, as internal/paper's fill counts it: the
// position, and the balance moved by what is realized less the fee. An open position keeps the point value
// it was opened with and a new one has its contract's; a fill that crosses the position closes it at its
// own and opens the rest at today's, and its fee is the two parts'. It returns the history entry's fee,
// realized P&L less the fee, and the point value of what it leaves open.
export function applyFill(acct, sym, side, qty, px) {
  const signed = side === "buy" ? qty : -qty;
  const pos = acct.positions[sym] || { qty: 0, avg: 0 };
  const today = pointValue(termsOf(sym));
  const held = pos.qty !== 0 ? pointValue(pos) : today;
  let realized = 0, closeQty = 0;
  if (pos.qty !== 0 && Math.sign(pos.qty) !== Math.sign(signed)) {
    const closing = Math.sign(signed) * Math.min(Math.abs(signed), Math.abs(pos.qty));
    realized = -closing * (px - pos.avg) * held;
    closeQty = Math.abs(closing);
  }
  const openQty = pos.qty !== 0 && closeQty > 0 ? qty - closeQty : 0;
  const fee = (Math.abs((qty - openQty) * px * held) + Math.abs(openQty * px * today)) * ((acct.feePct || 0) / 100);
  const nq = pos.qty + signed;
  const opened = (avg) => (today !== 1 ? { qty: nq, avg, pointValue: today } : { qty: nq, avg });
  const kept = (avg) => (pos.pointValue ? { qty: nq, avg, pointValue: pos.pointValue } : { qty: nq, avg });
  if (Math.abs(nq) <= 1e-12 * Math.max(Math.abs(pos.qty), Math.abs(signed))) delete acct.positions[sym];
  else if (pos.qty === 0 || Math.sign(nq) !== Math.sign(pos.qty)) acct.positions[sym] = opened(px);
  else if (Math.sign(signed) === Math.sign(pos.qty)) acct.positions[sym] = kept((pos.qty * pos.avg + signed * px) / nq);
  else acct.positions[sym] = kept(pos.avg);
  acct.balance += realized - fee;
  return { fee, realized: realized - fee, pointValue: pos.qty === 0 || openQty > 0 ? today : held };
}

// cancelIfAddsToOld cancels the working order o of acct, reached at time at (Unix ms) by price px, when its
// fill would add to a position opened before point values counted, as internal/paper does: the order and
// the brackets that wait for it go, and the history says why. It says whether it did.
export function cancelIfAddsToOld(acct, o, at, px) {
  if (o.bracket || !addsToOld(acct, o.symbol, o.side)) return false;
  dropOrders(acct, (x) => x === o || x.parent === o.id);
  acct.history.unshift({ time: at, symbol: o.symbol, side: o.side, qty: o.qty, price: px, fee: 0, realized: 0, cancelled: true,
    note: `${o.side} ${o.type} cancelled: it can't add to a position opened before leverage and point values applied: close it first` });
  acct.history = acct.history.slice(0, 500);
  return true;
}

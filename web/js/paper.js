// Paper trading: keeps a position's stop loss and take profit orders the same size as the position.
// Scale out of part of a position and its stop and target shrink to what's left; close it and they go.

import { fxDecimals } from "./api.js";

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
  // A futures contract on an exchange the table doesn't cover (CBOE:VX1!, EUREX:FDAX1!): unknown, not traded.
  if (t.endsWith("!") || t.endsWith("=F")) return { currency: "?", leverage: 10, pointValue: -1 };
  return { currency: "?", leverage: 1, pointValue: 0 };
}

// NON_TRADABLE is what TradingView's paper account says of a symbol it doesn't trade; tradable is
// internal/paper's Tradable: NSE's symbols have delayed data only there, and Yahoo's .NS tickers are the same
// shares. Only the live account refuses them: Replay Trading works on any symbol.
export const NON_TRADABLE = "Non-tradable symbol";
export function tradable(symbol) {
  const i = symbol.indexOf(":");
  const ex = i < 0 ? symbol : symbol.slice(0, i), t = i < 0 ? "" : symbol.slice(i + 1).toUpperCase();
  return ex !== "NSE" && !(ex.toUpperCase() === "YAHOO" && t.endsWith(".NS"));
}

// refusesOpening is internal/paper's refuseOpening: the refusal ("Non-tradable symbol: NSE:RELIANCE") of an
// order on side of qty that would open or add to a position in a symbol the live account doesn't trade, or "".
// An order that only closes what is held goes through, past it by no more than rounding.
export function refusesOpening(acct, sym, side, qty) {
  if (tradable(sym)) return "";
  const pos = acct?.positions?.[sym]?.qty || 0;
  const opening = pos === 0 || pos > 0 === (side === "buy") ? qty : Math.max(0, qty - Math.abs(pos));
  return opening > 1e-9 * Math.abs(pos) ? `${NON_TRADABLE}: ${sym}` : "";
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
// realized P&L less the fee, the point value of what it leaves open, how much of the fill closed the
// position there was, that position's average price, and, for a fill that crosses, the closing part's fee.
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
  const pct = (acct.feePct || 0) / 100;
  const closeFee = Math.abs((qty - openQty) * px * held) * pct; // the closing part's, of a fill that crosses
  const fee = closeFee + Math.abs(openQty * px * today) * pct;
  const nq = pos.qty + signed;
  const opened = (avg) => (today !== 1 ? { qty: nq, avg, pointValue: today } : { qty: nq, avg });
  const kept = (avg) => (pos.pointValue ? { qty: nq, avg, pointValue: pos.pointValue } : { qty: nq, avg });
  if (Math.abs(nq) <= 1e-12 * Math.max(Math.abs(pos.qty), Math.abs(signed))) delete acct.positions[sym];
  else if (pos.qty === 0 || Math.sign(nq) !== Math.sign(pos.qty)) acct.positions[sym] = opened(px);
  else if (Math.sign(signed) === Math.sign(pos.qty)) acct.positions[sym] = kept((pos.qty * pos.avg + signed * px) / nq);
  else acct.positions[sym] = kept(pos.avg);
  acct.balance += realized - fee;
  // closed and avg are what the history keeps of the position the fill met, as internal/paper's do.
  return { fee, realized: realized - fee, pointValue: pos.qty === 0 || openQty > 0 ? today : held, closed: closeQty, avg: closeQty > 0 ? pos.avg : 0,
    closeFee: openQty > 0 ? closeFee : 0 };
}

// cancelIfAddsToOld cancels the working order o of acct, reached at time at (Unix ms) by price px, when its
// fill would add to a position opened before point values counted, as internal/paper does: the order and
// the brackets that wait for it go, and the history says why. It says whether it did.
export function cancelIfAddsToOld(acct, o, at, px) {
  if (o.bracket || !addsToOld(acct, o.symbol, o.side)) return false;
  dropOrders(acct, (x) => x === o || x.parent === o.id);
  acct.history.unshift({ time: at, symbol: o.symbol, side: o.side, qty: o.qty, price: px, fee: 0, realized: 0, cancelled: true, orderId: o.id,
    note: `${o.side} ${o.type} cancelled: it can't add to a position opened before leverage and point values applied: close it first` });
  acct.history = acct.history.slice(0, 500);
  return true;
}

// ---------- the account's books: internal/paper/ledger.go and Summary, kept the same ----------
// web/test/paper-ledger.test.mjs checks them against internal/paper/testdata/ledger.json, which the engine
// writes: the head's figures, the Balance history with TradingView's sentence and the rate, the Trade
// history, and what an order would take. The page shows these and counts no money of its own.

const UNKNOWN = "?";
const ccyOf = (acct) => acct.currency || "USD";
const sign = (v) => (v > 0 ? 1 : v < 0 ? -1 : 0);
const num6 = (v) => (v || 0).toFixed(6);
// plain is a price or a quantity with no more decimals than it has, and no exponent.
const plain = (v) => {
  const s = String(v);
  return s.includes("e") ? v.toFixed(20).replace(/\.?0+$/, "") : s;
};

// liveTerms is how a symbol trades in the live account, and replayTerms in the replay's, which counts every
// symbol in its own money at 1x and a futures contract at its point value.
export const liveTerms = termsOf;
export const replayTerms = (sym) => ({ currency: "", leverage: 1, pointValue: termsOf(sym).pointValue });

// normal is terms as acct counts them: its own currency is "", and no leverage is 1x.
const normal = (acct, t) => ({
  currency: !t.currency || t.currency === ccyOf(acct) ? "" : t.currency,
  leverage: t.leverage > 0 ? t.leverage : 1,
  pointValue: t.pointValue,
});

// rateOf is what one of currency is worth in acct's: 1 for its own, its last rate for another, 0 for none.
const rateOf = (acct, currency) => {
  if (!currency || currency === ccyOf(acct)) return 1;
  const r = acct.rates?.[currency]?.rate;
  return r > 0 && Number.isFinite(r) ? r : 0;
};

// valueOf is acct's position in sym valued at mark, as internal/paper's ValueOf: a position keeps the terms it
// was opened on.
export function valueOf(acct, sym, mark) {
  const p = acct.positions[sym] || { qty: 0, avg: 0 };
  const t = normal(acct, { currency: p.currency, leverage: p.leverage, pointValue: p.pointValue });
  const pv = pointValue(t);
  const v = { currency: t.currency, leverage: t.leverage, pointValue: pv, pnlQuote: p.qty * (mark - p.avg) * pv, rate: 0, ok: false, pnl: 0, trade: 0, value: 0, margin: 0, pnlPct: 0 };
  const r = rateOf(acct, t.currency);
  if (r && t.currency !== UNKNOWN) {
    v.rate = r;
    v.ok = true;
    v.pnl = v.pnlQuote * r;
    v.trade = Math.abs(p.qty) * p.avg * pv * r;
    v.value = v.trade + v.pnl;
    v.margin = v.value / t.leverage;
  }
  const cost = Math.abs(p.qty) * p.avg * pv;
  if (cost > 0) v.pnlPct = (v.pnlQuote / cost) * 100;
  return v;
}

// summary is acct's head with each position at mark(sym, qty) (its average price where mark has none):
// TradingView's six figures, and what can't be counted in the account's currency for want of a rate.
export function summary(acct, mark) {
  const s = { currency: ccyOf(acct), balance: acct.balance, realized: acct.balance - acct.initial, unrealized: 0, equity: 0, margin: 0, available: 0, buffer: 0, other: {} };
  for (const [c, v] of Object.entries(acct.unconverted || {})) if (v) s.other[c] = (s.other[c] || 0) + v;
  for (const [sym, p] of Object.entries(acct.positions || {})) {
    if (!p.qty) continue;
    let px = mark(sym, p.qty);
    if (!(px > 0)) px = p.avg;
    const v = valueOf(acct, sym, px);
    if (!v.ok) {
      s.other[v.currency] = (s.other[v.currency] || 0) + v.pnlQuote;
      continue;
    }
    s.unrealized += v.pnl;
    s.margin += v.margin;
  }
  s.equity = s.balance + s.unrealized;
  s.available = s.equity - s.margin;
  if (s.equity > 0) s.buffer = Math.max(0, (s.available / s.equity) * 100);
  return s;
}

// moved is what an entry changed the balance by: nothing of a P&L that had no rate to be counted at, and,
// for a conversion, what came into the balance when the rate did.
const moved = (e) => (e.cancelled ? 0 : e.conversion ? e.realized || 0 : e.currency && !e.rate ? 0 - (e.accountFee || 0) : e.realized || 0);

// actionOf is the Balance history's sentence for a fill, TradingView's: "Close long position for symbol
// BINANCE:BTCUSDT at price 45791.05 for 1 units. Position AVG Price was 45810.010000, currency: USDT, rate:
// 0.998840, point value: 1.000000". closed is how much of it closed a position (0: it only opened one, and
// the sentence is for its commission) and avg that position's average price, which an entry written before
// it was kept doesn't have itself.
export function actionOf(e, closed, avg, account) {
  if (e.conversion) return `Conversion of ${num6(e.conversion)} ${e.currency} realized without a rate, rate: ${num6(e.rate)}`;
  const pv = e.pointValue > 0 ? e.pointValue : 1;
  let cur = e.currency || "", rate = `rate: ${num6(e.rate)}`;
  if (cur === "") [cur, rate] = [account, `rate: ${num6(1)}`];
  else if (cur === UNKNOWN) [cur, rate] = ["the symbol's", "no rate"];
  else if (!e.rate) rate = `no rate: kept in ${cur}`;
  const terms = `currency: ${cur}, ${rate}, point value: ${num6(pv)}`;
  if (!(closed > 0))
    return `Commission for: Enter ${e.side === "sell" ? "short" : "long"} position for symbol ${e.symbol} at price ${plain(e.price)} for ${plain(e.qty)} units, ${terms}`;
  // A sell closes a long.
  return `Close ${e.side === "buy" ? "short" : "long"} position for symbol ${e.symbol} at price ${plain(e.price)} for ${plain(closed)} units. Position AVG Price was ${num6(avg)}, ${terms}`;
}

// walk is the history's fills and conversions, oldest first, each fill with the position it met. An entry
// written before closed, avg and closeFee were kept has them from the fills before it (a crossing fill's
// commission is then split by quantity); the history keeps its last entries, so the oldest position can have
// begun before it. closeFee is the part of the fill's commission that is the closing part's. entryFee is the
// part of the commissions that opened the position that falls to the quantity the fill closed, counted in
// the account's currency, and entryFeeQ what was paid while the symbol's currency had no rate, in it.
function walk(acct) {
  const pos = {}, out = [];
  const none = () => ({ qty: 0, avg: 0, at: 0, order: "", fee: 0, feeQ: 0 });
  for (let i = acct.history.length - 1; i >= 0; i--) {
    const e = acct.history[i];
    if (e.conversion) {
      out.push({ e, closed: 0, entryAvg: 0, entryTime: 0, entryOrder: "", closeFee: 0, entryFee: 0, entryFeeQ: 0 });
      continue;
    }
    if (e.cancelled || !(e.qty > 0)) continue;
    const signed = e.side === "sell" ? -e.qty : e.qty;
    let p = pos[e.symbol] || none();
    const w = { e, closed: 0, entryAvg: 0, entryTime: 0, entryOrder: "", closeFee: 0, entryFee: 0, entryFeeQ: 0 };
    const opposite = p.qty !== 0 && sign(p.qty) !== sign(signed);
    if (e.closed > 0) w.closed = e.closed;
    else if (opposite) w.closed = Math.min(e.qty, Math.abs(p.qty));
    else if ((e.avg || 0) !== 0 || (p.qty === 0 && (e.realized || 0) + (e.fee || 0) !== 0)) w.closed = e.qty; // it began before the history does
    const fee = e.fee || 0, rest = e.qty - w.closed;
    let openFee = fee; // of a fill that opens or adds
    if (w.closed > 0) {
      w.closeFee = fee;
      if (rest > 0) w.closeFee = e.closeFee || (fee * w.closed) / e.qty;
      openFee = fee - w.closeFee;
      w.entryAvg = e.avg || 0;
      if (opposite) {
        w.entryTime = p.at;
        w.entryOrder = p.order;
        if (w.entryAvg === 0) w.entryAvg = p.avg;
        const held = Math.abs(p.qty);
        if (held > 0) {
          const part = Math.min(w.closed, held) / held;
          [w.entryFee, w.entryFeeQ] = [p.fee * part, p.feeQ * part];
        }
      }
    }
    // The position after it. What opening costs is in the account's currency, or in the symbol's when the
    // fill had no rate.
    const [openA, openQ] = e.currency && !e.rate ? [0, openFee] : [openFee, 0];
    if (w.closed > 0 && rest > 0) p = { qty: sign(signed) * rest, avg: e.price, at: e.time, order: e.orderId || "", fee: openA, feeQ: openQ }; // it crossed
    else if (w.closed > 0) {
      p = { ...p, qty: p.qty - sign(p.qty) * Math.min(w.closed, Math.abs(p.qty)), fee: p.fee - w.entryFee, feeQ: p.feeQ - w.entryFeeQ };
      if (Math.abs(p.qty) <= 1e-12 * e.qty) p = none();
    } else if (p.qty === 0) p = { qty: signed, avg: e.price, at: e.time, order: e.orderId || "", fee: openA, feeQ: openQ };
    else p = { ...p, avg: (p.qty * p.avg + signed * e.price) / (p.qty + signed), qty: p.qty + signed, fee: p.fee + openA, feeQ: p.feeQ + openQ };
    pos[e.symbol] = p;
    out.push(w);
  }
  return out;
}

// balanceHistory is acct's Balance history, newest first: each fill that moved the balance or closed some of
// a position, and each conversion, with the balance before and after it. An entry from before the balance
// was kept has it from the entries after it, back from today's.
export function balanceHistory(acct) {
  const ws = walk(acct), out = [];
  let after = acct.balance;
  for (let i = ws.length - 1; i >= 0; i--) {
    const w = ws[i];
    if (typeof w.e.balance === "number") after = w.e.balance;
    const m = moved(w.e);
    if (w.closed > 0 || m !== 0)
      out.push({ time: w.e.time, before: after - m, after, realized: m, action: actionOf(w.e, w.closed, w.entryAvg, ccyOf(acct)), symbol: w.e.symbol || "" });
    after -= m;
  }
  return out;
}

// trades is acct's Trade history, newest first: a part of a position from its entry to the fill that closed
// it. value is its trade value at the entry, net what it made (the P&L less the commission of closing it and
// its share of the commissions that opened the position, as TradingView's Net PnL) and ret net as a percent
// of value: in the account's currency when converted, else, for want of a rate, in currency. A trade that
// waited for a rate is counted at it once it came. The nets of an account that holds nothing add up to its
// realized P&L.
export function trades(acct) {
  const out = [];
  for (const w of walk(acct)) {
    const e = w.e;
    if (e.conversion) {
      for (const t of out)
        if (!t.converted && t.currency === e.currency) {
          // Only the symbol-currency part is turned at the rate: own is in the account's currency already.
          [t.value, t.net, t.own, t.converted] = [t.value * e.rate, t.net * e.rate + t.own, 0, true];
          t.ret = t.value > 0 ? (t.net / t.value) * 100 : 0;
        }
      continue;
    }
    if (!(w.closed > 0)) continue;
    const pv = e.pointValue > 0 ? e.pointValue : 1, rate = e.rate > 0 ? e.rate : 1;
    const value = w.closed * w.entryAvg * pv * rate;
    // The fill's realized has all of its commission off it: the part that opened a position on the other
    // side is that position's, and the entry's share comes off this one.
    // own is, of a trade that waits for a rate, the part of its net that is in the account's currency already.
    const converted = !e.currency || e.rate > 0;
    let net = (e.realized || 0) + ((e.fee || 0) - w.closeFee), own = 0;
    if (converted) net -= w.entryFee + w.entryFeeQ * (e.currency ? e.rate : 1);
    else [net, own] = [net - w.entryFeeQ, -w.entryFee];
    out.push({
      symbol: e.symbol, long: e.side === "sell", qty: w.closed, entryTime: w.entryTime, exitTime: e.time,
      entryPrice: w.entryAvg, exitPrice: e.price, entryOrder: w.entryOrder, exitOrder: e.orderId || "",
      value, net, ret: value > 0 ? (net / value) * 100 : 0,
      currency: e.currency || "", converted, own,
    });
  }
  return out.reverse();
}

// activityLog is acct's Activity log, newest first, as internal/paper's ActivityLog: the lines the app's engine
// keeps under "activity" ({ time, text }, TradingView's sentences), and, from before the log was kept or for
// an account that keeps none (this page's replay account), a line for each fill and each order the account
// cancelled, read from the history.
export function activityLog(acct) {
  const kept = acct.activity || [];
  const out = kept.map((l) => ({ time: l.time, text: l.text }));
  const oldest = kept.length ? kept[kept.length - 1].time : 0;
  for (const e of acct.history || []) {
    if (e.conversion || (kept.length && e.time >= oldest)) continue;
    if (e.cancelled && e.orderId) out.push({ time: e.time, text: `Order ${e.orderId} successfully cancelled` });
    else if (!e.cancelled && e.qty > 0)
      out.push({
        time: e.time,
        text: e.orderId
          ? `Order ${e.orderId} for symbol ${e.symbol} has been executed at price ${plain(e.price)} for ${plain(e.qty)} units`
          : `Market order to ${e.side} for symbol ${e.symbol} has been executed at price ${plain(e.price)} for ${plain(e.qty)} units`,
      });
  }
  return out;
}

// analytics is acct's Analytics tab, as internal/paper's Analytics: what the Trade history's round trips add
// up to. Only trades counted in the account's currency are in it; waiting is how many are left out for want
// of a rate. profitFactor is what the winning trades made over what the losing ones lost (hasProfitFactor is
// false while none has lost), expectancy what a trade made on average, averageRR the average win over the
// average loss, and curve the sum after each trade, oldest first: the Cumulative PnL.
export function analytics(acct) {
  const out = { trades: 0, profitable: 0, profitablePct: 0, profitFactor: 0, hasProfitFactor: false, expectancy: 0, averageRR: 0, hasRR: false, net: 0, curve: [], waiting: 0 };
  let won = 0, lost = 0, wins = 0, losses = 0;
  const rows = trades(acct);
  for (let i = rows.length - 1; i >= 0; i--) {
    const t = rows[i];
    if (!t.converted) {
      out.waiting++;
      continue;
    }
    out.trades++;
    out.net += t.net;
    if (t.net > 0) [wins, won] = [wins + 1, won + t.net];
    else if (t.net < 0) [losses, lost] = [losses + 1, lost - t.net];
    out.curve.push({ time: t.exitTime, net: t.net, sum: out.net });
  }
  out.profitable = wins;
  if (out.trades > 0) {
    out.profitablePct = (wins / out.trades) * 100;
    out.expectancy = out.net / out.trades;
  }
  if (lost > 0) {
    [out.profitFactor, out.hasProfitFactor] = [won / lost, true];
    if (wins > 0) [out.averageRR, out.hasRR] = [won / wins / (lost / losses), true];
  }
  return out;
}

// feeParts is a fill's commission: the part in the symbol's currency and the part in the account's.
function feeParts(acct, qty, px) {
  const c = acct.commission;
  if (c) {
    if (c.kind === "percent") return [(Math.abs(qty * px) * c.value) / 100, 0];
    if (c.kind === "fixed") return [0, c.value];
    if (c.kind === "perContract") return [0, Math.abs(qty) * c.value];
    return [0, 0];
  }
  return [Math.abs(qty * px) * ((acct.feePct || 0) / 100), 0];
}

// costOf is what qty of sym at px would take as a new position on today's terms (terms(sym)), beside the
// funds acct has with its positions at mark: the trade value, the margin, the commission, and the margin and
// the commission together, which is what an order is checked against, as a share of the available funds. Without a rate ok is false and the amounts are in the symbol's currency.
export function costOf(acct, sym, qty, px, mark, terms = liveTerms) {
  const t = normal(acct, terms(sym)), pv = pointValue(t);
  const c = { currency: t.currency, rate: 0, leverage: t.leverage, pointValue: pv, value: 0, margin: 0, fee: 0, available: summary(acct, mark).available, share: 0, ok: false };
  let r = rateOf(acct, t.currency);
  if (!r || t.currency === UNKNOWN) r = 1;
  else [c.rate, c.ok] = [r, true];
  if (!(qty > 0) || !(px > 0)) return c;
  const [feeQ, feeA] = feeParts(acct, qty, px * pv);
  c.value = qty * px * pv * r;
  c.margin = c.value / t.leverage;
  c.fee = feeQ * r + feeA;
  if (c.ok && c.available > 0) c.share = (c.margin + c.fee) / c.available;
  return c;
}

// qtyFor is the quantity of sym at px that takes share (0 to 1) of acct's available funds at mark, its margin
// and its commission together; at 1 it is the largest order the account takes. 0 without a rate or a price,
// and when a fixed commission alone is more than the share.
export function qtyFor(acct, sym, px, share, mark, terms = liveTerms) {
  const one = costOf(acct, sym, 1, px, mark, terms);
  if (!one.ok || !(one.margin > 0) || !(one.available > 0) || !(share > 0)) return 0;
  // The commission is so much a unit (a percent of the value, or an amount a contract) and so much an order.
  const unit = costOf(acct, sym, 2, px, mark, terms).fee - one.fee, fixed = one.fee - unit;
  return Math.max(0, (Math.min(share, 1) * one.available - fixed) / (one.margin + unit));
}

// ---------- the lines on the chart: internal/desktop/shell's orderLines, kept the same ----------

// TradingView's own colours for trading (measurements 50.3): a buy and a long are blue and a sell and a short
// red, a take profit green and a stop loss orange. The dashes are on and off, in px.
export const TRADE_COLORS = { buy: "#2962ff", sell: "#f23645", takeProfit: "#089981", stopLoss: "#ff9800" };
export const ORDER_DASH = [8, 3, 1, 3];
export const BRACKET_DASH = [1, 3];

export const POSITION_LINE = "position";
export const orderLineId = (id) => `order:${id}`;

// qtyText is a quantity as a line's box writes it: up to 4 decimals, without trailing zeros.
export const qtyText = (q) => String(Number(Math.abs(q).toFixed(4)));

// moneyText is an amount with its sign and currency, as TradingView's boxes write it: "+79.91 USD".
export function moneyText(v, unit) {
  const r = Math.round(v * 100) / 100;
  const n = Math.abs(r).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  return `${r < 0 ? "−" : "+"}${n}${unit ? ` ${unit}` : ""}`;
}

/**
 * The lines of acct's position and working orders in sym, as TradingView draws them: for each its price,
 * colour and dash, the box's two cells (head, the quantity, and label, the P&L or the order's name), gain
 * (what the label's amount is, for its colour; null for a name), and the buttons beside the box.
 *
 * opts.mark is the price the position is valued at (null for none), opts.rate(currency) the rate from a
 * currency to the account's (1 for its own, 0 for none yet), opts.currency the account's. opts.drag is an
 * order's line that was dragged, { id, price, live, sent }: the line is at that price, with confirm and
 * discard once it was dropped, and its brackets' amounts count from it. opts.reverse is whether a position
 * can be reversed here, and opts.always whether the close, reverse and cancel buttons show always and not
 * only under the pointer (Settings › Trading's Trading controls).
 */
export function tradeLines(acct, sym, { mark = null, rate = () => 1, currency = "USD", drag = null, reverse = false, always = false } = {}) {
  const lines = [];
  const pos = acct.positions?.[sym];
  const terms = termsOf(sym);
  // amount is a P&L of quote, in a symbol's own currency c, in the account's; without a rate it stays in c.
  const amount = (quote, c) => {
    const r = !c || c === "?" ? 1 : rate(c);
    return r ? { v: quote * r, unit: currency } : { v: quote, unit: c };
  };
  if (pos?.qty) {
    const long = pos.qty > 0;
    const l = { id: POSITION_LINE, kind: "position", price: pos.avg, color: long ? TRADE_COLORS.buy : TRADE_COLORS.sell, dash: null,
      head: (long ? "" : "−") + qtyText(pos.qty), label: long ? "Long" : "Short", gain: null, draggable: false, close: false, outline: false,
      buttons: reverse ? ["close", "reverse"] : ["close"], hover: !always };
    if (mark != null && Number.isFinite(mark)) {
      const a = amount(pos.qty * (mark - pos.avg) * pointValue(pos), pos.currency);
      l.label = moneyText(a.v, a.unit);
      l.gain = a.v;
    }
    lines.push(l);
  }
  const orders = knownOrders(acct).filter((o) => o.symbol === sym && o.qty > 0 && Number.isFinite(o.price));
  for (const o of orders) {
    const dragged = drag && drag.id === o.id;
    const l = { id: orderLineId(o.id), order: o.id, kind: "order", price: dragged ? drag.price : o.price,
      color: o.side === "sell" ? TRADE_COLORS.sell : TRADE_COLORS.buy, dash: ORDER_DASH, head: qtyText(o.qty),
      label: `${o.side === "sell" ? "Sell" : "Buy"} ${o.type}`, gain: null, draggable: true, close: true, outline: true, buttons: [], hover: !always };
    if (isExit(o)) {
      const stop = o.note === "stop loss" || (o.note !== "take profit" && o.type === "stop");
      Object.assign(l, { kind: stop ? "stopLoss" : "takeProfit", color: stop ? TRADE_COLORS.stopLoss : TRADE_COLORS.takeProfit,
        dash: BRACKET_DASH, label: stop ? "SL" : "TP", outline: false });
      // What it gains or loses: from its waiting entry's price, or from the position's entry. An entry that
      // was dragged counts from where it is.
      let entry = pos?.avg, signed = pos?.qty ? Math.sign(pos.qty) * o.qty : 0, pv = pointValue(pos), c = pos?.currency;
      const parent = o.parent && orders.find((p) => p.id === o.parent);
      if (parent) {
        entry = drag && drag.id === parent.id ? drag.price : parent.price;
        signed = parent.side === "sell" ? -parent.qty : parent.qty;
        pv = pointValue(terms);
        c = terms.currency;
      }
      if (signed) {
        const a = amount(signed * (l.price - entry) * pv, c);
        l.label = moneyText(a.v, a.unit);
        l.gain = a.v;
      }
    }
    if (dragged && !drag.live && !drag.sent) {
      l.close = false;
      l.buttons = ["confirm", "discard"];
      l.hover = false; // they wait for an answer: always there
    }
    lines.push(l);
  }
  return lines;
}

// exactQty is a quantity with every decimal it has, for a field: qtyText rounds to 4, which can be more
// than is held or leave dust behind.
export const exactQty = (q) => {
  const s = String(Math.abs(q));
  return s.includes("e") ? Math.abs(q).toFixed(12).replace(/\.?0+$/, "") : s;
};

// partialQty is how much of a position of held a Partial close closes: what its field has, which must be
// above 0 and no more than the position. all says that it is the whole position: the quantity held, or held
// as the dialog writes it, rounded.
export function partialQty(text, held) {
  const t = String(text).trim(), q = Number(t);
  const all = q === held || (t !== "" && t === qtyText(held));
  if (t === "" || !(q > 0) || (q > held && !all)) return { qty: 0, all: false, error: `Enter a quantity above 0 and up to ${exactQty(held)}` };
  return { qty: all ? held : q, all, error: "" };
}

// priceDecimals is how many decimals the page's chart of symbol, whose last price is last, has on its
// scale (chart.js's precision), which is the symbol's tick here: a forex pair's market's, else by its size.
export const priceDecimals = (last, symbol) => fxDecimals(symbol) ?? (last >= 100 ? 2 : last >= 1 ? 4 : last >= 0.01 ? 6 : 8);

// dropPrice is the price a dragged line is dropped at: the pointer's, on the tick of the chart of symbol it
// was dragged on, whose last price is last.
export function dropPrice(px, last, symbol) {
  return Number(px.toFixed(priceDecimals(Number.isFinite(last) ? last : Math.abs(px), symbol)));
}

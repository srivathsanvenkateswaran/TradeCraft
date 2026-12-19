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

// priceDecimals is how many decimals the page's chart of a symbol whose last price is last has on its
// scale (chart.js's precision), which is the symbol's tick here.
export const priceDecimals = (last) => (last >= 100 ? 2 : last >= 1 ? 4 : last >= 0.01 ? 6 : 8);

// dropPrice is the price a dragged line is dropped at: the pointer's, on the tick of the chart it was
// dragged on, whose last price is last.
export function dropPrice(px, last) {
  return Number(px.toFixed(priceDecimals(Number.isFinite(last) ? last : Math.abs(px))));
}

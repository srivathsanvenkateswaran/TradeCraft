import { test } from "node:test";
import assert from "node:assert/strict";
import { BRACKET_DASH, ORDER_DASH, dropPrice, exactQty, moneyText, orderLineId, partialQty, tradeLines } from "../js/paper.js";

const BTC = "BINANCE:BTCUSDT";
const byId = (lines, id) => lines.find((l) => l.id === id);

// The lines are TradingView's (measurements 50.3): a long and a buy #2962ff, a short and a sell #f23645, a
// working order dashed 8, 3, 1, 3, a take profit #089981 and a stop loss #ff9800 dotted 1 on 3 off, each box
// the quantity and then the P&L in the account's currency.
test("a position and its brackets are TradingView's lines, in the account's dollars", () => {
  const acct = { currency: "USD", positions: { [BTC]: { qty: 2, avg: 100, currency: "USDT" } }, orders: [
    { id: "tp", symbol: BTC, side: "sell", type: "limit", price: 120, qty: 2, bracket: true, note: "take profit" },
    { id: "sl", symbol: BTC, side: "sell", type: "stop", price: 90, qty: 2, bracket: true, note: "stop loss" },
  ] };
  const lines = tradeLines(acct, BTC, { mark: 110, rate: (c) => (c === "USDT" ? 0.999 : 1), reverse: true });
  const pos = byId(lines, "position");
  assert.deepEqual([pos.price, pos.color, pos.dash, pos.head, pos.label, pos.buttons, pos.close, pos.draggable],
    [100, "#2962ff", null, "2", "+19.98 USD", ["close", "reverse"], false, false]);
  const tp = byId(lines, orderLineId("tp")), sl = byId(lines, orderLineId("sl"));
  assert.deepEqual([tp.color, tp.dash, tp.head, tp.label, tp.outline], ["#089981", BRACKET_DASH, "2", "+39.96 USD", false]);
  assert.deepEqual([sl.color, sl.dash, sl.head, sl.label, sl.close], ["#ff9800", [1, 3], "2", "−19.98 USD", true]);
  assert.ok(tp.gain > 0 && sl.gain < 0);
  // A short is red with a minus before its quantity, and without a rate its amount stays in the symbol's money.
  const short = tradeLines({ positions: { [BTC]: { qty: -0.8, avg: 100, currency: "USDT" } }, orders: [] }, BTC, { mark: 90, rate: () => 0 });
  assert.deepEqual([short[0].color, short[0].head, short[0].label, short[0].buttons], ["#f23645", "−0.8", "+8.00 USDT", ["close"]]);
  // Without a price the box names the side.
  assert.equal(tradeLines({ positions: { [BTC]: { qty: 1, avg: 100 } }, orders: [] }, BTC)[0].label, "Long");
});

test("a working order is dashed with its name, and its brackets count from its price", () => {
  const acct = { positions: {}, orders: [
    { id: "e", symbol: BTC, side: "buy", type: "limit", price: 80, qty: 2 },
    { id: "tp", symbol: BTC, side: "sell", type: "limit", price: 95, qty: 2, bracket: true, parent: "e", note: "take profit" },
    { id: "sl", symbol: BTC, side: "sell", type: "stop", price: 70, qty: 2, bracket: true, parent: "e", note: "stop loss" },
    { id: "other", symbol: "US:AAPL", side: "sell", type: "stop", price: 1, qty: 1 },
    { id: "later", symbol: BTC, side: "buy", type: "trailing", price: 1, qty: 1 },
  ] };
  const labels = (drag) => {
    const lines = tradeLines(acct, BTC, { mark: 100, drag });
    return [byId(lines, orderLineId("e")), byId(lines, orderLineId("tp")).label, byId(lines, orderLineId("sl")).label, lines.length];
  };
  let [e, gain, loss, n] = labels(null);
  assert.equal(n, 3, "another symbol's order and one this page doesn't know aren't drawn");
  assert.deepEqual([e.price, e.color, e.dash, e.head, e.label, e.close, e.draggable, e.outline, e.buttons],
    [80, "#2962ff", ORDER_DASH, "2", "Buy limit", true, true, true, []]);
  assert.deepEqual([gain, loss], ["+30.00 USD", "−20.00 USD"]);
  // While it is dragged the brackets' boxes follow and there is nothing to press.
  [e, gain, loss] = labels({ id: "e", price: 84, live: true });
  assert.deepEqual([e.price, e.buttons, gain, loss], [84, [], "+22.00 USD", "−28.00 USD"]);
  // Dropped: confirm and discard in place of the ×, the brackets where they were.
  [e, gain, loss] = labels({ id: "e", price: 85 });
  assert.deepEqual([e.price, e.buttons, e.close, gain, loss], [85, ["confirm", "discard"], false, "+20.00 USD", "−30.00 USD"]);
  assert.equal(byId(tradeLines(acct, BTC, { drag: { id: "e", price: 85 } }), orderLineId("tp")).price, 95);
  // Sent: it waits at the dropped price without buttons.
  [e] = labels({ id: "e", price: 85, sent: true });
  assert.deepEqual([e.price, e.buttons], [85, []]);
  assert.equal(acct.orders[0].price, 80, "the order itself isn't changed");
});

test("a futures position counts its point value", () => {
  const lines = tradeLines({ positions: { "CME:MES1!": { qty: 2, avg: 7000, pointValue: 5 } }, orders: [] }, "CME:MES1!", { mark: 7010 });
  assert.equal(lines[0].label, "+100.00 USD");
});

test("amounts and a partial close's quantity", () => {
  assert.equal(moneyText(1234.567, "USD"), "+1,234.57 USD");
  assert.equal(moneyText(-0.004, "USD"), "+0.00 USD");
  assert.equal(moneyText(-20.87, "USD"), "−20.87 USD");
  // A dropped price is on the tick of the chart it was dragged on, which goes by the chart's last price:
  // a line dragged far under a chart at 120 keeps 2 decimals, as the scale writes it.
  assert.deepEqual([dropPrice(45626.83277793, 45700), dropPrice(1.0845678, 1.09), dropPrice(0.123456789, 0.12)], [45626.83, 1.0846, 0.123457]);
  assert.deepEqual([dropPrice(98.76543, 120), dropPrice(101.23456, 99.5), dropPrice(45626.83277793, undefined)], [98.77, 101.2346, 45626.83]);
  assert.deepEqual(partialQty("0.5", 2), { qty: 0.5, all: false, error: "" });
  assert.deepEqual(partialQty(" 2 ", 2), { qty: 2, all: true, error: "" });
  for (const bad of ["0", "-1", "2.5", "abc", ""]) assert.equal(partialQty(bad, 2).error, "Enter a quantity above 0 and up to 2", bad);
  // A position of 0.02666…: the field has every decimal, and what the dialog names, rounded up, is all of it.
  const held = 0.08 / 3;
  assert.equal(exactQty(held), String(held));
  assert.equal(exactQty(-1e-7), "0.0000001");
  assert.deepEqual(partialQty(exactQty(held), held), { qty: held, all: true, error: "" });
  assert.deepEqual(partialQty("0.0267", held), { qty: held, all: true, error: "" });
  assert.equal(partialQty("0.0268", held).error, `Enter a quantity above 0 and up to ${held}`);
  // Rounded down: what the dialog names closes all of it and leaves no dust.
  assert.deepEqual(partialQty("0.0266", 0.0266319), { qty: 0.0266319, all: true, error: "" });
});

// Settings › Trading: without "Reverse position button" a position has no ⇅, and with Trading controls
// always visible the buttons and an order's × don't wait for the pointer.
test("the buttons go by Settings › Trading", () => {
  const acct = { positions: { [BTC]: { qty: 1, avg: 100 } }, orders: [{ id: "e", symbol: BTC, side: "buy", type: "limit", price: 80, qty: 1 }] };
  let [pos, order] = tradeLines(acct, BTC, { reverse: true });
  assert.deepEqual([pos.buttons, pos.hover, order.hover], [["close", "reverse"], true, true]);
  [pos, order] = tradeLines(acct, BTC, { reverse: false, always: true });
  assert.deepEqual([pos.buttons, pos.hover, order.hover], [["close"], false, false]);
  // A dropped line's confirm and discard are always there.
  [, order] = tradeLines(acct, BTC, { drag: { id: "e", price: 85 } });
  assert.deepEqual([order.buttons, order.hover], [["confirm", "discard"], false]);
});

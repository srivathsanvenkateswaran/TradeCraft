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

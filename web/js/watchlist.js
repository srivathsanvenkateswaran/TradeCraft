// Watchlist ordering, kept free of the DOM so it can be tested in Node.

// A list may have sections, TradingView's "###NAME" entries among its symbols, which the desktop app shows as
// headings. This page shows the symbols only.
export const isSection = (entry) => typeof entry === "string" && entry.startsWith("###");

// The symbols of a list, without its sections.
export const listSymbols = (list) => (list || []).filter((s) => !isSection(s));

// Move `sym` from list `from` to list `to`, placed before `beforeSym` (or at the end when it's
// missing). Moving onto a list that already has the symbol just reorders it there.
export function moveSymbol(lists, from, sym, to, beforeSym) {
  if (!lists[from] || !lists[to] || sym === beforeSym) return false;
  lists[from] = lists[from].filter((s) => s !== sym);
  const dest = lists[to].filter((s) => s !== sym);
  const at = dest.indexOf(beforeSym);
  dest.splice(at < 0 ? dest.length : at, 0, sym);
  lists[to] = dest;
  return true;
}

// The lists on screen: one, or every list in order when "All lists" is picked.
export function shownLists(lists, active, showAll) {
  const names = Object.keys(lists);
  return showAll ? names : names.includes(active) ? [active] : names.slice(0, 1);
}

// The list that new symbols go to: `active`, or the first one when there is no such list. Two tabs can
// leave such a name behind: one adds a list, the other saves its own lists over it.
export function activeList(lists, active) {
  const names = Object.keys(lists);
  return names.includes(active) ? active : names[0];
}

// Add `sym` to the active list. Without any list it makes one.
export function addSymbol(state, sym) {
  const name = activeList(state.watchlists, state.activeWatchlist) ?? (state.activeWatchlist || "Main");
  state.activeWatchlist = name;
  const list = (state.watchlists[name] ||= []);
  if (!list.includes(sym)) list.push(sym);
}

import { paneLike } from "./persist.js";

// The grids of this page, and what it does with the grids it doesn't have. No DOM here, so that node
// can test it.
//
// The desktop app and the page at /app have TradingView's 55 grids. A layout saved there reaches this
// page as the top-level `layout`, translated where this page names the same grid otherwise (see
// internal/state BrowserGrid), and with TradingView's id for the rest. This page shows such a layout's
// charts, as many as the grid has, in the nearest of its own eight grids that holds them, and saves the
// id back as it found it.

/** This page's eight grids and their chart counts. Its "2v" is two columns and its "2h" two rows. */
export const GRIDS = { 1: 1, "2v": 2, "2h": 2, 3: 3, 4: 4, 6: 6, 8: 8, 16: 16 };

// The chart count of each of TradingView's grid ids that isn't one of the eight, by the menu's rows.
const OTHERS = {
  3: ["3h", "3v", "3r", "2-1", "1-2"],
  4: ["4v", "4h", "4s", "4s-l", "1-3", "3-1", "2-2-l", "2-2-r", "2-2"],
  5: ["1-4", "5h", "5v", "5s", "5s-l", "2-3", "3-2", "4-1", "2-3-l", "2-3-r"],
  6: ["6h", "6v", "6c", "2-4", "4-2"],
  7: ["4-3", "7h", "7s"],
  8: ["8c", "8h", "8v"],
  9: ["9s", "5-4", "9h", "9v"],
  10: ["10c5", "10h", "10v"],
  12: ["12c6", "12c4", "12h"],
  14: ["14c7"],
  16: ["16c8"],
};

/** Every grid id this page can show, with its chart count. */
export const LAYOUTS = { ...GRIDS };
for (const [count, ids] of Object.entries(OTHERS)) for (const id of ids) LAYOUTS[id] = Number(count);

/** How many charts the grid with this id has. An id that nobody knows shows one chart. */
export function chartCount(id) {
  return Object.hasOwn(LAYOUTS, id) ? LAYOUTS[id] : 1;
}

/** The one of this page's eight grids that draws the grid with this id: itself, or the smallest that holds its charts. */
export function gridFor(id) {
  if (Object.hasOwn(GRIDS, id)) return String(id);
  const count = chartCount(id);
  return ["1", "2v", "3", "4", "6", "8", "16"].find((g) => GRIDS[g] >= count);
}

// The intervals of the charts that a grid gets beyond those the state has.
const TFS = ["1D", "4h", "1h", "15m", "1W", "5m", "30m", "2h"];

/** The settings of the charts that the grid with this id shows: the state's, as many as the grid has charts,
 * and for a chart the state has none for, one like the first on another interval (paneLike: without the first
 * one's own drawings, pane heights and compare settings). A grid whose count this page doesn't know shows one
 * chart. */
export function panesFor(id, panes) {
  const cfgs = Array.isArray(panes) ? panes : [];
  const out = [];
  for (let i = 0; i < chartCount(id); i++) out.push(cfgs[i] || paneLike(cfgs[0], TFS[i % TFS.length]));
  return out;
}

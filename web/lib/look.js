// Chart appearance from Settings: candle colours, background, grid, borders, wicks, last-price line, and
// the price scale's margins. An empty colour means "follow the theme", so the light/dark switch still works.
// The margins are whole percents of the pane's height above and under the prices, TradingView's 10 and 8
// unless the state says otherwise; the desktop app reads and writes the same two keys.
export const LOOK_DEFAULTS = {
  up: "",
  down: "",
  bg: "",
  grid: "both",
  borders: false,
  wicks: true,
  priceLine: true,
  marginTop: 10,
  marginBottom: 8,
};

const MAX_MARGIN = 50;

const HEX = /^#[0-9a-f]{6}$/i;
const GRIDS = ["both", "vert", "horz", "none"];

export function chartLook(look = {}, theme = {}) {
  const l = { ...LOOK_DEFAULTS, ...look };
  const colour = (v, fallback) => (HEX.test(v || "") ? v : fallback);
  const grid = GRIDS.includes(l.grid) ? l.grid : "both";
  const margin = (v, fallback) =>
    (typeof v === "number" && Number.isFinite(v) ? Math.max(0, Math.min(MAX_MARGIN, v)) : fallback) / 100;
  return {
    up: colour(l.up, theme.up),
    down: colour(l.down, theme.down),
    bg: colour(l.bg, theme.bg),
    vertGrid: grid === "both" || grid === "vert",
    horzGrid: grid === "both" || grid === "horz",
    borders: !!l.borders,
    wicks: l.wicks !== false,
    priceLine: l.priceLine !== false,
    scaleMargins: {
      top: margin(l.marginTop, LOOK_DEFAULTS.marginTop),
      bottom: margin(l.marginBottom, LOOK_DEFAULTS.marginBottom),
    },
  };
}

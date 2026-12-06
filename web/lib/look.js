// Chart appearance from Settings: candle colours, background, grid, borders, wicks, last-price line.
// An empty colour means "follow the theme", so the light/dark switch still works.
export const LOOK_DEFAULTS = {
  up: "",
  down: "",
  bg: "",
  grid: "both",
  borders: false,
  wicks: true,
  priceLine: true,
};

// The palette lives in css/app.css (and docs/BRAND.md). Canvases and chart series can't use CSS
// variables, so they read the current theme's values here. Cached per theme.
const TOKENS = { up: "--up", down: "--down", accent: "--accent", muted: "--muted", text: "--text", bg: "--bg" };
let paletteCache = { theme: null, v: null };
const rgbOf = (hex) => {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex);
  return m ? m.slice(1).map((x) => parseInt(x, 16)).join(",") : "128,128,128";
};
export function palette() {
  const root = document.documentElement;
  const theme = root.dataset.theme || "dark";
  if (paletteCache.theme === theme && paletteCache.v) return paletteCache.v;
  const cs = getComputedStyle(root);
  const v = {};
  for (const [k, name] of Object.entries(TOKENS)) v[k] = cs.getPropertyValue(name).trim();
  // "r,g,b" strings for building rgba() with an alpha
  v.upRgb = rgbOf(v.up);
  v.downRgb = rgbOf(v.down);
  v.accentRgb = rgbOf(v.accent);
  paletteCache = { theme, v };
  return v;
}

// Lines that sit beside the price: compare symbols, seasonal years, strategy markers. Chosen to
// stay apart from the candle green and red and to read on both grounds.
export const SERIES_COLOURS = ["#5aa9e6", "#d96fa8", "#49c2b1", "#9b8af0", "#a6c452", "#c98a5e", "#7f93a8", "#d9c75a", "#5c7fd6"];

const HEX = /^#[0-9a-f]{6}$/i;
const GRIDS = ["both", "vert", "horz", "none"];

export function chartLook(look = {}, theme = {}) {
  const l = { ...LOOK_DEFAULTS, ...look };
  const colour = (v, fallback) => (HEX.test(v || "") ? v : fallback);
  const grid = GRIDS.includes(l.grid) ? l.grid : "both";
  return {
    up: colour(l.up, theme.up),
    down: colour(l.down, theme.down),
    bg: colour(l.bg, theme.bg),
    vertGrid: grid === "both" || grid === "vert",
    horzGrid: grid === "both" || grid === "horz",
    borders: !!l.borders,
    wicks: l.wicks !== false,
    priceLine: l.priceLine !== false,
  };
}

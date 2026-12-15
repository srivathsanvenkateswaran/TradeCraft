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
  legendVolume: false,
};

const MAX_MARGIN = 50;

const HEX = /^#[0-9a-f]{6}$/i;
const GRIDS = ["both", "vert", "horz", "none"];

// outputColour is the colour of ind's output o: the one the user chose, when it is one, else the
// indicator's own.
export const outputColour = (ind, o) => {
  const own = ind.colors?.[o.key];
  return typeof own === "string" && /^(#[0-9a-f]{3,8}|rgba?\([\d\s.,%]+\))$/i.test(own) ? own : String(o.color);
};

export function chartLook(look = {}, theme = {}) {
  const l = { ...LOOK_DEFAULTS, ...look };
  const colour = (v, fallback) => (HEX.test(v || "") ? v : fallback);
  const grid = GRIDS.includes(l.grid) ? l.grid : "both";
  const margin = (v, fallback) =>
    (Number.isInteger(v) ? Math.max(0, Math.min(MAX_MARGIN, v)) : fallback) / 100;
  return {
    up: colour(l.up, theme.up),
    down: colour(l.down, theme.down),
    bg: colour(l.bg, theme.bg),
    vertGrid: grid === "both" || grid === "vert",
    horzGrid: grid === "both" || grid === "horz",
    borders: !!l.borders,
    wicks: l.wicks !== false,
    priceLine: l.priceLine !== false,
    legendVolume: l.legendVolume === true,
    scaleMargins: {
      top: margin(l.marginTop, LOOK_DEFAULTS.marginTop),
      bottom: margin(l.marginBottom, LOOK_DEFAULTS.marginBottom),
    },
  };
}

// fmtVolume writes a volume as the desktop app's legend does: under 1,000 as it is with up to two
// decimals, then two decimals and K, M, B or T after a space.
export function fmtVolume(v) {
  if (typeof v !== "number" || !Number.isFinite(v)) return "—";
  const divs = [1, 1e3, 1e6, 1e9, 1e12];
  const suffix = ["", " K", " M", " B", " T"];
  const a = Math.abs(v);
  let i = 0;
  while (i < divs.length - 1 && a >= divs[i + 1]) i++;
  if (i < divs.length - 1 && Math.round((a / divs[i]) * 100) / 100 >= 1000) i++;
  let s = (v / divs[i]).toFixed(2);
  if (i === 0) s = s.replace(/\.?0+$/, "");
  return s.replace("-", "−") + suffix[i];
}

// legendVolume is what the legend's line of prices ends with for a bar when the look has the legend's
// volume on (the desktop app's Settings, Status line, Volume), and nothing otherwise.
export function legendVolume(look, bar) {
  if (!bar || !chartLook(look).legendVolume) return "";
  return `<span><b>Vol</b> ${fmtVolume(bar.volume)}</span>`;
}

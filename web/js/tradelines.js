// The paper account's lines over a chart, as tradingview.com draws them (measurements 50.3): each line in
// its colour and dash across the plot, a two-cell box at its right end (the quantity on the colour, then the
// P&L or the order's name inside an outline of it), round buttons to the box's left and a tag on the price
// scale. What the lines are is paper.js's tradeLines; this file draws them and reports the pointer.
import { esc } from "./api.js";

const layers = new WeakMap();
const GLYPHS = { close: "×", reverse: "⇅", confirm: "✓", discard: "↶" };
const TITLES = { close: "Close position", reverse: "Reverse position", confirm: "Confirm", discard: "Discard" };
const DRAG_SLOP = 3; // px a press moves before it is a drag

// ruleCss is a 1px line of color across, dashed on and off as dash says.
function ruleCss(color, dash) {
  if (!dash) return `linear-gradient(${color}, ${color})`;
  const stops = [];
  let x = 0;
  dash.forEach((d, i) => {
    const c = i % 2 ? "transparent" : color;
    stops.push(`${c} ${x}px`, `${c} ${x + d}px`);
    x += d;
  });
  return `repeating-linear-gradient(to right, ${stops.join(", ")})`;
}

const signature = (lines) =>
  JSON.stringify(lines.map((l) => [l.id, l.color, l.dash, l.head, l.label, l.gain == null ? 0 : l.gain < 0 ? -1 : 1, l.buttons, l.close, l.draggable, l.outline, l.hover]));

function rowHtml(l) {
  const tone = l.gain == null ? "" : l.gain < 0 ? " down" : " up";
  const buttons = l.buttons
    .map((b) => `<button class="tl-btn${l.hover ? " hover" : ""}" data-act="${b}" title="${TITLES[b]}">${GLYPHS[b]}</button>`)
    .join("");
  const x = l.close ? `<button class="tl-x${l.hover ? " hover" : ""}" data-act="close" title="Cancel order">×</button>` : "";
  const takes = l.draggable || l.hover ? " takes" : "";
  return `<div class="tl-row${l.draggable ? " drag" : ""}" data-id="${esc(l.id)}" style="--c:${l.color}">
    <div class="tl-rule${takes}" style="background-image:${ruleCss(l.color, l.dash)}"></div>
    <div class="tl-ctl"><span class="tl-box"><b class="tl-head">${esc(l.head)}</b><span class="tl-label${tone}">${esc(l.label)}</span>${x}</span>${buttons}</div>
    <div class="tl-tag${l.outline ? " outline" : ""}"></div>
  </div>`;
}

function layerOf(pane) {
  let L = layers.get(pane);
  if (L && L.el.isConnected) return L;
  const el = document.createElement("div");
  el.className = "trade-lines";
  pane.el.appendChild(el);
  L = { el, sig: null, lines: [], on: {} };
  layers.set(pane, L);
  el.addEventListener("click", (e) => {
    const b = e.target.closest("[data-act]");
    if (b) L.on.act?.(b.closest(".tl-row").dataset.id, b.dataset.act);
  });
  // A press on a working order's line or box drags it: the line follows the pointer and is dropped where it
  // is let go. A press that doesn't move is no drag.
  el.addEventListener("pointerdown", (e) => {
    const row = e.target.closest(".tl-row.drag");
    if (!row || e.button !== 0 || e.target.closest("[data-act]")) return;
    e.preventDefault();
    const id = row.dataset.id, y0 = e.clientY;
    let moved = false, price = null;
    const at = (ev) => pane.main.coordinateToPrice(ev.clientY - pane.chartEl.getBoundingClientRect().top);
    const move = (ev) => {
      if (!moved && Math.abs(ev.clientY - y0) < DRAG_SLOP) return;
      const p = at(ev);
      if (p == null || !(p > 0)) return;
      moved = true;
      price = p;
      L.on.drag?.(id, price);
    };
    // A gesture that the browser cancels is no drop: the line goes back and nothing is sent.
    const end = (dropped) => () => {
      document.removeEventListener("pointermove", move);
      document.removeEventListener("pointerup", up);
      document.removeEventListener("pointercancel", cancel);
      if (!moved) return;
      if (dropped) L.on.drop?.(id, price);
      else L.on.cancel?.(id);
    };
    const up = end(true), cancel = end(false);
    document.addEventListener("pointermove", move);
    document.addEventListener("pointerup", up);
    document.addEventListener("pointercancel", cancel);
  });
  return L;
}

/**
 * Draws lines (paper.js's tradeLines) over pane's chart and puts each at its price. on.act(id, act) is a
 * click on a button of the line id ("close", "reverse", "confirm", "discard"), on.drag(id, price) each move
 * of a dragged order's line, on.drop(id, price) its end and on.cancel(id) a drag that the browser took away. It is called at every frame: the DOM is built
 * again only when the lines change, and otherwise the rows are moved.
 */
export function drawTradeLines(pane, lines, on) {
  if (!lines.length && !layers.has(pane)) return;
  const L = layerOf(pane);
  L.on = on;
  const sig = signature(lines);
  if (sig !== L.sig) {
    L.sig = sig;
    L.el.innerHTML = lines.map(rowHtml).join("");
  }
  if (!lines.length || !pane.main) return;
  const scaleW = pane.chart.priceScale("right").width();
  const axisH = pane.chart.timeScale().height();
  const h = pane.chartEl.clientHeight - axisH;
  L.el.style.bottom = `${axisH}px`;
  L.el.style.setProperty("--scale", `${scaleW}px`);
  const rows = L.el.children;
  for (let i = 0; i < lines.length; i++) {
    const row = rows[i], y = pane.main.priceToCoordinate(lines[i].price);
    const shown = y != null && y >= 0 && y < h;
    row.style.display = shown ? "" : "none";
    if (!shown) continue;
    row.style.top = `${Math.round(y)}px`;
    const tag = row.lastElementChild, text = pane.formatPrice(lines[i].price);
    if (tag.textContent !== text) tag.textContent = text;
  }
}

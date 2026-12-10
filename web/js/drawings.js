// Drawing tools, rendered as a Lightweight Charts series primitive. Points are stored as
// { time (UTC seconds), price } so drawings stay put when you change timeframe.

export const TOOLS = [
  { id: "cursor", label: "Cursor", icon: '<path d="M5 3l14 7-6 2-2 6z"/>' },
  {
    id: "trend",
    label: "Trend line",
    points: 2,
    icon: '<path d="M4 19L20 5"/><circle cx="4" cy="19" r="1.6"/><circle cx="20" cy="5" r="1.6"/>',
  },
  {
    id: "ray",
    label: "Ray",
    points: 2,
    icon: '<path d="M4 19L21 4"/><circle cx="4" cy="19" r="1.6"/><circle cx="11" cy="13" r="1.6"/>',
  },
  {
    id: "extended",
    label: "Extended line",
    points: 2,
    icon: '<path d="M2 21L22 3"/><circle cx="8" cy="16" r="1.6"/><circle cx="16" cy="9" r="1.6"/>',
  },
  {
    id: "hline",
    label: "Horizontal line",
    points: 1,
    icon: '<path d="M3 12h18"/><circle cx="12" cy="12" r="1.6"/>',
  },
  {
    id: "hray",
    label: "Horizontal ray",
    points: 1,
    icon: '<path d="M8 12h13"/><circle cx="8" cy="12" r="1.6"/>',
  },
  {
    id: "vline",
    label: "Vertical line",
    points: 1,
    icon: '<path d="M12 3v18"/><circle cx="12" cy="12" r="1.6"/>',
  },
  {
    id: "channel",
    label: "Parallel channel",
    points: 3,
    icon: '<path d="M3 15L15 5M9 21l12-10"/>',
  },
  {
    id: "rect",
    label: "Rectangle",
    points: 2,
    icon: '<rect x="4" y="6" width="16" height="12" rx="1"/>',
  },
  {
    id: "fib",
    label: "Fib retracement",
    points: 2,
    icon: '<path d="M3 5h18M3 10h18M3 14h18M3 19h18" stroke-dasharray="2 2"/>',
  },
  {
    id: "measure",
    label: "Price range / measure",
    points: 2,
    icon: '<path d="M12 3v18M8 7l4-4 4 4M8 17l4 4 4-4"/>',
  },
  {
    id: "long",
    label: "Long position",
    points: 2,
    icon: '<rect x="4" y="5" width="16" height="7" fill="currentColor" fill-opacity=".25"/><rect x="4" y="12" width="16" height="7"/>',
  },
  {
    id: "short",
    label: "Short position",
    points: 2,
    icon: '<rect x="4" y="5" width="16" height="7"/><rect x="4" y="12" width="16" height="7" fill="currentColor" fill-opacity=".25"/>',
  },
  {
    id: "text",
    label: "Text note",
    points: 1,
    icon: '<path d="M5 6h14M12 6v13"/>',
  },
];
export const TOOL_BY_ID = Object.fromEntries(TOOLS.map((t) => [t.id, t]));
export const FIB_LEVELS = [0, 0.236, 0.382, 0.5, 0.618, 0.786, 1, 1.618];

const isPoint = (p) => Number.isFinite(p?.time) && Number.isFinite(p?.price);

/**
 * Whether this page draws d and lets it be selected: a type it has a tool for, not hidden, on the price pane
 * (no "pane": the desktop app's drawings in an indicator's pane have its uid there, and this page has nowhere
 * to draw them), and with as many points as the tool reads, each with a finite time and price. Any other
 * drawing, which a newer version or the desktop app wrote or which a file got by hand, stays in the file as it
 * is.
 */
export function isShown(d) {
  if (d === null || typeof d !== "object" || d.type === "cursor" || !Object.hasOwn(TOOL_BY_ID, d.type)) return false;
  if (typeof d.pane === "string" && d.pane !== "") return false;
  const p = d.points;
  return d.hidden !== true && Array.isArray(p) && p.length >= TOOL_BY_ID[d.type].points && p.every(isPoint);
}

/** Whether a press on d moves it. On a locked drawing the chart pans instead, as on TradingView. */
export function draggable(d) {
  return isShown(d) && d.locked !== true;
}

/**
 * What Remove all leaves of a symbol's drawings: the locked ones, as TradingView keeps them while
 * "Always remove locked drawings" is off, and those this page doesn't show, which the user can't see.
 */
export function keptByRemoveAll(items) {
  return items.filter((d) => !isShown(d) || d.locked === true);
}

const isPosition = (d) => d.type === "long" || d.type === "short";
// The types hitTest takes as a box between their first two points.
const BOXES = ["rect", "fib", "measure", "long", "short"];

/**
 * A long or short position's prices. points[0] is the entry and points[1]'s price the stop; the target is
 * d.target when the file has it, else as many times the risk as d.rr says, or twice.
 */
export function positionLevels(d) {
  const dir = d.type === "long" ? 1 : -1;
  const entry = d.points[0].price;
  const risk = Math.abs(entry - d.points[1].price) || entry * 0.01;
  const target = Number.isFinite(d.target) ? d.target : entry + dir * risk * (d.rr || 2);
  return { dir, risk, stop: entry - dir * risk, target };
}

/** Sets a position's rr from its target, for a page that doesn't read target yet. Returns d. */
export function withRR(d) {
  if (isPosition(d) && Number.isFinite(d.target)) {
    const { risk } = positionLevels(d);
    d.rr = Math.abs(d.target - d.points[0].price) / risk;
  }
  return d;
}

/**
 * Puts item's point number i, which a handle's drag moved from where orig has it, at pt's time and price.
 * A position's entry stops at its target, so that the target stays on its side: measurements 25 don't say
 * what TradingView does there, and a target behind the entry would be drawn elsewhere by a page that
 * reads rr.
 */
export function draggedHandle(orig, item, i, pt) {
  let price = pt.price;
  if (i === 0 && isPosition(item) && Number.isFinite(item.target))
    price = item.type === "long" ? Math.min(price, item.target) : Math.max(price, item.target);
  item.points[i] = { ...orig.points[i], time: pt.time, price };
}

/**
 * Moves item, dragged by its body from where orig has it, to the times in `times` (one per point; null
 * where the bar has none, and that point stays). priceAt(p) is the price the drag puts price p at: the
 * same distance on screen, or null where the scale has none. As on TradingView (measurements 25.1), a
 * line's points each move by the drag on screen, so on a log scale the ratio of their prices holds; a
 * position's entry moves with the pointer and its stop and target keep their price distance from it.
 */
export function draggedBody(orig, item, times, priceAt) {
  if (isPosition(item)) { // item, not orig: chart.js keeps only the points and the target of orig
    const entry = priceAt(orig.points[0].price);
    if (entry == null) return;
    const delta = entry - orig.points[0].price;
    item.points = orig.points.map((p, i) => (times[i] == null ? p : { ...p, time: times[i], price: p.price + delta }));
    movedPosition(orig, item);
    return;
  }
  item.points = orig.points.map((p, i) => {
    const price = priceAt(p.price);
    return times[i] == null || price == null ? p : { ...p, time: times[i], price };
  });
}

/** After item was dragged by its body from where orig was: its target moves as far as its entry. */
export function movedPosition(orig, item) {
  if (isPosition(item) && Number.isFinite(orig.target)) item.target = orig.target + (item.points[0].price - orig.points[0].price);
}

// Shift: the end point `b` locked to the nearest 45° step from `a` (pixels). axis says when the
// result is flat ("h") or upright ("v"), so callers can copy the anchor's price or time exactly.
export function constrain45(a, b) {
  const dx = b.x - a.x,
    dy = b.y - a.y,
    r = Math.hypot(dx, dy);
  if (!r) return { x: b.x, y: b.y, axis: null };
  const k = ((Math.round(Math.atan2(dy, dx) / (Math.PI / 4)) % 8) + 8) % 8;
  const ang = (k * Math.PI) / 4;
  return {
    x: a.x + r * Math.cos(ang),
    y: a.y + r * Math.sin(ang),
    axis: k % 4 === 0 ? "h" : k % 4 === 2 ? "v" : null,
  };
}

// Ctrl (Cmd on Mac): the bar's open, high, low or close nearest to `price`.
export function snapToOHLC(bar, price) {
  return [bar.open, bar.high, bar.low, bar.close].reduce((best, v) =>
    Math.abs(v - price) < Math.abs(best - price) ? v : best,
  );
}

const COLORS = {
  line: "#2962ff",
  fib: "#787b86",
  up: "rgba(8,153,129,",
  down: "rgba(242,54,69,",
};

export class DrawingLayer {
  constructor(pane) {
    this.pane = pane;
    this.items = [];
    this.temp = null;
    this.selected = null;
    this._view = {
      zOrder: () => "top",
      renderer: () => ({
        draw: (target) =>
          target.useMediaCoordinateSpace(({ context, mediaSize }) =>
            this.draw(context, mediaSize),
          ),
      }),
    };
  }

  // --- ISeriesPrimitive ---
  attached({ series, requestUpdate }) {
    this.series = series;
    this.requestUpdate = requestUpdate;
  }
  detached() {
    this.series = null;
  }
  updateAllViews() {}
  paneViews() {
    return [this._view];
  }
  update() {
    this.requestUpdate?.();
  }

  x(t) {
    return this.pane.timeToX(t);
  }
  y(p) {
    return this.series?.priceToCoordinate(p) ?? null;
  }

  setItems(items) {
    this.items = items || [];
    this.selected = null;
    this.update();
  }

  draw(ctx, size) {
    ctx.save();
    ctx.font = "11px -apple-system, Segoe UI, Roboto, sans-serif";
    for (const d of [...this.items, ...(this.temp ? [this.temp] : [])]) {
      try {
        this.drawOne(ctx, size, d, d === this.selected || d === this.temp);
      } catch {
        /* off-screen */
      }
    }
    ctx.restore();
  }

  drawOne(ctx, size, d, active) {
    // The drawing being placed has fewer points than its tool until the last click.
    if (d !== this.temp && !isShown(d)) return;
    const pts = d.points.map((p) => ({
      x: this.x(p.time),
      y: this.y(p.price),
      ...p,
    }));
    if (pts.some((p) => p.x == null || p.y == null)) return;
    const color = d.color || COLORS.line;
    // The desktop app's Background check box, unticked (style.fillVisible: false): no fill.
    const filled = !(d.style && d.style.fillVisible === false);
    ctx.strokeStyle = color;
    ctx.fillStyle = color;
    ctx.lineWidth = active ? 2 : 1.5;
    ctx.setLineDash([]);
    const [a, b, c] = pts;
    const line = (x1, y1, x2, y2) => {
      ctx.beginPath();
      ctx.moveTo(x1, y1);
      ctx.lineTo(x2, y2);
      ctx.stroke();
    };
    const label = (txt, x, y, align = "left", bg = null) => {
      ctx.textAlign = align;
      ctx.textBaseline = "middle";
      if (bg) {
        const w = ctx.measureText(txt).width + 10;
        ctx.fillStyle = bg;
        ctx.fillRect(
          align === "center" ? x - w / 2 : align === "right" ? x - w : x,
          y - 9,
          w,
          18,
        );
        ctx.fillStyle = "#fff";
        ctx.fillText(
          txt,
          align === "center" ? x : align === "right" ? x - 5 : x + 5,
          y,
        );
        ctx.fillStyle = color;
      } else ctx.fillText(txt, x, y);
    };
    const extend = (p, q, both) => {
      const dx = q.x - p.x,
        dy = q.y - p.y;
      if (dx === 0 && dy === 0) return [p, q];
      const far = 1e5;
      const len = Math.hypot(dx, dy);
      const e2 = { x: p.x + (dx / len) * far, y: p.y + (dy / len) * far };
      const e1 = both
        ? { x: p.x - (dx / len) * far, y: p.y - (dy / len) * far }
        : p;
      return [e1, e2];
    };
    const price = (v) => this.pane.formatPrice(v);

    switch (d.type) {
      case "trend":
        line(a.x, a.y, b.x, b.y);
        break;
      case "ray": {
        const [p, q] = extend(a, b, false);
        line(p.x, p.y, q.x, q.y);
        break;
      }
      case "extended": {
        const [p, q] = extend(a, b, true);
        line(p.x, p.y, q.x, q.y);
        break;
      }
      case "hline":
        line(0, a.y, size.width, a.y);
        label(price(a.price), size.width - 4, a.y - 10, "right");
        break;
      case "hray":
        line(a.x, a.y, size.width, a.y);
        label(price(a.price), size.width - 4, a.y - 10, "right");
        break;
      case "vline":
        line(a.x, 0, a.x, size.height);
        break;
      case "channel": {
        line(a.x, a.y, b.x, b.y);
        if (c) {
          const off =
            c.y - (a.y + ((b.y - a.y) * (c.x - a.x)) / (b.x - a.x || 1));
          line(a.x, a.y + off, b.x, b.y + off);
          if (filled) {
            ctx.globalAlpha = 0.08;
            ctx.beginPath();
            ctx.moveTo(a.x, a.y);
            ctx.lineTo(b.x, b.y);
            ctx.lineTo(b.x, b.y + off);
            ctx.lineTo(a.x, a.y + off);
            ctx.closePath();
            ctx.fill();
            ctx.globalAlpha = 1;
          }
        }
        break;
      }
      case "rect": {
        if (filled) {
          ctx.globalAlpha = 0.12;
          ctx.fillRect(a.x, a.y, b.x - a.x, b.y - a.y);
          ctx.globalAlpha = 1;
        }
        ctx.strokeRect(a.x, a.y, b.x - a.x, b.y - a.y);
        break;
      }
      case "fib": {
        const x1 = Math.min(a.x, b.x),
          x2 = Math.max(a.x, b.x);
        ctx.strokeStyle = d.color || COLORS.fib;
        for (const lv of FIB_LEVELS) {
          const p = b.price + (a.price - b.price) * lv;
          const y = this.y(p);
          if (y == null) continue;
          ctx.globalAlpha = lv === 0.5 || lv === 0.618 ? 1 : 0.7;
          line(x1, y, x2, y);
          ctx.globalAlpha = 1;
          ctx.fillStyle = d.color || COLORS.fib;
          label(`${lv} (${price(p)})`, x1 + 2, y - 8);
        }
        ctx.setLineDash([3, 3]);
        line(a.x, a.y, b.x, b.y);
        ctx.setLineDash([]);
        break;
      }
      case "measure": {
        const up = b.price >= a.price;
        ctx.fillStyle = (up ? COLORS.up : COLORS.down) + "0.15)";
        if (filled) ctx.fillRect(a.x, a.y, b.x - a.x, b.y - a.y);
        ctx.strokeStyle = (up ? COLORS.up : COLORS.down) + "1)";
        line((a.x + b.x) / 2, a.y, (a.x + b.x) / 2, b.y);
        const bars = Math.round(
          this.pane.logicalOf(b.time) - this.pane.logicalOf(a.time),
        );
        const diff = b.price - a.price,
          pct = (diff / a.price) * 100;
        ctx.fillStyle = (up ? COLORS.up : COLORS.down) + "1)";
        label(
          `${diff >= 0 ? "+" : ""}${price(diff)} (${pct >= 0 ? "+" : ""}${pct.toFixed(2)}%)  ${bars} bars`,
          (a.x + b.x) / 2,
          b.y + (up ? -14 : 14),
          "center",
          (up ? COLORS.up : COLORS.down) + "0.9)",
        );
        break;
      }
      case "long":
      case "short": {
        // first point = entry, second point sets the stop (its price) and the width (its time)
        const { dir, risk, stop, target } = positionLevels(d);
        const ys = this.y(stop),
          yt = this.y(target);
        const x1 = Math.min(a.x, b.x),
          w = Math.max(Math.abs(b.x - a.x), 40);
        ctx.fillStyle = COLORS.up + "0.18)";
        ctx.fillRect(x1, a.y, w, yt - a.y);
        ctx.fillStyle = COLORS.down + "0.18)";
        ctx.fillRect(x1, a.y, w, ys - a.y);
        ctx.strokeStyle = "#787b86";
        line(x1, a.y, x1 + w, a.y);
        ctx.fillStyle = COLORS.up + "1)";
        label(
          `Target ${price(target)} (${(((target - a.price) / a.price) * 100 * dir).toFixed(2)}%)`,
          x1 + w / 2,
          yt + (dir > 0 ? 10 : -10),
          "center",
          COLORS.up + "0.9)",
        );
        label(
          `Stop ${price(stop)} (${(((a.price - stop) / a.price) * 100 * dir).toFixed(2)}%)`,
          x1 + w / 2,
          ys + (dir > 0 ? -10 : 10),
          "center",
          COLORS.down + "0.9)",
        );
        ctx.fillStyle = "#787b86";
        label(
          `Entry ${price(a.price)}  R:R ${(Math.abs(target - a.price) / risk).toFixed(1)}`,
          x1 + 4,
          a.y - 9,
        );
        break;
      }
      case "text": {
        ctx.font = "13px -apple-system, Segoe UI, Roboto, sans-serif";
        label(d.text || "Note", a.x, a.y, "left", d.color || COLORS.line);
        break;
      }
      default:
        break;
    }
    // A locked drawing shows no handles while it is selected, as on TradingView: they can't be dragged.
    if (active && d.locked !== true) {
      ctx.fillStyle = "#fff";
      ctx.strokeStyle = color;
      ctx.lineWidth = 1.5;
      for (const p of pts) {
        ctx.beginPath();
        ctx.arc(p.x, p.y, 4, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
      }
    }
  }

  // Index of the drawing's point under (x, y), or -1, for resizing by its handles.
  handleAt(d, x, y) {
    if (!isShown(d)) return -1;
    return d.points.findIndex(
      (p) => Math.hypot(this.x(p.time) - x, this.y(p.price) - y) <= 7,
    );
  }

  // Nearest drawing within a few pixels of (x, y), for selecting.
  hitTest(x, y) {
    let best = null,
      bestD = 7;
    const segDist = (p, q) => {
      const dx = q.x - p.x,
        dy = q.y - p.y,
        l2 = dx * dx + dy * dy;
      const t = l2
        ? Math.max(0, Math.min(1, ((x - p.x) * dx + (y - p.y) * dy) / l2))
        : 0;
      return Math.hypot(x - (p.x + t * dx), y - (p.y + t * dy));
    };
    for (const d of this.items) {
      if (!isShown(d)) continue;
      const pts = d.points.map((p) => ({
        x: this.x(p.time),
        y: this.y(p.price),
      }));
      if (pts.some((p) => p.x == null || p.y == null)) continue;
      const [a, b] = pts;
      let dist = Infinity;
      if (d.type === "hline") dist = Math.abs(y - a.y);
      else if (d.type === "hray")
        dist = x >= a.x - 4 ? Math.abs(y - a.y) : Infinity;
      else if (d.type === "vline") dist = Math.abs(x - a.x);
      else if (d.type === "text")
        dist =
          x >= a.x - 4 && x <= a.x + 120 && Math.abs(y - a.y) < 12
            ? 0
            : Infinity;
      else if (BOXES.includes(d.type)) {
        // A position's box reaches from its stop to its target, which may be far from both points.
        const ys = [a.y, b.y];
        if (isPosition(d)) {
          const { stop, target } = positionLevels(d);
          ys.push(this.y(stop) ?? a.y, this.y(target) ?? a.y);
        }
        const inside =
          x >= Math.min(a.x, b.x) - 4 &&
          x <= Math.max(a.x, b.x, a.x + 40) + 4 &&
          y >= Math.min(...ys) - 40 &&
          y <= Math.max(...ys) + 40;
        dist = inside ? 3 : Infinity;
      } else if (b) {
        const far = (p, q, both) => {
          const dx = q.x - p.x,
            dy = q.y - p.y,
            len = Math.hypot(dx, dy) || 1;
          return [
            both ? { x: p.x - (dx / len) * 1e5, y: p.y - (dy / len) * 1e5 } : p,
            { x: p.x + (dx / len) * 1e5, y: p.y + (dy / len) * 1e5 },
          ];
        };
        const [p, q] =
          d.type === "ray"
            ? far(a, b, false)
            : d.type === "extended"
              ? far(a, b, true)
              : [a, b];
        dist = segDist(p, q);
      }
      if (dist < bestD) {
        bestD = dist;
        best = d;
      }
    }
    return best;
  }
}

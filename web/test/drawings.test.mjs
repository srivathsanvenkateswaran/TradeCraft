import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  DrawingLayer,
  TOOLS,
  isShown,
  positionLevels,
  withRR,
  movedPosition,
  keptByRemoveAll,
  draggable,
  draggedHandle,
  draggedBody,
} from "../js/drawings.js";

// A layer whose times and prices are its pixels: the pane's x is the time and the series' y the price.
const layer = (items) => {
  const l = new DrawingLayer({ timeToX: (t) => t, logicalOf: (t) => t, formatPrice: String });
  l.attached({ series: { priceToCoordinate: (p) => p }, requestUpdate: () => {} });
  l.setItems(items);
  return l;
};

// A canvas context that counts the calls of each method and keeps the texts it was given.
const context = () => {
  const calls = {};
  const texts = [];
  const ctx = new Proxy(
    {},
    {
      get(props, key) {
        if (key in props) return props[key];
        return (...args) => {
          calls[key] = (calls[key] || 0) + 1;
          if (key === "fillText") texts.push(args[0]);
          if (key === "measureText") return { width: 10 };
        };
      },
      set(props, key, v) {
        props[key] = v;
        return true;
      },
    },
  );
  return { ctx, calls, texts };
};

const size = { width: 1000, height: 1000 };
const painted = (calls) => ["stroke", "fill", "fillRect", "strokeRect", "fillText"].filter((k) => calls[k]);

const fixture = () =>
  JSON.parse(readFileSync(new URL("../../internal/state/testdata/drawings-v2.json", import.meta.url), "utf8"))
    .drawings["BINANCE:BTCUSDT"];

const trend = (more) => ({ id: "t", type: "trend", points: [{ time: 100, price: 100 }, { time: 300, price: 100 }], ...more });

test("an unknown type is not drawn", () => {
  const d = { id: "c", type: "crossline", points: [{ time: 100, price: 100 }] };
  const l = layer([d]);
  l.selected = d; // a selected drawing's handles were drawn even when the drawing wasn't
  const { ctx, calls } = context();
  l.draw(ctx, size);
  assert.deepEqual(painted(calls), []);
});

test("an unknown type can't be hit", () => {
  for (const type of ["pricerange", "pitchfork", "toString"]) {
    const l = layer([{ id: "p", type, points: [{ time: 100, price: 100 }, { time: 300, price: 100 }, { time: 300, price: 50 }] }]);
    assert.equal(l.hitTest(200, 100), null, type);
  }
});

test("a hidden drawing is neither drawn nor hit", () => {
  const d = trend({ hidden: true });
  const l = layer([d]);
  l.selected = d;
  const { ctx, calls } = context();
  l.draw(ctx, size);
  assert.deepEqual(painted(calls), []);
  assert.equal(l.hitTest(200, 100), null);
  // hidden: false is a shown drawing.
  assert.equal(layer([trend({ hidden: false })]).hitTest(200, 100)?.id, "t");
});

test("handleAt is -1 for a hidden drawing", () => {
  const l = layer([]);
  assert.equal(l.handleAt(trend(), 100, 100), 0);
  assert.equal(l.handleAt(trend({ hidden: true }), 100, 100), -1);
  assert.equal(l.handleAt({ ...trend(), type: "pricerange" }, 100, 100), -1);
});

test("a known type is drawn", () => {
  const ds = fixture();
  const types = TOOLS.map((t) => t.id).filter((id) => id !== "cursor");
  assert.equal(types.length, 13);
  for (const type of types) {
    const d = ds.find((x) => x.type === type);
    assert.ok(d, `the fixture has no ${type}`);
    assert.ok(isShown(d), type);
    const { ctx, calls } = context();
    layer([d]).drawOne(ctx, size, d, false);
    assert.notDeepEqual(painted(calls), [], type);
  }
});

test("the fixture's other types are neither drawn nor hit", () => {
  const known = new Set(TOOLS.map((t) => t.id));
  const others = fixture().filter((d) => !known.has(d.type));
  assert.deepEqual(others.map((d) => d.type), ["crossline", "pricerange", "daterange", "note", "pitchfork"]);
  for (const d of others) {
    const l = layer([d]);
    l.selected = d;
    const { ctx, calls } = context();
    l.draw(ctx, size);
    assert.deepEqual(painted(calls), [], d.type);
    const [a, b = a] = d.points;
    assert.equal(l.hitTest((a.time + b.time) / 2, (a.price + b.price) / 2), null, d.type);
  }
});

const long = (more) => ({ id: "l", type: "long", points: [{ time: 100, price: 100 }, { time: 300, price: 90 }], ...more });

test("positionLevels reads target", () => {
  assert.deepEqual(positionLevels(long({ target: 130 })), { dir: 1, risk: 10, stop: 90, target: 130 });
  assert.equal(positionLevels(long({ rr: 3.5 })).target, 135);
  assert.equal(positionLevels(long()).target, 120);
  // A target that isn't a number is no target.
  assert.equal(positionLevels(long({ target: "130", rr: 3 })).target, 130);
  assert.equal(positionLevels(long({ target: null })).target, 120);
  // A stop at the entry is a risk of 1% of the entry, as before.
  assert.equal(positionLevels({ type: "long", points: [{ price: 100 }, { price: 100 }] }).risk, 1);
});

test("withRR rewrites rr", () => {
  assert.equal(withRR(long({ target: 130, rr: 2 })).rr, 3);
  assert.deepEqual(withRR(long({ rr: 2 })), long({ rr: 2 }));
  assert.deepEqual(withRR(trend({ target: 5 })), trend({ target: 5 }));
});

test("movedPosition moves the target by the entry's change", () => {
  const orig = long({ target: 130 });
  const item = long({ target: 130, points: [{ time: 150, price: 110 }, { time: 350, price: 100 }] });
  movedPosition(orig, item);
  assert.equal(item.target, 140);
  const without = long({ points: [{ time: 150, price: 110 }, { time: 350, price: 100 }] });
  movedPosition(long(), without);
  assert.equal("target" in without, false);
});

test("a short's stop is above its entry", () => {
  const short = { type: "short", points: [{ time: 100, price: 100 }, { time: 300, price: 110 }] };
  assert.deepEqual(positionLevels(short), { dir: -1, risk: 10, stop: 110, target: 80 });
  assert.deepEqual(positionLevels({ ...short, target: 75 }), { dir: -1, risk: 10, stop: 110, target: 75 });
});

test("a position is drawn to its target with the R:R of it", () => {
  const d = long({ target: 130, rr: 2 });
  const { ctx, texts } = context();
  layer([d]).drawOne(ctx, size, d, false);
  assert.ok(texts.includes("Target 130 (30.00%)"), texts.join(" | "));
  assert.ok(texts.includes("Stop 90 (10.00%)"), texts.join(" | "));
  assert.ok(texts.includes("Entry 100  R:R 3.0"), texts.join(" | "));
});

test("the fixture's positions are drawn to their saved target", () => {
  const ds = fixture();
  for (const [id, target, rr] of [
    ["v2lng0000", "Target 65000 (1.56%)", "Entry 64000  R:R 1.0"],
    ["v2lng0001", "Target 68500 (7.03%)", "Entry 64000  R:R 3.0"],
    ["v2sht0001", "Target 69000 (1.43%)", "Entry 70000  R:R 1.0"],
  ]) {
    const d = ds.find((x) => x.id === id);
    const { ctx, texts } = context();
    layer([d]).drawOne(ctx, size, d, false);
    assert.ok(texts.includes(target), `${id}: ${texts.join(" | ")}`);
    assert.ok(texts.includes(rr), `${id}: ${texts.join(" | ")}`);
  }
});

test("hitTest skips a drawing with too few points", () => {
  const one = [{ time: 100, price: 100 }];
  for (const type of ["long", "short", "rect", "fib", "measure"]) {
    for (const points of [one, []]) {
      const l = layer([{ id: "x", type, points }, trend()]);
      assert.equal(l.hitTest(200, 100)?.id, "t", `${type} with ${points.length} points`);
      assert.equal(l.hitTest(100, 100)?.id, "t", `${type} with ${points.length} points, on its point`);
    }
  }
  // A one-point type without its point, or a drawing without points, is skipped too.
  for (const d of [{ id: "h", type: "hline", points: [] }, { id: "n", type: "rect" }]) {
    assert.equal(layer([d, trend()]).hitTest(200, 100)?.id, "t", d.type);
  }
});

test("a drawing without the points its tool reads is neither drawn nor hit, and blocks nothing", () => {
  const bad = [
    { id: "r1", type: "rect", points: [{ time: 100, price: 100 }] },
    { id: "c2", type: "channel", points: [{ time: 100, price: 100 }, { time: 300, price: 100 }] },
    { id: "s", type: "trend", points: "no" },
    { id: "nt", type: "trend", points: [{ time: null, price: 100 }, { time: 300, price: 100 }] },
    { id: "np", type: "trend", points: [{ time: 100, price: "100" }, { time: 300, price: 100 }] },
    { id: "nan", type: "hline", points: [{ time: 100, price: NaN }] },
    { id: "nul", type: "trend", points: [null, { time: 300, price: 100 }] },
    null,
    5,
  ];
  for (const d of bad) {
    assert.equal(isShown(d), false, JSON.stringify(d));
    const l = layer([d, trend()]);
    l.selected = d;
    const { ctx, calls } = context();
    if (d && typeof d === "object") l.drawOne(ctx, size, d, true);
    assert.deepEqual(painted(calls), [], JSON.stringify(d));
    assert.equal(l.hitTest(200, 100)?.id, "t", JSON.stringify(d));
    assert.equal(l.hitTest(100, 100)?.id, "t", JSON.stringify(d));
    if (d && typeof d === "object") assert.equal(l.handleAt(d, 100, 100), -1, JSON.stringify(d));
  }
  // The page's own drawing in progress has fewer points than its tool until the last click, and is drawn.
  const l = layer([]);
  l.temp = { id: "c", type: "channel", points: [{ time: 100, price: 100 }, { time: 300, price: 150 }] };
  const { ctx, calls } = context();
  l.draw(ctx, size);
  assert.ok(calls.stroke, "the channel in progress isn't drawn");
});

test("Remove all keeps locked drawings and those the page doesn't show", () => {
  const items = [
    trend(),
    trend({ id: "locked", locked: true }),
    trend({ id: "unlocked", locked: false }),
    trend({ id: "hidden", hidden: true }),
    { id: "x", type: "crossline", points: [{ time: 1, price: 2 }] },
    { id: "r1", type: "rect", points: [{ time: 1, price: 2 }] },
    null,
  ];
  assert.deepEqual(
    keptByRemoveAll(items).map((d) => d?.id ?? d),
    ["locked", "hidden", "x", "r1", null],
  );
});

test("a selected locked drawing has no handles", () => {
  for (const [more, handles] of [[{}, 2], [{ locked: false }, 2], [{ locked: true }, 0]]) {
    const d = trend(more);
    const l = layer([d]);
    l.selected = d;
    const { ctx, calls } = context();
    l.draw(ctx, size);
    assert.equal(calls.arc || 0, handles, JSON.stringify(more));
    assert.ok(calls.stroke, "the line isn't drawn");
  }
});

test("a locked drawing can't be dragged, and the chart pans instead", () => {
  assert.equal(draggable(trend()), true);
  assert.equal(draggable(trend({ locked: false })), true);
  assert.equal(draggable(trend({ locked: true })), false);
  assert.equal(draggable(trend({ locked: "yes" })), true); // only true locks, as the desktop reads it
  assert.equal(draggable(trend({ hidden: true })), false);
  assert.equal(draggable({ id: "x", type: "crossline", points: [{ time: 1, price: 2 }] }), false);
});

test("a handle's drag keeps the point's other keys", () => {
  const orig = trend({ points: [{ time: 100, price: 100, "x-unknown": { snap: "close" } }, { time: 300, price: 100 }] });
  const item = structuredClone(orig);
  draggedHandle(orig, item, 0, { time: 150, price: 120 });
  assert.deepEqual(item.points, [{ time: 150, price: 120, "x-unknown": { snap: "close" } }, { time: 300, price: 100 }]);
  assert.deepEqual(orig.points[0], { time: 100, price: 100, "x-unknown": { snap: "close" } });
});

test("a position's entry dragged past its target stops at it", () => {
  const drag = (d, price) => {
    const item = structuredClone(d);
    draggedHandle(d, item, 0, { time: 150, price });
    return item.points[0].price;
  };
  const l = long({ target: 130 });
  assert.equal(drag(l, 120), 120);
  assert.equal(drag(l, 140), 130);
  assert.equal(withRR(Object.assign(structuredClone(l), { points: [{ time: 150, price: 130 }, l.points[1]] })).rr, 0);
  const short = { type: "short", target: 80, points: [{ time: 100, price: 100 }, { time: 300, price: 110 }] };
  assert.equal(drag(short, 90), 90);
  assert.equal(drag(short, 70), 80);
  // Without a target, the target follows rr and the entry goes where it is dragged.
  assert.equal(drag(long(), 140), 140);
  // The stop's handle and other drawings aren't held.
  const item = structuredClone(l);
  draggedHandle(l, item, 1, { time: 300, price: 150 });
  assert.equal(item.points[1].price, 150);
  assert.equal(drag(trend({ target: 50 }), 140), 140);
});

test("a drawing that isn't a position keeps its own target", () => {
  const orig = trend({ target: 5 });
  const item = trend({ target: 5, points: [{ time: 150, price: 102 }, { time: 350, price: 102 }] });
  movedPosition(orig, item);
  assert.equal(item.target, 5);
});

test("a body drag moves a position by the entry's price change", () => {
  // TradingView (measurements 25.1): the entry moves with the pointer, and the stop and target keep their
  // price distance from it, also on a log scale. priceAt here is a log scale's: up by a factor of 1.5733.
  const priceAt = (p) => p * 1.5733;
  const orig = long({ target: 130.3, rr: 3.03 });
  const item = structuredClone(orig);
  draggedBody(orig, item, [160, 360], priceAt);
  const delta = 100 * 1.5733 - 100;
  assert.deepEqual(item.points, [{ time: 160, price: 100 + delta }, { time: 360, price: 90 + delta }]);
  assert.equal(item.target, 130.3 + delta);
  // A point whose bar has no time stays where it was.
  const kept = structuredClone(orig);
  draggedBody(orig, kept, [160, null], (p) => p + 5);
  assert.deepEqual(kept.points, [{ time: 160, price: 105 }, { time: 300, price: 90 }]);
  // An entry the scale can't move leaves the position as it was.
  const stuck = structuredClone(orig);
  draggedBody(orig, stuck, [160, 360], () => null);
  assert.deepEqual(stuck, orig);
});

test("a body drag moves a line's points by the same distance on screen", () => {
  // TradingView (measurements 25.1): on a log scale both points of a Trendline were multiplied by 1.5733,
  // 25,792.09 to 40,577.20 and 100,432.24 to 158,004.21, so the ratio of their prices held. priceAt is
  // that log scale's: the first point's measured move, as a factor.
  const k = 40577.2 / 25792.09;
  const orig = trend({ points: [{ time: 100, price: 25792.09 }, { time: 300, price: 100432.24 }] });
  const item = structuredClone(orig);
  draggedBody(orig, item, [160, 360], (p) => p * k);
  assert.deepEqual(item.points.map((p) => p.time), [160, 360]);
  assert.equal(item.points[0].price, 40577.2);
  assert.ok(Math.abs(item.points[1].price - 158004.21) < 0.02, `the second point at ${item.points[1].price}`);
  // A point the scale can't move, or whose bar has no time, stays where it was.
  const kept = structuredClone(orig);
  draggedBody(orig, kept, [160, 360], (p) => (p > 50000 ? null : p + 1));
  assert.deepEqual(kept.points, [{ time: 160, price: 25793.09 }, { time: 300, price: 100432.24 }]);
});

test("a position's target zone can be clicked however far its target is", () => {
  const l = layer([long({ target: 300 })]);
  assert.equal(l.hitTest(200, 250)?.id, "l");
  assert.equal(l.hitTest(200, 400), null);
  const s = layer([{ id: "s", type: "short", target: -100, points: [{ time: 100, price: 100 }, { time: 300, price: 110 }] }]);
  assert.equal(s.hitTest(200, -50)?.id, "s");
  // Without a target, the zone of rr's target.
  assert.equal(layer([long({ rr: 10 })]).hitTest(200, 190)?.id, "l");
});

test("a drawing with pane is kept and not drawn", async () => {
  const { drawingsToSave } = await import("../js/persist.js");
  const d = trend({ pane: "r1" });
  assert.equal(isShown(d), false);
  const l = layer([d]);
  l.selected = d;
  const { ctx, calls } = context();
  l.draw(ctx, size);
  assert.deepEqual(painted(calls), []);
  assert.equal(l.hitTest(200, 100), null);
  assert.deepEqual(drawingsToSave([d]), [d]);
  // The fixture's drawing in RSI's pane too; an empty pane, or one that isn't a string, is the price pane.
  const fromFile = fixture().find((x) => x.id === "v2pan0001");
  assert.equal(fromFile.pane, "r1");
  assert.equal(isShown(fromFile), false);
  assert.equal(isShown(trend({ pane: "" })), true);
  assert.equal(isShown(trend({ pane: 3 })), true);
});

test("a Fib whose trend line the app hid still draws its levels in its colour", () => {
  const d = {
    id: "f", type: "fib", color: "rgba(255, 0, 0, 0.5)",
    points: [{ time: 100, price: 200 }, { time: 300, price: 100 }],
    style: { trendLine: false, levels: [{ value: 0.5, color: "#4caf50", visible: true }] },
  };
  const { ctx, calls, texts } = context();
  layer([d]).drawOne(ctx, size, d, false);
  assert.equal(texts.filter((t) => / \(/.test(t)).length, 8, texts.join(" | "));
  assert.ok(calls.stroke >= 9, `${calls.stroke} strokes`);
  assert.equal(ctx.strokeStyle, "rgba(255, 0, 0, 0.5)");
});

// A Text the Go app wrote that nobody could have typed with prompt(): 5,000 characters, forty lines, a tab,
// an emoji, letters written right to left. The browser draws it with its one fillText, unchanged, and keeps it.
test("a long text of several lines is drawn with one fillText", () => {
  let text = "";
  for (let i = 0; text.length < 5000; i++) {
    text += "line\t😀 שלום مرحبا ";
    if (i % 3 === 2 && text.split("\n").length < 40) text += "\n";
  }
  const d = { id: "x", type: "text", points: [{ time: 100, price: 100 }], text, color: "#2962ff", style: { textColor: "#2962ff" } };
  const { ctx, calls, texts } = context();
  layer([d]).drawOne(ctx, size, d, false);
  assert.equal(calls.fillText, 1);
  assert.equal(texts[0], text);
  assert.equal(d.text, text);
});

// The desktop app's Background check box saves style.fillVisible: false. The fill of a rectangle, a channel
// and a measure isn't drawn then, and the outline is.
test("a drawing with fillVisible false is drawn without its fill", () => {
  const pts = [{ time: 100, price: 200 }, { time: 300, price: 100 }];
  for (const [type, points, fillCall] of [
    ["rect", pts, "fillRect"],
    ["measure", pts, "fillRect"],
    ["channel", [...pts, { time: 100, price: 150 }], "fill"],
  ]) {
    const on = context();
    layer([]).drawOne(on.ctx, size, { id: "a", type, points }, false);
    assert.ok(on.calls[fillCall] >= 1, `${type} draws its fill`);
    const off = context();
    layer([]).drawOne(off.ctx, size, { id: "a", type, points, style: { fillVisible: false } }, false);
    assert.equal((off.calls[fillCall] || 0), on.calls[fillCall] - 1, `${type} without its fill`);
    assert.ok(off.calls.stroke || off.calls.strokeRect, `${type} keeps its outline`);
  }
});

test("a body drag moves a position's target when the drag's start has only points and a target", () => {
  // chart.js keeps `{ target, points }` of the drawing before the drag, with no type: the position is
  // told by the drawing that moves.
  const item = long({ target: 130.3, rr: 3.03 });
  const orig = { target: item.target, points: item.points.map((p) => ({ ...p })) };
  draggedBody(orig, item, [160, 360], (p) => p - 20);
  assert.deepEqual(item.points, [{ time: 160, price: 80 }, { time: 360, price: 70 }]);
  assert.ok(Math.abs(item.target - 110.3) < 1e-9, `the target is ${item.target}`);
});

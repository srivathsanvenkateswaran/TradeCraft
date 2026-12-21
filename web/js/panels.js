// Side panel (watchlist, alerts, calendar) and bottom panel (tester, screener, heatmap, paper, editor).
import {
  api,
  download,
  esc,
  fmtPrice,
  fmtPct,
  fmtNum,
  ticker,
  exchange,
} from "./api.js";
import { INDICATORS, BY_ID, registerIndicator } from "../lib/indicators.js";
import { mountPtqCheck, renderPtqTab } from "./ptq.js";
import { renderNews, renderSeasonals, renderFinancials } from "./research.js";
import { mountQuantChecks } from "./quantui.js";
import { makeResizable, LIMITS } from "./resize.js";
import { addSymbol, listSymbols, moveSymbol, shownLists } from "./watchlist.js";
import { activityLog, addsToOld, analytics, applyFill, balanceHistory, cancelIfAddsToOld, dropOrders, dropPrice, exactQty, knownOrders, refusesOpening, tradable, partialQty, pointValue, POSITION_LINE, qtyText, summary, syncBrackets, termsOf, toBalance, tradeLines, trades } from "./paper.js";
import { drawTradeLines } from "./tradelines.js";
import { placeOrder } from "./paperclient.js";
import { TRIGGER_LABEL, createBody, toggleBody } from "./alertsbody.js";
import {
  backtest,
  tradesCsv,
  EXAMPLE_STRATEGIES,
  OPS,
  magnifierTf,
} from "../lib/backtest.js";
import { parseTf } from "../lib/series.js";

const $ = (s, el = document) => el.querySelector(s);
const LW = window.LightweightCharts;
const css = (n) =>
  getComputedStyle(document.documentElement).getPropertyValue(n).trim();


// ---------- operand picker (shared by tester, alerts, screener scans) ----------
const PRICE = [
  "close",
  "open",
  "high",
  "low",
  "volume",
  "hl2",
  "hlc3",
  "ohlc4",
];
const OP_LABEL = {
  ">": "is above",
  "<": "is below",
  ">=": "is at or above",
  "<=": "is at or below",
  crossesAbove: "crosses above",
  crossesBelow: "crosses below",
  crosses: "crosses",
};
const outputsOf = (def) => [
  ...def.outputs.map((o) => o.key),
  ...(def.id === "supertrend" ? ["direction"] : []),
];
const mainInput = (def) =>
  (def.inputs || []).find((i) => i.type === "int" || i.type === "float");

// webhookAnswer is what the host's test of a webhook says. A webhook's redirect isn't followed, so the
// address it leads to is the one to set.
export const webhookAnswer = (r) =>
  r.ok
    ? "Test message sent."
    : r.redirectsTo
      ? `The webhook redirects to ${r.redirectsTo} (HTTP ${r.status}), and redirects aren't followed. Use that address instead.`
      : `Webhook replied HTTP ${r.status}`;

export function operandHtml(o) {
  const val =
    o.kind === "line"
      ? "l"
      : o.kind === "value"
        ? "v"
        : o.kind === "price"
          ? `p:${o.field}`
          : `i:${o.id}`;
  const opts = [
    o.kind === "line" ? `<option value="l" selected>${esc(o.label || "Drawn line")}</option>` : "",
    `<optgroup label="Price">${PRICE.map((f) => `<option value="p:${f}" ${val === `p:${f}` ? "selected" : ""}>${f === "close" ? "Price (close)" : f}</option>`).join("")}</optgroup>`,
    `<option value="v" ${val === "v" ? "selected" : ""}>Value</option>`,
    `<optgroup label="Indicators">${INDICATORS.filter((d) => d.outputs.length)
      .map(
        (d) =>
          `<option value="i:${esc(d.id)}" ${val === `i:${d.id}` ? "selected" : ""}>${esc(d.name)}</option>`,
      )
      .join("")}</optgroup>`,
  ].join("");
  let extra = "";
  if (o.kind === "value")
    extra = `<input class="num" data-v type="number" step="any" value="${esc(o.v ?? 0)}">`;
  if (o.kind === "ind") {
    const def = BY_ID[o.id];
    const mi = def && mainInput(def);
    if (mi)
      extra += `<input class="num" data-p="${esc(mi.key)}" type="number" step="any" title="${esc(mi.label)}" value="${esc(o.params?.[mi.key] ?? mi.default)}">`;
    const outs = def ? outputsOf(def) : [];
    if (outs.length > 1)
      extra += `<select data-out>${outs.map((k) => `<option ${k === o.output ? "selected" : ""}>${esc(k)}</option>`).join("")}</select>`;
  }
  const lineData = o.kind === "line" ? ` data-line="${esc(JSON.stringify(o.line))}" data-label="${esc(o.label || "Drawn line")}"` : "";
  return `<span class="operand"${lineData}><select data-kind>${opts}</select>${extra}</span>`;
}

function readOperand(span) {
  const k = span.querySelector("[data-kind]").value;
  if (k === "l") return { kind: "line", line: JSON.parse(span.dataset.line), label: span.dataset.label };
  if (k === "v")
    return {
      kind: "value",
      v: Number(span.querySelector("[data-v]")?.value || 0),
    };
  if (k.startsWith("p:")) return { kind: "price", field: k.slice(2) };
  const id = k.slice(2),
    def = BY_ID[id];
  const params = {};
  const p = span.querySelector("[data-p]");
  if (p) params[p.dataset.p] = Number(p.value);
  return {
    kind: "ind",
    id,
    params,
    output: span.querySelector("[data-out]")?.value || outputsOf(def)[0],
  };
}

function ruleHtml(r) {
  return `<div class="rule">${operandHtml(r.left)}<select data-op>${OPS.map((o) => `<option value="${o}" ${o === r.op ? "selected" : ""}>${OP_LABEL[o]}</option>`).join("")}</select>${operandHtml(r.right)}<button class="x" title="Remove">&times;</button></div>`;
}

function bindRules(container, onChange = () => {}) {
  container.addEventListener("change", (e) => {
    const span = e.target.closest(".operand");
    if (span && e.target.matches("[data-kind]")) {
      const k = e.target.value;
      const o =
        k === "v"
          ? { kind: "value", v: 0 }
          : k.startsWith("p:")
            ? { kind: "price", field: k.slice(2) }
            : {
                kind: "ind",
                id: k.slice(2),
                params: {},
                output: outputsOf(BY_ID[k.slice(2)])[0],
              };
      span.outerHTML = operandHtml(o);
    }
    onChange();
  });
  container.addEventListener("click", (e) => {
    if (e.target.matches(".rule .x")) {
      e.target.closest(".rule").remove();
      onChange();
    }
  });
}

const readRules = (container) =>
  [...container.querySelectorAll(".rule")].map((r) => {
    const ops = r.querySelectorAll(".operand");
    return {
      left: readOperand(ops[0]),
      op: r.querySelector("[data-op]").value,
      right: readOperand(ops[1]),
    };
  });

function compileRules(groups) {
  const indicators = {};
  const ref = (o) => {
    if (o.kind === "line") return { line: o.line };
    if (o.kind === "value") return Number(o.v);
    if (o.kind === "price") return o.field;
    const key = `${o.id}_${Object.values(o.params || {}).join("_")}`.replace(
      /[^a-z0-9_]/gi,
      "_",
    );
    indicators[key] = { id: o.id, params: o.params || {} };
    return `${key}.${o.output}`;
  };
  const out = { indicators };
  for (const [name, rules] of Object.entries(groups))
    out[name] = rules.map((r) => ({
      left: ref(r.left),
      op: r.op,
      right: ref(r.right),
    }));
  return out;
}

function toOperand(x, indicators) {
  if (x && typeof x === "object" && x.line) return { kind: "line", line: x.line, label: "Drawn line" };
  if (typeof x === "number") return { kind: "value", v: x };
  if (PRICE.includes(x)) return { kind: "price", field: x };
  const [k, out] = String(x).split(".");
  const s = indicators[k];
  const def = BY_ID[s?.id];
  if (!def) return { kind: "value", v: 0 };
  return {
    kind: "ind",
    id: s.id,
    params: { ...(s.params || {}) },
    output: out || s.output || outputsOf(def)[0],
  };
}

const defaultRule = () => ({
  left: { kind: "price", field: "close" },
  op: "crossesAbove",
  right: { kind: "ind", id: "ema", params: { length: 50 }, output: "value" },
});

// ==========================================================================================
export function initPanels(app) {
  const side = $("#sideBody"),
    bottom = $("#bottomBody"),
    bottomEl = $("#bottom");
  let sideTab = "watchlist",
    bottomTab = "tester";
  const P = {};
  const redraw = () => { if (bottomTab === "heatmap" && !bottomEl.classList.contains("collapsed")) drawHeatmap(); };
  makeResizable(bottomEl, bottomEl.parentElement, { axis: "y", key: "qt-bottom-height", limits: LIMITS.bottom, onResize: redraw });
  makeResizable($(".side"), $(".main"), { axis: "x", key: "qt-side-width", limits: LIMITS.side });

  // ---------- tabs ----------
  $("#sideTabs").onclick = (e) => {
    const t = e.target.dataset.tab;
    if (t) showSide(t);
  };
  $("#bottomTabs").onclick = (e) => {
    const t = e.target.closest("[data-tab]")?.dataset.tab;
    if (t) showBottom(t, true);
  };
  $("#bottomToggle").onclick = () => {
    bottomEl.classList.toggle("collapsed");
    if (!bottomEl.classList.contains("collapsed")) renderBottom();
  };

  function showSide(t) {
    sideTab = t;
    document
      .querySelectorAll("#sideTabs button")
      .forEach((b) => b.classList.toggle("active", b.dataset.tab === t));
    renderSide();
  }
  function showBottom(t, toggle = false) {
    if (
      toggle &&
      t === bottomTab &&
      !bottomEl.classList.contains("collapsed")
    ) {
      bottomEl.classList.add("collapsed");
      return;
    }
    bottomTab = t;
    bottomEl.classList.remove("collapsed");
    document
      .querySelectorAll("#bottomTabs [data-tab]")
      .forEach((b) => b.classList.toggle("active", b.dataset.tab === t));
    renderBottom();
  }
  const renderSide = () =>
    ({
      watchlist: renderWatchlist,
      alerts: renderAlerts,
      calendar: renderCalendar,
      news: () => renderNews(side, app),
    })[sideTab]();
  const renderBottom = () => {
    if (!bottomEl.classList.contains("collapsed"))
      ({
        tester: renderTester,
        screener: renderScreener,
        heatmap: renderHeatmap,
        seasonals: () => renderSeasonals(bottom, app),
        financials: () => renderFinancials(bottom, app),
        paper: renderPaper,
        editor: renderEditor,
        ptq: () => renderPtqTab(bottom, app),
      })[bottomTab]();
  };

  // ======================= WATCHLIST =======================
  let quotes = {};
  const showAll = () => !!app.state.watchlistShowAll;
  function renderWatchlist() {
    const names = Object.keys(app.state.watchlists);
    side.innerHTML = `<div class="wl-head"><select class="in" id="wlSel"><option value="" ${showAll() ? "selected" : ""}>All lists</option>${names.map((n) => `<option ${!showAll() && n === app.state.activeWatchlist ? "selected" : ""}>${esc(n)}</option>`).join("")}</select><button class="btn small" id="wlNew" title="New list">+ List</button><button class="btn small" id="wlDel" title="Delete this list">Delete</button></div>
      <div style="padding:8px"><input class="in" id="wlAdd" placeholder="Add symbol to ${esc(app.state.activeWatchlist)} (Enter)" style="width:100%"></div><div id="wlRows"></div>`;
    $("#wlSel").onchange = (e) => {
      app.state.watchlistShowAll = !e.target.value;
      if (e.target.value) app.state.activeWatchlist = e.target.value;
      app.persist();
      renderWatchlist();
      refreshQuotes();
    };
    $("#wlNew").onclick = () => {
      const n = prompt("Name for the new list:");
      if (!n || app.state.watchlists[n]) return;
      app.state.watchlists[n] = [];
      app.state.activeWatchlist = n;
      app.persist();
      renderWatchlist();
    };
    $("#wlDel").onclick = () => {
      if (names.length < 2) return app.toast("Keep at least one list.");
      if (!confirm(`Delete the list "${app.state.activeWatchlist}"?`)) return;
      delete app.state.watchlists[app.state.activeWatchlist];
      app.state.activeWatchlist = Object.keys(app.state.watchlists)[0];
      app.persist();
      renderWatchlist();
    };
    $("#wlAdd").onkeydown = async (e) => {
      if (e.key !== "Enter" || !e.target.value.trim()) return;
      try {
        const r = await api.get(
          `/api/resolve?symbol=${encodeURIComponent(e.target.value.trim())}`,
        );
        addSymbol(app.state, r.id);
        e.target.value = "";
        app.persist();
        drawRows();
        refreshQuotes();
      } catch (err) {
        app.toast(err.message, "err");
      }
    };
    const rows = $("#wlRows");
    rows.onclick = (e) => {
      const head = e.target.closest(".wl-list-head");
      if (head) {
        app.state.activeWatchlist = head.dataset.list;
        app.persist();
        return renderWatchlist();
      }
      const row = e.target.closest(".wl-row");
      if (!row) return;
      if (e.target.closest(".x")) {
        const l = row.dataset.list;
        app.state.watchlists[l] = app.state.watchlists[l].filter((s) => s !== row.dataset.sym);
        app.persist();
        return drawRows();
      }
      app.setSymbol(row.dataset.sym);
    };
    // Drag a row to reorder it, or onto another list (in "All lists") to move it there.
    let dragged = null;
    const clearMarks = () => rows.querySelectorAll(".drop-before,.drop-after,.drop-into").forEach((el) => el.classList.remove("drop-before", "drop-after", "drop-into"));
    const target = (e) => {
      const row = e.target.closest(".wl-row");
      if (row) {
        const r = row.getBoundingClientRect();
        const after = e.clientY > r.top + r.height / 2;
        const next = after ? row.nextElementSibling : row;
        return { el: row, cls: after ? "drop-after" : "drop-before", list: row.dataset.list, before: next?.classList.contains("wl-row") ? next.dataset.sym : undefined };
      }
      const sec = e.target.closest(".wl-list");
      return sec && { el: sec, cls: "drop-into", list: sec.dataset.list };
    };
    rows.ondragstart = (e) => {
      const row = e.target.closest(".wl-row");
      if (!row) return;
      dragged = { sym: row.dataset.sym, list: row.dataset.list };
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", row.dataset.sym);
      row.classList.add("dragging");
    };
    rows.ondragover = (e) => {
      const t = dragged && target(e);
      if (!t) return;
      e.preventDefault();
      clearMarks();
      t.el.classList.add(t.cls);
    };
    rows.ondragleave = (e) => { if (!rows.contains(e.relatedTarget)) clearMarks(); };
    rows.ondrop = (e) => {
      const t = dragged && target(e);
      clearMarks();
      if (!t) return;
      e.preventDefault();
      if (moveSymbol(app.state.watchlists, dragged.list, dragged.sym, t.list, t.before)) {
        app.persist();
        drawRows();
      }
    };
    rows.ondragend = () => { dragged = null; clearMarks(); rows.querySelector(".dragging")?.classList.remove("dragging"); };
    drawRows();
  }
  function drawRows() {
    const box = $("#wlRows");
    if (!box) return;
    const cur = app.active?.cfg.symbol;
    const row = (s, l) => {
      const q = quotes[s] || {};
      // Outside regular hours the row is the regular session's close and change, as tradingview.com's is; the
      // trade after the close (or before the open) is q.extPrice, which only paper trading uses.
      const live = q.extPrice ? q.price : (app.prices[s] ?? q.price);
      return `<div class="wl-row ${s === cur ? "current" : ""}" draggable="true" data-sym="${esc(s)}" data-list="${esc(l)}" title="Drag to reorder"><span class="sym">${esc(ticker(s))}${marketDot(q)} <span class="ex">${esc(exchange(s))}</span></span><span class="px">${fmtPrice(live, s)}</span><span class="chg ${q.changePct >= 0 ? "up" : "down"}">${fmtPct(q.changePct)}</span><button class="x" title="Remove"><svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18"/></svg></button></div>`;
    };
    const lists = app.state.watchlists;
    box.innerHTML = shownLists(lists, app.state.activeWatchlist, showAll())
      .map((l) => {
        const head = showAll() ? `<div class="wl-list-head ${l === app.state.activeWatchlist ? "active" : ""}" data-list="${esc(l)}" title="Add new symbols to this list">${esc(l)} <span class="muted">${esc(listSymbols(lists[l]).length)}</span></div>` : "";
        const body = listSymbols(lists[l]).map((s) => row(s, l)).join("") || `<div class="pad hint-text">${showAll() ? "Empty. Drag a symbol here." : "Empty list. Add a symbol above."}</div>`;
        return `<div class="wl-list" data-list="${esc(l)}">${head}${body}</div>`;
      })
      .join("");
  }
  // marketDot is tradingview.com's dot after a symbol whose market is in its pre- or post-market hours: orange
  // before the open, blue after the close. A market that is closed has none.
  function marketDot(q) {
    if (!q.extPrice || /closed/i.test(String(q.status || ""))) return "";
    const pre = q.session === "pre";
    return `<span class="mkt-dot ${pre ? "pre" : "post"}" title="${pre ? "Pre-market" : "Post-market"}"></span>`;
  }
  async function refreshQuotes() {
    const shown = shownLists(app.state.watchlists, app.state.activeWatchlist, showAll()).flatMap((l) => listSymbols(app.state.watchlists[l]));
    const syms = [...new Set([...shown, ...paperSymbols()])];
    if (!syms.length) return;
    try {
      const q = await api.quotes(syms);
      Object.assign(quotes, q);
      for (const [s, v] of Object.entries(q))
        if (v.price) app.onPrice(s, v.extPrice || v.price); // the last trade, in any session: paper trading's price
      if (sideTab === "watchlist") drawRows();
    } catch {
      /* offline */
    }
  }
  setInterval(refreshQuotes, 5000);
  refreshQuotes();

  // ======================= ALERTS =======================
  async function renderAlerts() {
    side.innerHTML =
      '<div class="pad row-flex"><button class="btn primary" id="alNew">New alert</button><button class="btn" id="alPerm">Desktop notifications</button></div><div id="alList"></div><h4 class="pad" style="margin:0;padding-bottom:0">Recent</h4><div id="alLog"></div>';
    $("#alNew").onclick = () => openAlertDialog();
    const perm = $("#alPerm");
    if (!("Notification" in window) || Notification.permission === "granted")
      perm.remove();
    else
      perm.onclick = () =>
        Notification.requestPermission().then(() => renderAlerts());
    let list = [],
      log = [];
    try {
      [list, log] = await Promise.all([
        api.get("/api/alerts"),
        api.get("/api/alerts/log"),
      ]);
    } catch {
      /* server down */
    }
    $("#alList").innerHTML =
      list
        .map(
          (a) =>
            `<div class="card" data-id="${esc(a.id)}"><div class="top"><div><b>${a.watchlist ? `Watchlist: ${esc(a.watchlist)}` : esc(ticker(a.symbol))}</b> <span class="muted">${esc(a.tf)}</span><div>${esc(describeAlert(a))}</div><div class="sub">${a.active ? "Active" : "Stopped"} · ${TRIGGER_LABEL[a.trigger] || esc(a.trigger)}${a.webhook ? " · webhook" : ""}${a.fired ? ` · fired ${esc(a.fired)}x` : ""}</div></div><div class="row-flex" style="flex-wrap:nowrap"><button class="btn small" data-act="toggle">${a.active ? "Stop" : "Restart"}</button><button class="btn small danger" data-act="del">Delete</button></div></div></div>`,
        )
        .join("") ||
      '<div class="pad hint-text">No alerts yet. They run inside the app, so they keep firing with this tab closed as long as the app is running.</div>';
    $("#alLog").innerHTML =
      log
        .slice(0, 30)
        .map(
          (e) =>
            `<div class="card"><div>${esc(e.text)}</div><div class="sub">${new Date(e.at).toLocaleString()}${e.webhook ? ` · webhook ${esc(e.webhook)}` : ""}</div></div>`,
        )
        .join("") || '<div class="pad hint-text">Nothing has fired yet.</div>';
    $("#alList").onclick = async (e) => {
      const btn = e.target.closest("[data-act]");
      if (!btn) return;
      const id = btn.closest("[data-id]").dataset.id;
      const a = list.find((x) => String(x.id) === id);
      if (btn.dataset.act === "del") await api.del(`/api/alerts/${encodeURIComponent(id)}`);
      if (btn.dataset.act === "toggle")
        await api.patch(`/api/alerts/${encodeURIComponent(id)}`, toggleBody(a));
      renderAlerts();
    };
  }
  function describeAlert(a) {
    if (a.message) return a.message;
    const name = (x) => {
      if (typeof x === "number") return fmtPrice(x);
      if (PRICE.includes(x)) return x === "close" ? "Price" : x;
      const [k, out] = String(x).split(".");
      const s = a.indicators?.[k];
      const def = BY_ID[s?.id];
      return def
        ? `${def.name.replace(/ \(.*\)$/, "")} ${Object.values(s.params || {}).join(" ")}${out && outputsOf(def).length > 1 ? ` ${out}` : ""}`
        : x;
    };
    const conds = a.conditions?.length ? a.conditions : [{ left: a.left, op: a.op, right: a.right }];
    const nm = (x) => (x && typeof x === "object" && x.line ? "your drawn line" : name(x));
    return conds.map((c) => `${nm(c.left)} ${OP_LABEL[c.op] || c.op} ${nm(c.right)}`).join(a.match === "any" ? " or " : " and ");
  }
  function openAlertDialog(preset = {}) {
    const p = app.active;
    const price = p?.shown.at(-1)?.close ?? 0;
    const rules = preset.rules || [preset.rule || {
      left: { kind: "price", field: "close" },
      op: "crossesAbove",
      right: { kind: "value", v: Number(price.toPrecision(6)) },
    }];
    const card = app.modal(
      "Create alert",
      `<div class="form-grid"><label class="field">Symbol<input id="aSym" value="${esc(preset.symbol || p?.cfg.symbol || "")}"></label><label class="field">Check<select id="aScope"><option value="">Just this symbol</option>${Object.keys(app.state.watchlists || {}).map((n) => `<option value="${esc(n)}">Every symbol on ${esc(n)}</option>`).join("")}</select></label><label class="field">Timeframe<input id="aTf" value="${esc(p?.cfg.tf || "1h")}"></label></div>
      <h4>Conditions</h4><div class="rules" id="aRule">${rules.map(ruleHtml).join("")}</div>
      <div class="row-flex"><button class="btn small" id="aAdd">+ Condition</button><label class="field" style="flex-direction:row;align-items:center;gap:6px">Fire when<select id="aMatch"><option value="all">all are true</option><option value="any">any is true</option></select></label><span class="hint-text">Up to 5.</span></div>
      <div class="form-grid"><label class="field">Trigger<select id="aTrig"><option value="once">Only once</option><option value="oncePerBar">Once per bar</option><option value="oncePerBarClose">Once per bar close</option><option value="oncePerMinute">Once per minute</option></select></label><label class="field">Message (optional)<input id="aMsg" placeholder="BTC broke out"></label></div>
      <h4>Also send to (optional)</h4><div class="row-flex"><input class="in" id="aHook" placeholder="Discord, Slack or Telegram webhook URL" style="flex:1"><button class="btn" id="aTest">Test</button></div>
      <p class="hint-text">Telegram: https://api.telegram.org/bot&lt;token&gt;/sendMessage?chat_id=&lt;your id&gt;. Alerts are checked every 15 seconds while the app runs.</p>`,
      {
        foot: '<button class="btn primary" id="aOk">Create alert</button>',
        wide: true,
      },
    );
    bindRules(card.querySelector("#aRule"));
    card.querySelector("#aAdd").onclick = () => {
      const box = card.querySelector("#aRule");
      if (box.querySelectorAll(".rule").length >= 5) return app.toast("An alert can have up to 5 conditions.");
      box.insertAdjacentHTML("beforeend", ruleHtml({ left: { kind: "price", field: "close" }, op: ">", right: { kind: "value", v: Number(price.toPrecision(6)) } }));
    };
    card.querySelector("#aTest").onclick = async () => {
      try {
        const r = await api.post("/api/webhook-test", {
          url: card.querySelector("#aHook").value.trim(),
        });
        app.toast(
          webhookAnswer(r),
          r.ok ? "" : "err",
        );
      } catch (e) {
        app.toast(e.message, "err");
      }
    };
    card.querySelector("#aOk").onclick = async () => {
      const rs = readRules(card.querySelector("#aRule"));
      if (!rs.length) return app.toast("Add a condition.", "err");
      const c = compileRules({ rules: rs });
      try {
        const watchlist = card.querySelector("#aScope").value;
        await api.post("/api/alerts", createBody({
          symbol: card.querySelector("#aSym").value.trim(),
          watchlist,
          tf: card.querySelector("#aTf").value.trim(),
          match: card.querySelector("#aMatch").value,
          trigger: card.querySelector("#aTrig").value,
          message: card.querySelector("#aMsg").value.trim(),
          webhook: card.querySelector("#aHook").value.trim(),
        }, c));
        app.closeModal();
        app.toast("Alert created.");
        if ("Notification" in window && Notification.permission === "default")
          Notification.requestPermission();
        showSide("alerts");
      } catch (e) {
        app.toast(e.message, "err");
      }
    };
  }

  // ======================= CALENDAR =======================
  let calFilter = "High", calView = "economic", calMine = false;
  async function renderCalendar() {
    side.innerHTML = `<div class="pad row-flex"><select class="in" id="calV"><option value="economic">Economic</option><option value="earnings">Earnings</option><option value="dividends">Dividends</option></select><span class="spacer"></span>${
      calView === "economic"
        ? '<select class="in" id="calF"><option value="all">All</option><option value="Medium">Medium + high</option><option value="High">High impact</option></select>'
        : `<label class="hint-text"><input type="checkbox" id="calMine" ${calMine ? "checked" : ""}> My watchlists</label>`
    }</div><div id="calList" class="pad hint-text">Loading…</div>`;
    $("#calV").value = calView;
    $("#calV").onchange = (e) => { calView = e.target.value; renderCalendar(); };
    if ($("#calF")) { $("#calF").value = calFilter; $("#calF").onchange = (e) => { calFilter = e.target.value; renderCalendar(); }; }
    if ($("#calMine")) $("#calMine").onchange = (e) => { calMine = e.target.checked; renderCalendar(); };
    const list = $("#calList");
    const dayHead = (label) => `<h4 class="pad" style="margin:0;padding-bottom:0">${esc(label)}</h4>`;
    const fmtDay = (iso) => new Date(`${iso}T12:00:00Z`).toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "short" });
    const mine = new Set(Object.values(app.state.watchlists || {}).flat());
    try {
      if (calView === "economic") {
        const rows = await api.get("/api/calendar");
        const keep = (r) => calFilter === "all" || r.impact === "High" || (calFilter === "Medium" && r.impact === "Medium");
        let day = "";
        list.className = "";
        list.innerHTML = rows.filter(keep).map((r) => {
          const d = new Date(r.date);
          const label = d.toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "short" });
          const head = label !== day ? dayHead((day = label)) : "";
          return `${head}<div class="card"><div class="top"><span><b>${esc(r.country)}</b> ${esc(r.title)}</span><span class="impact-${esc(r.impact)}">${esc(r.impact)}</span></div><div class="sub">${d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}${r.forecast ? ` · forecast ${esc(r.forecast)}` : ""}${r.previous ? ` · previous ${esc(r.previous)}` : ""}</div></div>`;
        }).join("") || '<div class="pad hint-text">Nothing at this impact level this week.</div>';
        return;
      }
      const rows = (await api.get(`/api/${calView}?days=5`)).filter((r) => !calMine || mine.has(r.symbol));
      rows.sort((x, y) => x.date.localeCompare(y.date) || (mine.has(y.symbol) - mine.has(x.symbol)) || (y.marketCap || 0) - (x.marketCap || 0));
      let day = "";
      list.className = "";
      list.innerHTML = rows.slice(0, 250).map((r) => {
        const head = r.date !== day ? dayHead(fmtDay((day = r.date))) : "";
        const star = mine.has(r.symbol) ? ' <span class="up" title="On your watchlist">●</span>' : "";
        const sub = calView === "earnings"
          ? `${esc(r.when)}${r.epsForecast ? ` · EPS forecast ${esc(r.epsForecast)}` : ""}${r.lastYearEps ? ` · last year ${esc(r.lastYearEps)}` : ""}${r.marketCap ? ` · cap ${fmtNum(r.marketCap)}` : ""}`
          : `${r.amount != null ? `${fmtPrice(r.amount)} a share` : ""}${r.payDate ? ` · paid ${esc(r.payDate)}` : ""}${r.annual ? ` · ${fmtPrice(r.annual)} a year` : ""}`;
        return `${head}<div class="card cal-row" data-sym="${esc(r.symbol)}" style="cursor:pointer"><div class="top"><span><b>${esc(r.ticker)}</b>${star} <span class="muted">${esc((r.name || "").slice(0, 34))}</span></span></div><div class="sub">${sub}</div></div>`;
      }).join("") || `<div class="pad hint-text">${calMine ? "None of your watchlist symbols in the next five trading days." : "Nothing listed for the next five trading days."}</div>`;
      list.onclick = (e) => { const row = e.target.closest(".cal-row"); if (row) app.setSymbol(row.dataset.sym); };
    } catch (e) {
      list.textContent = `Calendar unavailable: ${e.message}`;
    }
  }

  // ======================= STRATEGY TESTER =======================
  let lastResult = null,
    equityChart = null;
  const tState = {
    groups: null,
    settings: {
      direction: "long",
      stopLossPct: 0,
      takeProfitPct: 0,
      trailingStopPct: 0,
      exitMatch: "all",
      maxBarsInTrade: 0,
      initialCapital: 100000,
      positionPct: 100,
      feePct: 0,
      slippagePct: 0,
      spreadPct: 0,
      intrabar: "worst",
    },
  };
  // A strategy saved before settingsVersion 2 ran at 10,000 of capital, 0.1 % commission and 0.05 % slippage
  // where it had none of its own (the defaults then, which the desktop app didn't write); it keeps them. A
  // strategy saved from now on carries settingsVersion and its money settings.
  const keepOldCosts = (s) =>
    s.settingsVersion != null
      ? s
      : { initialCapital: 10000, feePct: 0.1, slippagePct: 0.05, ...s, settingsVersion: 2 };
  // Imported strategies are text from anywhere: settings come back as plain numbers or a known option.
  const cleanSetting = (k, v) =>
    k === "intrabar" ? (["worst", "ohlc", "magnifier"].includes(v) ? v : "worst") : Number(v) || 0;
  function strategyToUi(s) {
    const ind = s.indicators || {};
    const g = (k) =>
      (s[k] || []).map((r) => ({
        left: toOperand(r.left, ind),
        op: r.op,
        right: toOperand(r.right, ind),
      }));
    tState.groups = {
      entryLong: g("entryLong"),
      exitLong: g("exitLong"),
      entryShort: g("entryShort"),
      exitShort: g("exitShort"),
    };
    for (const k of ["stopLossPct", "takeProfitPct", "trailingStopPct", "maxBarsInTrade"])
      tState.settings[k] = cleanSetting(k, s[k] || 0);
    tState.settings.exitMatch = s.exitMatch === "any" ? "any" : "all";
  }
  if (!tState.groups) strategyToUi(EXAMPLE_STRATEGIES["EMA cross (9/21)"]);

  function readTester() {
    const groups = {};
    for (const k of ["entryLong", "exitLong", "entryShort", "exitShort"])
      groups[k] = readRules(bottom.querySelector(`[data-g="${k}"]`));
    tState.groups = groups;
    bottom.querySelectorAll("[data-s]").forEach((el) => {
      tState.settings[el.dataset.s] =
        el.type === "number" ? Number(el.value) : el.value;
    });
    return { ...compileRules(groups), ...tState.settings, settingsVersion: 2 };
  }

  function renderTester() {
    const group = (k, title) =>
      `<h4>${title}</h4><div class="rules" data-g="${k}">${(tState.groups[k] || []).map(ruleHtml).join("")}</div><button class="btn small" data-add="${k}">+ Condition</button>`;
    const num = (k, label, step = "any") =>
      `<label class="field">${label}<input data-s="${k}" type="number" step="${step}" value="${esc(tState.settings[k])}"></label>`;
    const saved = Object.keys(app.state.strategies || {});
    bottom.innerHTML = `<div class="tester"><div class="left">
      <div class="row-flex"><select class="in" id="tPreset"><option value="">Load a strategy…</option><optgroup label="Examples">${Object.keys(
        EXAMPLE_STRATEGIES,
      )
        .map((n) => `<option value="ex:${esc(n)}">${esc(n)}</option>`)
        .join(
          "",
        )}</optgroup>${saved.length ? `<optgroup label="Saved">${saved.map((n) => `<option value="sv:${esc(n)}">${esc(n)}</option>`).join("")}</optgroup>` : ""}</select><button class="btn primary" id="tRun">Run on chart</button></div>
      <p class="hint-text">Entry conditions must all be true. Exits can need all of theirs or just one. Leave a section empty to skip it. Signals use the bar's close and fill at the next bar's open.</p>
      ${group("entryLong", "Buy (enter long) when")}${group("exitLong", "Sell (exit long) when")}${group("entryShort", "Enter short when")}${group("exitShort", "Exit short when")}
      <h4>Exits</h4><div class="row-flex"><label class="field">Exit when<select class="in" data-s="exitMatch"><option value="all"${tState.settings.exitMatch === "any" ? "" : " selected"}>all exit conditions are true</option><option value="any"${tState.settings.exitMatch === "any" ? " selected" : ""}>any one exit condition is true</option></select></label>${num("maxBarsInTrade", "Exit after this many bars (0 = off)", 1)}</div>
      <h4>Risk</h4><div class="row-flex">${num("stopLossPct", "Stop loss %")}${num("takeProfitPct", "Take profit %")}${num("trailingStopPct", "Trailing stop %")}</div>
      <h4>Money</h4><div class="row-flex">${num("initialCapital", "Starting capital")}${num("positionPct", "Position size %")}${num("feePct", "Fee % per side")}${num("slippagePct", "Slippage % per side")}${num("spreadPct", "Spread % (bid to ask)")}<button class="btn small" id="tSpread" title="Read the live bid and ask (crypto)">Live spread</button></div>
      <h4>Fills inside a bar</h4><div class="row-flex"><label class="field">Stops and targets<select class="in" data-s="intrabar">${[
        ["worst", "Stop first when a bar touches both (cautious)"],
        ["ohlc", "TradingView's path: open, nearer extreme, far extreme, close"],
        ["magnifier", "Bar magnifier: real lower-timeframe bars inside each bar"],
      ]
        .map(([v, t]) => `<option value="${v}"${tState.settings.intrabar === v ? " selected" : ""}>${t}</option>`)
        .join("")}</select></label></div>
      <h4>Your own data</h4><div class="row-flex"><button class="btn small" id="tImpBars">Import bars (CSV)</button><button class="btn small" id="tImpSig">Import signal (CSV)</button><input type="file" id="tImpFile" accept=".csv,.txt,text/csv" hidden></div>
      <p class="hint-text">Bars: time, open, high, low, close and volume, one symbol per file (an Alpaca export works as it is). They chart as CSV:NAME on their own timeframe and longer. Signal: time and position, 1 long, 0 flat, -1 short, from that bar's close. It loads here as rules, so Run on chart and the quant checks test your strategy as written.</p>
      <div class="row-flex" style="margin-top:12px"><button class="btn" id="tSave">Save strategy</button><button class="btn" id="tJson">Edit as JSON</button></div>
    </div><div class="right" id="tOut"><div class="hint-text">Pick or build a strategy, then press <b>Run on chart</b>. It runs on the active chart's symbol and timeframe.</div></div></div>`;
    for (const k of ["entryLong", "exitLong", "entryShort", "exitShort"])
      bindRules(bottom.querySelector(`[data-g="${k}"]`));
    bottom.querySelectorAll("[data-add]").forEach((b) => {
      b.onclick = () => {
        bottom
          .querySelector(`[data-g="${b.dataset.add}"]`)
          .insertAdjacentHTML("beforeend", ruleHtml(defaultRule()));
      };
    });
    $("#tPreset").onchange = (e) => {
      const v = e.target.value;
      if (!v) return;
      const s = v.startsWith("ex:")
        ? EXAMPLE_STRATEGIES[v.slice(3)]
        : keepOldCosts(app.state.strategies[v.slice(3)]);
      strategyToUi(s);
      tState.name = v.slice(3);
      for (const k of [
        "initialCapital",
        "positionPct",
        "feePct",
        "slippagePct",
        "spreadPct",
        "intrabar",
      ])
        if (s[k] != null) tState.settings[k] = cleanSetting(k, s[k]);
      renderTester();
    };
    $("#tRun").onclick = runTester;
    let impKind = "bars";
    const pickFile = (kind) => {
      impKind = kind;
      $("#tImpFile").value = "";
      $("#tImpFile").click();
    };
    $("#tImpBars").onclick = () => pickFile("bars");
    $("#tImpSig").onclick = () => pickFile("signal");
    $("#tImpFile").onchange = async (e) => {
      const f = e.target.files[0];
      if (!f) return;
      try {
        app.toast(`Reading ${f.name}…`);
        const res = await fetch(`/api/import/${impKind}?name=${encodeURIComponent(f.name)}`, {
          method: "POST",
          headers: { "x-qt": "1", "Content-Type": "text/csv" },
          body: await f.text(),
        });
        const r = await res.json();
        if (!res.ok) throw new Error(r.error || `HTTP ${res.status}`);
        if (impKind === "bars") {
          const pane = app.active;
          if (pane && parseTf(pane.cfg.tf).seconds < parseTf(r.tf).seconds) pane.cfg.tf = r.tf;
          app.setSymbol(r.symbol);
          app.toast(`Imported ${r.bars.toLocaleString()} ${r.tf} bars as ${r.symbol}${r.skipped ? ` (skipped ${r.skipped} rows with no price)` : ""}. Pick any timeframe from ${r.tf} up.`);
        } else {
          if (!(await app.importCustom(r.file))) return;
          strategyToUi(r.strategy);
          tState.name = `Signal ${r.name}`;
          renderTester();
          app.toast(`Loaded your signal ${r.name}: ${r.changes.toLocaleString()} position changes. Open the bars it was made on, then press Run on chart.`);
        }
      } catch (err) {
        app.toast(err.message, "err");
      }
    };
    $("#tSpread").onclick = async () => {
      const sym = app.active?.cfg.symbol;
      try {
        const r = await api.get(`/api/spread?symbol=${encodeURIComponent(sym)}`);
        bottom.querySelector('[data-s="spreadPct"]').value = Number(r.spreadPct.toPrecision(2));
        app.toast(`${ticker(r.symbol)} on ${r.source}: bid ${fmtPrice(r.bid)}, ask ${fmtPrice(r.ask)}. Spread set to ${Number(r.spreadPct.toPrecision(2))}%.`);
      } catch (e) {
        app.toast(e.message, "err");
      }
    };
    $("#tSave").onclick = () => {
      const name = prompt("Name this strategy:");
      if (!name) return;
      app.state.strategies = {
        ...(app.state.strategies || {}),
        [name]: readTester(),
      };
      app.persist();
      app.toast(`Saved "${name}".`);
    };
    $("#tJson").onclick = () => {
      const card = app.modal(
        "Strategy JSON",
        `<p class="hint-text">The same format your AI agent can write. Operands: numbers, price fields, indicator keys, or key.output.</p><textarea class="in" id="tJ" rows="22">${esc(JSON.stringify(readTester(), null, 2))}</textarea>`,
        {
          foot: '<button class="btn primary" id="tJOk">Apply</button>',
          wide: true,
        },
      );
      card.querySelector("#tJOk").onclick = () => {
        try {
          const s = JSON.parse(card.querySelector("#tJ").value);
          strategyToUi(s);
          for (const k of [
            "initialCapital",
            "positionPct",
            "feePct",
            "slippagePct",
            "spreadPct",
            "intrabar",
          ])
            if (s[k] != null) tState.settings[k] = cleanSetting(k, s[k]);
          app.closeModal();
          renderTester();
        } catch (e) {
          app.toast(`Invalid JSON: ${e.message}`, "err");
        }
      };
    };
    if (lastResult) showResult(lastResult);
  }

  async function runTester() {
    const p = app.active;
    if (!p?.bars.length)
      return app.toast("The active chart has no data yet.", "err");
    let strat;
    try {
      strat = readTester();
    } catch (e) {
      return app.toast(e.message, "err");
    }
    if (!strat.entryLong.length && !strat.entryShort.length)
      return app.toast("Add at least one entry condition.", "err");
    try {
      const bars = p.replay ? p.bars.slice(0, p.replay.index + 1) : p.bars;
      let subBars = null;
      if (strat.intrabar === "magnifier") {
        const sec = parseTf(p.cfg.tf).seconds;
        const m = magnifierTf(sec, bars.at(-1).time - bars[0].time + sec);
        if (!m) app.toast("This chart is already as fine as the bar magnifier goes, so it uses the OHLC path.");
        else {
          app.toast(`Loading ${m.tf} bars for the bar magnifier…`);
          const span = bars.at(-1).time - bars[0].time + sec;
          const r = await api.candles(p.cfg.symbol, m.tf, Math.ceil(span / m.seconds) + 10);
          subBars = r.candles.filter((c) => c.time >= bars[0].time && c.time < bars.at(-1).time + sec);
        }
      }
      const step = parseTf(p.cfg.tf).seconds;
      // A futures contract counts its point value, as TradingView's tester counts syminfo.pointvalue.
      const pv = termsOf(p.cfg.symbol).pointValue || 1;
      const r = backtest(bars, strat, { subBars, step, days: p.days, pointValue: pv });
      lastResult = { ...r, symbol: p.cfg.symbol, tf: p.cfg.tf, bars, strat, subBars, step, days: p.days, pointValue: pv };
      const entryMark = (t) => ({
        time: t.entryTime,
        position: t.side === "long" ? "belowBar" : "aboveBar",
        shape: t.side === "long" ? "arrowUp" : "arrowDown",
        color: t.side === "long" ? "#2962ff" : "#ff6d00",
        text: t.entryReason || (t.side === "long" ? "Buy" : "Short"),
      });
      p.extraMarkers = r.trades.flatMap((t) => [
        entryMark(t),
        {
          time: t.exitTime,
          position: t.side === "long" ? "aboveBar" : "belowBar",
          shape: "circle",
          color: t.pnl >= 0 ? "#089981" : "#f23645",
          text: `${t.pnlPct >= 0 ? "+" : ""}${t.pnlPct.toFixed(1)}%`,
        },
      ]);
      if (r.openTrade) p.extraMarkers.push(entryMark(r.openTrade));
      p.render(false);
      showResult(lastResult);
    } catch (e) {
      app.toast(e.message, "err");
    }
  }

  function showResult(r) {
    const out = $("#tOut");
    if (!out) return;
    const s = r.stats;
    const stat = (k, v, cls = "") =>
      `<div class="stat"><div class="k">${k}</div><div class="v ${cls}">${v ?? "—"}</div></div>`;
    const pc = (v) => (v == null ? "—" : `${v >= 0 ? "+" : ""}${v}%`);
    // An amount of the account's currency with its sign, two decimals and thousands' commas.
    const money = (v) =>
      v == null ? "—" : `${v >= 0 ? "+" : "−"}${Math.abs(v).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
    out.innerHTML = `<div class="row-flex"><b>${esc(ticker(r.symbol))} ${esc(r.tf)}</b><span class="hint-text">${r.bars.length} bars · ${new Date(r.bars[0].time * 1000).toLocaleDateString()} to ${new Date(r.bars.at(-1).time * 1000).toLocaleDateString()} · ${esc(s.feesAndSlippage)} · ${esc(s.fills)}${s.unfilled ? ` · ${r.trades.length || r.openTrade ? "Some entries weren't filled" : "No entry was filled"}: one contract${r.pointValue > 0 && r.pointValue !== 1 ? ` (its price × ${r.pointValue})` : ""} ${r.trades.length || r.openTrade ? "was worth more than the order size then" : "is worth more than the order size"}. Raise the initial capital or the order size.` : ""}</span><span class="spacer"></span><button class="btn small" id="tCsv">Export trades (CSV)</button><button class="btn small" id="tClear">Clear chart marks</button></div>
      <div class="stats">${stat("Net profit", pc(s.netProfitPct), s.netProfitPct >= 0 ? "up" : "down")}${stat("Buy and hold", pc(s.buyHoldPct), s.buyHoldPct >= 0 ? "up" : "down")}${stat("Max drawdown", s.maxDrawdownPct == null ? "—" : `-${s.maxDrawdownPct}%`, "down")}${r.openTrade ? stat("Open P&L", money(s.openPnl), s.openPnl >= 0 ? "up" : "down") + stat("Total P&L", `${money(s.totalPnl)} (${pc(s.totalPnlPct)})`, s.totalPnl >= 0 ? "up" : "down") : ""}${stat("Trades", s.totalTrades)}${stat("Win rate", s.winRatePct == null ? "—" : `${s.winRatePct}%`)}${stat("Profit factor", s.profitFactor)}${stat("Sharpe", s.sharpe)}${stat("Sortino", s.sortino)}${stat("Avg trade", pc(s.avgTradePct))}${stat("Time in market", s.exposurePct == null ? "—" : `${s.exposurePct}%`)}</div>
      <div class="equity" id="tEq"></div>
      <div id="tQuant"></div>
      <div id="tPtq"></div>
      <table class="t"><thead><tr><th>Side</th><th>Entry</th><th>Exit</th><th>Entry price</th><th>Exit price</th><th>P&amp;L %</th><th>Bars</th><th class="l">Exit reason</th></tr></thead><tbody>${(r.openTrade ? [...r.trades, { ...r.openTrade, exitReason: "Open" }] : r.trades)
        .slice()
        .reverse()
        .slice(0, 300)
        .map(
          (t) =>
            `<tr data-t="${t.entryTime}"><td>${t.side}</td><td>${new Date(t.entryTime * 1000).toLocaleString()}</td><td>${new Date(t.exitTime * 1000).toLocaleString()}</td><td>${fmtPrice(t.entryPrice, r.symbol)}</td><td>${fmtPrice(t.exitPrice, r.symbol)}</td><td class="${t.pnl >= 0 ? "up" : "down"}">${t.pnlPct.toFixed(2)}%</td><td>${t.bars}</td><td class="l">${esc(t.exitReason)}</td></tr>`,
        )
        .join("")}</tbody></table>`;
    $("#tCsv").onclick = () =>
      download(`${ticker(r.symbol)}-${r.tf}-trades.csv`, tradesCsv(r.openTrade ? [...r.trades, { ...r.openTrade, exitReason: "Open" }] : r.trades));
    $("#tClear").onclick = () => {
      app.active.extraMarkers = [];
      app.active.render(false);
    };
    equityChart?.remove();
    const el = $("#tEq");
    equityChart = LW.createChart(el, {
      autoSize: true,
      layout: {
        background: { type: "solid", color: css("--bg") },
        textColor: css("--text"),
        fontSize: 10,
      },
      grid: {
        vertLines: { visible: false },
        horzLines: { color: css("--grid") },
      },
      rightPriceScale: { borderVisible: false },
      timeScale: { borderVisible: false },
    });
    const eq = equityChart.addSeries(LW.AreaSeries, {
      lineColor: "#2962ff",
      topColor: "rgba(41,98,255,.3)",
      bottomColor: "rgba(41,98,255,0)",
      lineWidth: 2,
      title: "Strategy",
    });
    eq.setData(r.equity.map((e) => ({ time: e.time, value: e.value })));
    const bh = equityChart.addSeries(LW.LineSeries, {
      color: "#787b86",
      lineWidth: 1,
      title: "Buy & hold",
      priceLineVisible: false,
    });
    const c0 = r.bars[0].close;
    bh.setData(
      r.bars.map((b) => ({
        time: b.time,
        value: (r.strat.initialCapital * b.close) / c0,
      })),
    );
    equityChart.timeScale().fitContent();
    mountQuantChecks($("#tQuant"), r);
    mountPtqCheck($("#tPtq"), { strategy: r.strat, symbol: r.symbol, tf: r.tf, name: tState.name || `${ticker(r.symbol)} ${r.tf}` });
  }

  // ======================= SCREENER =======================
  const sc = {
    universe: "crypto",
    rows: [],
    sort: "volume",
    dir: -1,
    filters: {},
    scan: null,
    rule: {
      left: { kind: "ind", id: "rsi", params: { length: 14 }, output: "value" },
      op: "<",
      right: { kind: "value", v: 30 },
    },
    tf: "1D",
  };
  async function loadScreener() {
    $("#scTable").innerHTML = '<div class="pad hint-text">Loading…</div>';
    try {
      sc.rows = await api.get(`/api/screener?universe=${encodeURIComponent(sc.universe)}`);
      sc.scan = null;
    } catch (e) {
      sc.rows = [];
      app.toast(e.message, "err");
    }
    drawScreener();
  }
  function filtered() {
    const f = sc.filters;
    const term = (f.q || "").toLowerCase();
    return sc.rows
      .filter(
        (r) =>
          (!term || `${r.ticker} ${r.name}`.toLowerCase().includes(term)) &&
          (f.minPrice == null || r.price >= f.minPrice) &&
          (f.maxPrice == null || r.price <= f.maxPrice) &&
          (f.minChg == null || r.changePct >= f.minChg) &&
          (f.maxChg == null || r.changePct <= f.maxChg) &&
          (f.minVol == null || r.volume >= f.minVol) &&
          (f.minCap == null || (r.marketCap || 0) >= f.minCap) &&
          (!f.sector || r.sector === f.sector) &&
          (!sc.scan || sc.scan[r.symbol]?.pass),
      )
      .sort(
        (a, b) =>
          sc.dir *
          (typeof a[sc.sort] === "string"
            ? a[sc.sort].localeCompare(b[sc.sort])
            : (a[sc.sort] || 0) - (b[sc.sort] || 0)),
      );
  }
  function renderScreener() {
    const sectors = [
      ...new Set(sc.rows.map((r) => r.sector).filter(Boolean)),
    ].sort();
    const n = (k, label, w = 80) =>
      `<label class="field">${label}<input data-f="${k}" type="number" step="any" style="width:${w}px" value="${esc(sc.filters[k] ?? "")}"></label>`;
    bottom.innerHTML = `<div class="pad"><div class="row-flex">
      <label class="field">Market<select id="scU"><option value="crypto">Crypto (USDT pairs)</option><option value="us">US stocks</option><option value="etf">US ETFs</option><option value="india">India (NSE, 100 largest)</option></select></label>
      <label class="field">Search<input data-f="q" value="${esc(sc.filters.q || "")}" style="width:120px"></label>
      ${n("minPrice", "Price from")}${n("maxPrice", "Price to")}${n("minChg", "Change % from", 70)}${n("maxChg", "Change % to", 70)}${n("minVol", "Min volume", 100)}${["us", "etf"].includes(sc.universe) ? n("minCap", "Min market cap", 110) : ""}
      ${sectors.length > 1 ? `<label class="field">Sector<select data-f="sector"><option value="">All</option>${sectors.map((s) => `<option ${s === sc.filters.sector ? "selected" : ""}>${esc(s)}</option>`).join("")}</select></label>` : ""}
      <button class="btn" id="scRefresh" style="align-self:end">Refresh</button></div>
      <div class="row-flex" style="margin-top:8px"><span class="hint-text">Technical filter:</span><div class="rules" id="scRule" style="margin:0">${ruleHtml(sc.rule)}</div><label class="field">On<select id="scTf">${["1h", "4h", "1D", "1W"].map((t) => `<option ${t === sc.tf ? "selected" : ""}>${t}</option>`).join("")}</select></label><button class="btn primary" id="scScan" style="align-self:end">Scan top 100</button>${sc.scan ? '<button class="btn" id="scClear" style="align-self:end">Clear scan</button>' : ""}</div></div>
      <div id="scTable"></div>`;
    $("#scU").value = sc.universe;
    $("#scU").onchange = (e) => {
      sc.universe = e.target.value;
      sc.filters = {};
      renderScreener();
      loadScreener();
    };
    bottom.querySelectorAll("[data-f]").forEach((el) => {
      el.oninput = () => {
        const v = el.value.trim();
        sc.filters[el.dataset.f] =
          v === "" ? null : el.type === "number" ? Number(v) : v;
        drawScreener();
      };
    });
    bindRules($("#scRule"));
    $("#scRule .x")?.remove();
    $("#scRefresh").onclick = loadScreener;
    $("#scClear") &&
      ($("#scClear").onclick = () => {
        sc.scan = null;
        renderScreener();
      });
    $("#scScan").onclick = async () => {
      const [rule] = readRules($("#scRule"));
      sc.rule = rule;
      sc.tf = $("#scTf").value;
      const c = compileRules({ rules: [rule] });
      const prev = sc.scan;
      sc.scan = null;
      const targets = filtered()
        .sort((a, b) => b.volume - a.volume)
        .slice(0, 100)
        .map((r) => r.symbol);
      sc.scan = prev;
      $("#scScan").textContent = `Scanning ${targets.length}…`;
      try {
        const res = await api.post("/api/scan", {
          symbols: targets,
          tf: sc.tf,
          indicators: c.indicators,
          rules: c.rules,
        });
        sc.scan = Object.fromEntries(res.map((x) => [x.symbol, x]));
        const hits = res.filter((x) => x.pass).length;
        app.toast(`${hits} of ${targets.length} match.`);
      } catch (e) {
        app.toast(e.message, "err");
      }
      renderScreener();
    };
    if (!sc.rows.length) loadScreener();
    else drawScreener();
  }
  function drawScreener() {
    const box = $("#scTable");
    if (!box) return;
    const rows = filtered();
    const cols = [
      ["ticker", "Symbol"],
      ["name", "Name"],
      ["price", "Price"],
      ["changePct", "Change %"],
      ["volume", sc.universe === "crypto" ? "Volume (USDT)" : "Volume"],
      ...(["us", "etf"].includes(sc.universe) ? [["marketCap", "Market cap"]] : []),
      ...(sc.universe !== "crypto" ? [["sector", "Sector"]] : []),
    ];
    box.innerHTML = `<table class="t"><thead><tr>${cols.map(([k, l]) => `<th data-k="${k}" class="${k === "name" || k === "sector" ? "l" : ""}">${l}${sc.sort === k ? (sc.dir < 0 ? " ↓" : " ↑") : ""}</th>`).join("")}</tr></thead><tbody>${rows
      .slice(0, 500)
      .map(
        (r) =>
          `<tr data-s="${esc(r.symbol)}"><td><b>${esc(r.ticker)}</b></td><td class="l muted">${esc((r.name || "").slice(0, 40))}</td><td>${fmtPrice(r.price)}</td><td class="${r.changePct >= 0 ? "up" : "down"}">${fmtPct(r.changePct)}</td><td>${fmtNum(r.volume, 0)}</td>${["us", "etf"].includes(sc.universe) ? `<td>${fmtNum(r.marketCap, 0)}</td>` : ""}${sc.universe !== "crypto" ? `<td class="l muted">${esc(r.sector)}</td>` : ""}</tr>`,
      )
      .join(
        "",
      )}</tbody></table><div class="pad hint-text">${rows.length} match${rows.length === 1 ? "" : "es"}${rows.length > 500 ? " (showing 500)" : ""}. Click a row to open its chart.${["us", "etf"].includes(sc.universe) ? " Live prices for the 200 largest companies; the rest show the last close." : sc.universe === "india" ? " Prices from Yahoo, in rupees. Volume is shares traded today." : ""}</div>`;
    box.querySelector("thead").onclick = (e) => {
      const k = e.target.closest("th")?.dataset.k;
      if (!k) return;
      sc.dir = sc.sort === k ? -sc.dir : -1;
      sc.sort = k;
      drawScreener();
    };
    box.querySelector("tbody").onclick = (e) => {
      const s = e.target.closest("tr")?.dataset.s;
      if (s) app.setSymbol(s);
    };
  }

  // ======================= HEATMAP =======================
  const hm = { universe: "us", size: "marketCap" };
  async function renderHeatmap() {
    bottom.innerHTML = `<div class="pad row-flex"><label class="field">Market<select id="hmU"><option value="us">US stocks (200 largest)</option><option value="crypto">Crypto (100 most traded)</option></select></label><label class="field">Size by<select id="hmS"><option value="marketCap">Market cap</option><option value="volume">Volume</option></select></label><span class="hint-text" style="align-self:end">Colour = today's change. Click a tile to open its chart.</span></div><div class="heatmap-wrap" style="height:calc(100% - 64px)"><canvas id="hmC"></canvas></div>`;
    $("#hmU").value = hm.universe;
    $("#hmS").value = hm.size;
    $("#hmU").onchange = (e) => {
      hm.universe = e.target.value;
      renderHeatmap();
    };
    $("#hmS").onchange = (e) => {
      hm.size = e.target.value;
      drawHeatmap();
    };
    try {
      const rows = await api.get(`/api/screener?universe=${encodeURIComponent(hm.universe)}`);
      hm.rows =
        hm.universe === "us"
          ? rows
              .filter((r) => r.marketCap > 0)
              .sort((a, b) => b.marketCap - a.marketCap)
              .slice(0, 200)
          : rows.sort((a, b) => b.volume - a.volume).slice(0, 100);
      drawHeatmap();
    } catch (e) {
      app.toast(e.message, "err");
    }
  }
  function squarify(items, x, y, w, h) {
    const out = [];
    let rest = items.filter((i) => i.value > 0);
    const total = rest.reduce((a, i) => a + i.value, 0);
    if (!total) return out;
    const scale = (w * h) / total;
    let rx = x,
      ry = y,
      rw = w,
      rh = h;
    while (rest.length) {
      const short = Math.min(rw, rh);
      const row = [];
      let best = Infinity;
      for (const it of rest) {
        const test = [...row, it];
        const s = test.reduce((a, i) => a + i.value * scale, 0);
        const max = Math.max(...test.map((i) => i.value * scale)),
          min = Math.min(...test.map((i) => i.value * scale));
        const worst = Math.max(
          (short * short * max) / (s * s),
          (s * s) / (short * short * min),
        );
        if (worst > best) break;
        best = worst;
        row.push(it);
      }
      const area = row.reduce((a, i) => a + i.value * scale, 0);
      const thick = area / short;
      let off = 0;
      for (const it of row) {
        const len = (it.value * scale) / thick;
        if (rw >= rh) out.push({ ...it, x: rx, y: ry + off, w: thick, h: len });
        else out.push({ ...it, x: rx + off, y: ry, w: len, h: thick });
        off += len;
      }
      if (rw >= rh) {
        rx += thick;
        rw -= thick;
      } else {
        ry += thick;
        rh -= thick;
      }
      rest = rest.slice(row.length);
    }
    return out;
  }
  function drawHeatmap() {
    const c = $("#hmC");
    if (!c || !hm.rows) return;
    const dpr = window.devicePixelRatio || 1,
      W = c.clientWidth,
      H = c.clientHeight;
    c.width = W * dpr;
    c.height = H * dpr;
    const ctx = c.getContext("2d");
    ctx.scale(dpr, dpr);
    ctx.clearRect(0, 0, W, H);
    const cap = hm.universe === "us" ? 3 : 8;
    const color = (ch) => {
      const t = Math.max(-1, Math.min(1, ch / cap));
      const base = [66, 69, 80],
        up = [8, 153, 129],
        dn = [242, 54, 69];
      const tgt = t >= 0 ? up : dn,
        k = Math.abs(t);
      return `rgb(${base.map((b, i) => Math.round(b + (tgt[i] - b) * k)).join(",")})`;
    };
    const val = (r) =>
      Math.max(
        1,
        hm.size === "volume"
          ? r.volume * (hm.universe === "us" ? r.price : 1)
          : r.marketCap || r.volume,
      );
    let tiles = [];
    if (hm.universe === "us") {
      const bySector = {};
      for (const r of hm.rows) (bySector[r.sector || "Other"] ||= []).push(r);
      const groups = Object.entries(bySector)
        .map(([name, rs]) => ({
          name,
          value: rs.reduce((a, r) => a + val(r), 0),
          rs,
        }))
        .sort((a, b) => b.value - a.value);
      for (const g of squarify(groups, 0, 0, W, H)) {
        const inner = squarify(
          g.rs
            .map((r) => ({ ...r, value: val(r) }))
            .sort((a, b) => b.value - a.value),
          g.x + 1,
          g.y + 14,
          g.w - 2,
          g.h - 15,
        );
        tiles.push(...inner);
        ctx.fillStyle = css("--panel");
        ctx.fillRect(g.x, g.y, g.w, g.h);
        ctx.fillStyle = css("--muted");
        ctx.font = "600 10px -apple-system, Segoe UI, sans-serif";
        ctx.textBaseline = "top";
        if (g.w > 50)
          ctx.fillText(
            g.name.toUpperCase().slice(0, Math.floor(g.w / 7)),
            g.x + 4,
            g.y + 2,
          );
      }
    } else
      tiles = squarify(
        hm.rows
          .map((r) => ({ ...r, value: val(r) }))
          .sort((a, b) => b.value - a.value),
        0,
        0,
        W,
        H,
      );
    for (const t of tiles) {
      ctx.fillStyle = color(t.changePct);
      ctx.fillRect(t.x + 0.5, t.y + 0.5, t.w - 1, t.h - 1);
      if (t.w > 34 && t.h > 22) {
        const fs = Math.max(10, Math.min(22, Math.sqrt(t.w * t.h) / 5));
        ctx.fillStyle = "#fff";
        ctx.textAlign = "center";
        ctx.textBaseline = "middle";
        ctx.font = `600 ${fs}px -apple-system, Segoe UI, sans-serif`;
        ctx.fillText(
          t.ticker.replace(/USDT$/, ""),
          t.x + t.w / 2,
          t.y + t.h / 2 - (t.h > 40 ? fs * 0.45 : 0),
        );
        if (t.h > 40) {
          ctx.font = `${fs * 0.75}px -apple-system, Segoe UI, sans-serif`;
          ctx.fillText(
            fmtPct(t.changePct),
            t.x + t.w / 2,
            t.y + t.h / 2 + fs * 0.6,
          );
        }
        ctx.textAlign = "left";
      }
    }
    hm.tiles = tiles;
    let tip = document.querySelector(".tip");
    c.onmousemove = (e) => {
      const r = c.getBoundingClientRect(),
        x = e.clientX - r.left,
        y = e.clientY - r.top;
      const t = tiles.find(
        (q) => x >= q.x && x <= q.x + q.w && y >= q.y && y <= q.y + q.h,
      );
      if (!t) {
        tip?.remove();
        tip = null;
        return;
      }
      if (!tip) {
        tip = document.createElement("div");
        tip.className = "tip";
        document.body.appendChild(tip);
      }
      tip.innerHTML = `<b>${esc(t.ticker)}</b> ${esc(t.name || "")}<br>${fmtPrice(t.price)} <span class="${t.changePct >= 0 ? "up" : "down"}">${fmtPct(t.changePct)}</span>${t.marketCap ? `<br>Market cap ${fmtNum(t.marketCap)}` : ""}`;
      tip.style.left = `${e.clientX + 14}px`;
      tip.style.top = `${e.clientY + 14}px`;
    };
    c.onmouseleave = () => {
      tip?.remove();
      tip = null;
    };
    c.onclick = (e) => {
      const r = c.getBoundingClientRect(),
        x = e.clientX - r.left,
        y = e.clientY - r.top;
      const t = tiles.find(
        (q) => x >= q.x && x <= q.x + q.w && y >= q.y && y <= q.y + q.h,
      );
      if (t) app.setSymbol(t.symbol);
    };
  }
  window.addEventListener("resize", () => {
    if (bottomTab === "heatmap") drawHeatmap();
  });

  // ======================= PAPER TRADING =======================
  // While the active chart is in bar replay, paper trading uses a separate practice account that
  // fills at the replayed bar's prices, so replay trades never mix with the live paper account.
  // The live account is the server's (/api/paper): it places, changes and fills the orders with every
  // window closed, and this page shows what the state has under "paper" and never writes it.
  const replayPane = () => (app.active?.replay ? app.active : null);
  // The replay account counts as the desktop's Replay Trading does, which keeps the same file: a balance
  // that moves by what is realized less fees, every symbol in its own money at 1x, and a futures contract at
  // its point value. One written before balances, with a cash, is read as that cash plus its positions' cost.
  const freshAccount = () => ({ initial: 100000, balance: 100000, feePct: 0.05, positions: {}, orders: [], history: [] });
  const replayAccount = () => {
    const a = app.state.replayPaper || app.stateDefault("replayPaper", freshAccount());
    const b = toBalance(a);
    if (b !== a) app.state.replayPaper = b; // the replay account is the page's own to write
    return b;
  };
  const paper = () => (replayPane() ? replayAccount() : livePaper());
  // Until the server has written one, the account it starts: 100,000 USD and no commission.
  const livePaper = () => app.state.paper || { initial: 100000, currency: "USD", balance: 100000, feePct: 0, positions: {}, orders: [], history: [] };
  // The live account is in US dollars and trades on margin, as TradingView's paper account (measurements
  // 50.1): a position's P&L is in its symbol's currency times that currency's rate, which the account keeps
  // (rates), and it holds its value over its market's leverage as margin. An account that the server wrote
  // before currencies has a cash instead of a balance, and is read until the server writes it again.
  const isMargin = (p) => p.balance !== undefined;
  const ccyRate = (p, c) => (!c || c === (p.currency || "USD") ? 1 : p.rates?.[c]?.rate || 0);
  const rateOf = (p, pos) => ccyRate(p, pos.currency);
  const ccy = (p) => p.currency || "USD";
  // pv is a futures contract's multiplier: what a move of 1 in its price is worth for one contract.
  const pv = pointValue;
  // books is the live positions' bid and ask (GET /api/spread, which the crypto exchanges answer), asked for
  // while the panel shows: a long is valued at the bid and a short at the ask, as TradingView values them.
  let books = {}, booksAt = 0;
  const askBooks = async () => {
    const p = app.state.paper;
    if (!p || replayPane() || Date.now() - booksAt < 5000) return;
    booksAt = Date.now();
    const got = {};
    await Promise.all(Object.keys(p.positions).map(async (s) => {
      try {
        const r = await api.get(`/api/spread?symbol=${encodeURIComponent(s)}`);
        if (r.bid > 0 && r.ask >= r.bid) got[s] = { bid: r.bid, ask: r.ask, at: Date.now() };
      } catch {
        /* no quote: the last price */
      }
    }));
    books = got;
    if (bottomTab === "paper" && !bottomEl.classList.contains("collapsed")) drawPaperNumbers();
  };
  // mark is what a position of qty is valued at: the bid or the ask while fresh, else the last price.
  const mark = (s, qty) => {
    const b = !replayPane() && books[s];
    if (b && Date.now() - b.at < 10000) return qty > 0 ? b.bid : b.ask;
    return price(s);
  };
  // Takes the account a route answered with, as the server's: the saver doesn't send it back.
  const tookPaper = (acct) => {
    app.saver?.assume("paper", acct);
    app.state.paper = acct;
    if (bottomTab === "paper") renderPaper();
  };
  const paperRoute = async (call) => {
    try {
      tookPaper(await call());
      refreshQuotes();
      return true;
    } catch (e) {
      app.toast(e.message, "err");
      return false;
    }
  };
  const price = (s) => {
    const rp = replayPane();
    if (rp && s === rp.cfg.symbol) return rp.bars[rp.replay.index]?.close;
    if (rp) return null;
    // In the pre- and post-market a US stock's market order fills at the extended-hours trade (the app's
    // engine.priceOf), not at the regular close that a chart without extended hours ends on; a chart with
    // extended hours has a newer trade of its own.
    const q = quotes[s], p = app.prices[s], ext = sessionTrade(s);
    if (ext && (p === undefined || p === q.price)) return ext;
    // At the open, before the chart has a bar of the session, the chart ends on the session before's close:
    // the engine fills at Nasdaq's quote, its pre-market trade while Nasdaq still says so.
    if (q?.price && beforeTodaysBar(s)) return /pre/i.test(String(q.status || "")) && q.extPrice ? q.extPrice : q.price;
    return p;
  };
  // nyNow is New York's date ("2026-12-21") and the instant of its 09:30 (Unix ms) at now.
  function nyNow(now = Date.now()) {
    const f = new Intl.DateTimeFormat("en-CA", { timeZone: "America/New_York", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" });
    const v = Object.fromEntries(f.formatToParts(new Date(now)).map((x) => [x.type, x.value]));
    const offset = Date.UTC(+v.year, v.month - 1, +v.day, +v.hour, +v.minute, +v.second) - Math.floor(now / 1000) * 1000;
    return { date: `${v.year}-${v.month}-${v.day}`, open: Date.UTC(+v.year, v.month - 1, +v.day, 9, 30) - offset };
  }
  // beforeTodaysBar is whether s's regular session is open (the engine's session) and a chart that shows it
  // ends before the session: an intraday chart's last bar before today's 09:30 New York, a daily one's before
  // today's date. A weekly or monthly bar can't tell, and a chart of another symbol says nothing.
  function beforeTodaysBar(s) {
    if (marketOf(s) !== "open") return false;
    const pane = [app.active, ...(app.panes || [])].find((x) => x?.cfg?.symbol === s && x.bars?.at(-1)?.time);
    if (!pane) return false;
    const t = pane.bars.at(-1).time * 1000, tf = String(pane.cfg.tf || ""), ny = nyNow();
    if (/^\d*D$/.test(tf)) return new Date(t).toISOString().slice(0, 10) < ny.date;
    if (/[WM]$/.test(tf)) return false;
    return t < ny.open;
  }
  // marketOf is what s's market is doing for the live paper account: the session the server's engine sends
  // with the quote ("open", "pre", "post", "closed"), or Nasdaq's status where a server sends none.
  function marketOf(s) {
    const q = quotes[s];
    if (q?.market !== undefined) return q.market;
    return /closed/i.test(String(q?.status || "")) ? "closed" : "";
  }
  // marketShut is whether s's market is closed (overnight, a weekend, a holiday): the live account's orders on
  // it then wait for the next session, as TradingView's paper account holds them.
  function marketShut(s) {
    return marketOf(s) === "closed";
  }
  // sessionTrade is the pre- or post-market trade a market order on s fills at now, or null: the engine takes
  // Nasdaq's trade only when Nasdaq's status names the session its tables say (providers.SessionTrade).
  function sessionTrade(s) {
    const q = quotes[s], m = marketOf(s), said = String(q?.status || "");
    const names = m === "pre" ? /pre/i.test(said) : m === "post" ? /after|post/i.test(said) : false;
    return names && q?.extPrice ? q.extPrice : null;
  }
  // noTradeYet is whether s is in its pre- or post-market with no trade yet: a market order waits for one.
  function noTradeYet(s) {
    const m = marketOf(s);
    return (m === "pre" || m === "post") && !sessionTrade(s);
  }
  // liveOrders is the live account's working orders: those the page knows, and market orders that wait for
  // their market to open.
  function liveOrders(p) {
    return p.orders.filter((o) => knownOrders({ orders: [o] }).length || (o?.type === "market" && (o.side === "buy" || o.side === "sell")));
  }
  function paperSymbols() {
    const p = app.state.paper;
    return p
      ? [...Object.keys(p.positions), ...liveOrders(p).map((o) => o.symbol), ...(app.active ? [app.active.cfg.symbol] : [])]
      : [];
  }
  // fill is a fill in the replay account, at the replayed bar's time.
  function fill(sym, side, qty, px, note = "", acct = null, orderId = "") {
    const p = acct || paper();
    const rp = acct ? null : replayPane();
    const { fee, realized, pointValue: leaves, closed, avg, closeFee } = applyFill(p, sym, side, qty, px);
    // What the Balance history and the Trade history read, as the app's fills keep it: how much of the fill
    // closed the position and at what average, the order that made it, and the balance after it.
    p.history.unshift({
      time: rp ? rp.bars[rp.replay.index].time * 1000 : Date.now(),
      symbol: sym,
      side,
      qty,
      price: px,
      fee,
      realized,
      note,
      ...(leaves !== 1 ? { pointValue: leaves } : {}),
      ...(closed > 0 ? { closed, avg } : {}),
      ...(closeFee ? { closeFee } : {}),
      ...(orderId ? { orderId } : {}),
      balance: p.balance,
    });
    p.history = p.history.slice(0, 500);
    syncBrackets(p, sym);
    app.persist();
    app.toast(
      `Paper ${side} ${fmtNum(qty, 4)} ${ticker(sym)} at ${fmtPrice(px, sym)}`,
    );
  }
  app.priceListeners.add((sym, px) => {
    if (
      bottomTab === "paper" &&
      !bottomEl.classList.contains("collapsed") &&
      app.state.paper?.positions[sym]
    )
      drawPaperNumbers();
  });
  // The head's figures are the account's own count (paper.js's summary, which is internal/paper's): the
  // live account's are TradingView's six, in its order (measurements 50.3); the replay account, which counts
  // every symbol in its own money at 1x, has its balance, equity and P&L, as the desktop's Replay Trading.
  const stat = (k, v, cls = "") => `<div class="stat"><div class="k">${k}</div><div class="v ${cls}">${v}</div></div>`;
  const tone = (v) => (v > 0.004 ? "up" : v < -0.004 ? "down" : "");
  // money is an amount of the account with two decimals, whatever its size: fmtPrice writes a price.
  const money = (v) => (Math.abs(v) < 0.005 ? 0 : v).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const signed = (v) => `${v > 0.004 ? "+" : ""}${money(v)}`;
  function drawPaperNumbers() {
    const p = toBalance(paper());
    const el = $("#ppEq");
    askBooks();
    if (el && isMargin(p)) {
      const sm = summary(p, (s, qty) => mark(s, qty));
      // What was realized or is open in a currency without a rate, kept in it until one comes.
      const other = Object.entries(sm.other).filter(([, v]) => Math.abs(v) >= 0.005)
        .map(([c, v]) => stat(`Not in ${esc(ccy(p))} (no rate)`, `${money(v)} ${esc(c)}`, tone(v))).join("");
      el.innerHTML = replayPane()
        ? stat("Account balance", money(sm.balance)) + stat("Equity", money(sm.equity)) + stat("Realized PnL", signed(sm.realized), tone(sm.realized)) +
          stat("Unrealized PnL", signed(sm.unrealized), tone(sm.unrealized))
        : stat("Account balance", `${money(sm.balance)} ${esc(ccy(p))}`) + other + stat("Unrealized PnL", signed(sm.unrealized), tone(sm.unrealized)) +
          stat("Realized PnL", signed(sm.realized), tone(sm.realized)) + stat("Equity", money(sm.equity)) + stat("Account margin", money(sm.margin)) +
          stat("Available funds", money(sm.available)) + stat("Margin buffer", `${sm.buffer.toFixed(2)}%`);
    }
    const pos = $("#ppPos");
    if (pos) {
      pos.innerHTML =
        Object.entries(p.positions)
          .map(([s, x]) => {
            const px = mark(s, x.qty) ?? x.avg,
              quote = x.qty * (px - x.avg) * (isMargin(p) ? pv(x) : 1),
              rate = isMargin(p) ? rateOf(p, x) : 1,
              pnl = rate ? quote * rate : quote,
              // In the account's dollars; without a rate, in the symbol's own currency, said so.
              unit = !isMargin(p) ? "" : rate ? ` ${esc(ccy(p))}` : ` ${esc(x.currency)}`;
            return `<tr data-s="${esc(s)}"><td><b>${esc(ticker(s))}</b></td><td>${x.qty > 0 ? "Long" : "Short"}</td><td>${fmtNum(Math.abs(x.qty), 4)}</td><td>${fmtPrice(x.avg, s)}</td><td>${fmtPrice(px, s)}</td><td class="${pnl >= 0 ? "up" : "down"}">${fmtPrice(pnl)}${unit} (${fmtPct(((px - x.avg) / x.avg) * 100 * Math.sign(x.qty))})</td><td>${replayPane() || app.state.settings?.trading?.reverse === false ? "" : `<button class="btn small" data-reverse="${esc(s)}" title="Reverse position">Reverse</button> `}<button class="btn small" data-close="${esc(s)}">Close</button></td></tr>`;
          })
          .join("") ||
        '<tr><td colspan="7" class="l muted">No open positions.</td></tr>';
    }
  }
  // The Trade history: each round trip, the exit over the entry, with what it made in the account's money
  // (in the symbol's where there was no rate) and its return. The Balance history: each move of the balance
  // with TradingView's sentence and the rate it was counted at. Both are paper.js's reading of the fills.
  const when = (ms) => (ms ? new Date(ms).toLocaleString() : "—");
  const tradeRows = (acct) => {
    const p = toBalance(acct);
    if (p.balance === undefined) return "";
    return trades(p).slice(0, 100).map((t) => {
      const unit = !t.converted ? ` ${esc(t.currency)}` : replayPane() ? "" : ` ${esc(ccy(p))}`;
      return `<tr><td><b>${esc(ticker(t.symbol))}</b></td><td>${t.long ? "LONG" : "SHORT"}</td><td class="muted">Exit<br>Entry</td><td>${when(t.exitTime)}<br>${when(t.entryTime)}</td><td>${fmtPrice(t.exitPrice, t.symbol)}<br>${t.entryPrice ? fmtPrice(t.entryPrice, t.symbol) : "—"}</td><td>${fmtNum(t.qty, 4)}<br><span class="muted">${t.value ? money(t.value) + unit : "—"}</span></td><td class="${tone(t.net)}">${signed(t.net)}${unit}</td><td class="${tone(t.net)}">${t.value ? fmtPct(t.ret) : "—"}</td></tr>`;
    }).join("") || '<tr><td colspan="8" class="l muted">No closed trades yet.</td></tr>';
  };
  const balanceRows = (acct) => {
    const p = toBalance(acct);
    if (p.balance === undefined) return "";
    return balanceHistory(p).slice(0, 100).map((b) =>
      `<tr><td>${when(b.time)}</td><td>${money(b.before)}</td><td>${money(b.after)}</td><td class="${tone(b.realized)}">${signed(b.realized)}</td><td class="l muted">${esc(b.action)}</td></tr>`,
    ).join("") || '<tr><td colspan="5" class="l muted">Nothing has moved the balance yet.</td></tr>';
  };
  // The Activity log, TradingView's sentences for each call of the account and what came of it, and
  // Analytics, what the Trade history's round trips add up to with the Cumulative PnL after each. Both are
  // paper.js's reading, as the app's own (internal/paper).
  const activityRows = (acct) =>
    activityLog(acct).slice(0, 100).map((l) => `<tr><td>${when(l.time)}</td><td class="l">${esc(l.text)}</td></tr>`).join("") ||
    '<tr><td colspan="2" class="l muted">Nothing to show yet. Your account activity will appear here.</td></tr>';
  const analyticsHTML = (acct) => {
    const p = toBalance(acct);
    if (p.balance === undefined) return "";
    const a = analytics(p), unit = replayPane() ? "" : ` ${esc(ccy(p))}`;
    const stat = (name, value) => `<div class="stat"><div class="k">${name}</div><div class="v">${value}</div></div>`;
    let curve = "";
    if (a.curve.length > 1) {
      const lo = Math.min(0, ...a.curve.map((c) => c.sum)), hi = Math.max(0, ...a.curve.map((c) => c.sum)), span = hi - lo || 1;
      const x = (i) => 6 + (i * 288) / (a.curve.length - 1), y = (v) => 54 - ((v - lo) / span) * 48;
      curve = `<svg viewBox="0 0 300 60" style="width:300px;height:60px;display:block;margin-top:6px" role="img" aria-label="Cumulative PnL"><line x1="0" x2="300" y1="${y(0)}" y2="${y(0)}" stroke="currentColor" stroke-opacity=".3"/><polyline fill="none" stroke="#2962ff" stroke-width="1.5" points="${a.curve.map((c, i) => `${x(i).toFixed(1)},${y(c.sum).toFixed(1)}`).join(" ")}"/></svg>`;
    }
    return `<div class="stats">${stat("Profitable trades", `${a.profitablePct.toFixed(2)}% ${a.profitable}/${a.trades}`)}${stat("Profit factor", a.hasProfitFactor ? a.profitFactor.toFixed(3) : "—")}${stat("Expectancy", a.trades ? money(a.expectancy) + unit : "—")}${stat("Average R:R", a.hasRR ? a.averageRR.toFixed(2) : "—")}${stat("Cumulative PnL", a.trades ? `<span class="${tone(a.net)}">${signed(a.net)}${unit}</span>` : "—")}</div>${curve}${a.waiting ? `<p class="hint-text">${a.waiting} closed trade${a.waiting === 1 ? " waits" : "s wait"} for a rate and ${a.waiting === 1 ? "isn't" : "aren't"} counted.</p>` : ""}`;
  };
  function renderPaper() {
    const p = paper();
    const sym = app.active?.cfg.symbol || "";
    const px = price(sym) ?? app.active?.bars.at(-1)?.close;
    bottom.innerHTML = `<div class="tester"><div class="left">
      <h4 style="margin-top:0">Order ticket · ${esc(ticker(sym))} ${px ? `<span class="muted">${fmtPrice(px, sym)}</span>` : ""}</h4>
      ${replayPane() ? "" : marketShut(sym) ? `<p class="hint-text" id="ppWaits">The market is closed: a market order waits and fills at the next session's first price, and a limit or stop works from the session's first bar after it.</p>` : noTradeYet(sym) ? `<p class="hint-text" id="ppWaits">The session has no trade yet: a market order waits and fills at its first price.</p>` : ""}
      <div class="row-flex"><label class="field">Type<select id="ppType"><option value="market">Market</option><option value="limit">Limit</option><option value="stop">Stop</option></select></label><label class="field">Price<input id="ppPrice" type="number" step="any" value="${px ? Number(px.toPrecision(6)) : ""}" style="width:110px"></label><label class="field">Amount ($)<input id="ppAmt" type="number" step="any" value="1000" style="width:100px"></label></div>
      <div class="row-flex" style="margin-top:6px"><label class="field">Stop loss % (optional)<input id="ppSl" type="number" step="any" style="width:90px"></label><label class="field">Take profit % (optional)<input id="ppTp" type="number" step="any" style="width:90px"></label></div>
      <div class="row-flex" style="margin-top:10px"><button class="btn primary" id="ppBuy" style="background:var(--up);border-color:var(--up)">Buy</button><button class="btn primary" id="ppSell" style="background:var(--down);border-color:var(--down)">Sell / short</button></div>
      <h4>Account</h4><div class="row-flex"><label class="field">Starting balance<input id="ppInit" type="number" value="${esc(p.initial)}" style="width:110px"></label><label class="field">Fee % per trade<input id="ppFee" type="number" step="any" value="${esc(p.feePct)}" style="width:80px"${replayPane() ? "" : ' disabled title="The app keeps the live account\'s commission"'}></label><button class="btn danger" id="ppReset" style="align-self:end">Reset account</button></div>
      <p class="hint-text">${replayPane() ? `<b>Replay trading.</b> Orders fill at the replayed bars' prices in a separate practice account. Step or play the replay to fill limit and stop orders. Exit replay to go back to your live paper account.` : "Simulated fills at the live price, made by the app as prices arrive, also with this page closed. No real money, no exchange connection."}</p>
    </div><div class="right"><div class="stats" id="ppEq"></div>
      <h4>Positions</h4><table class="t"><thead><tr><th>Symbol</th><th>Side</th><th>Qty</th><th>Avg price</th><th>Last</th><th>P&amp;L</th><th></th></tr></thead><tbody id="ppPos"></tbody></table>
      <h4>Working orders</h4><table class="t"><thead><tr><th>Symbol</th><th>Side</th><th>Type</th><th>Price</th><th>Qty</th><th></th></tr></thead><tbody>${(replayPane() ? knownOrders(p) : liveOrders(p)).map((o) => `<tr><td><b>${esc(ticker(o.symbol))}</b></td><td>${esc(o.side)}</td><td>${esc(o.type)}${o.oco ? " (bracket)" : ""}</td><td>${o.type === "market" ? '<span class="muted">next session</span>' : fmtPrice(o.price, o.symbol)}</td><td>${fmtNum(o.qty, 4)}</td><td><button class="btn small" data-cancel="${esc(o.id)}">Cancel</button></td></tr>`).join("") || '<tr><td colspan="6" class="l muted">None.</td></tr>'}</tbody></table>
      <h4>Trade history</h4><table class="t"><thead><tr><th>Symbol</th><th>Side</th><th></th><th>Time</th><th>Price</th><th>Size</th><th>Net PnL</th><th>Return</th></tr></thead><tbody>${tradeRows(p)}</tbody></table>
      <h4>Balance history</h4><table class="t"><thead><tr><th>Time</th><th>Balance before</th><th>Balance after</th><th>Realized PnL</th><th class="l">Action</th></tr></thead><tbody>${balanceRows(p)}</tbody></table>
      <h4>Analytics</h4>${analyticsHTML(p)}
      <h4>Activity log</h4><table class="t"><thead><tr><th>Time</th><th class="l">Text</th></tr></thead><tbody>${activityRows(p)}</tbody></table>
      <h4>Order history</h4><table class="t"><thead><tr><th>Time</th><th>Symbol</th><th>Side</th><th>Qty</th><th>Price</th><th>Realised</th><th>Rate</th></tr></thead><tbody>${p.history
        .filter((h) => !h.conversion) // a conversion is no order: the Balance history has it
        .slice(0, 100)
        .map(
          (h) =>
            `<tr><td>${new Date(h.time).toLocaleString()}</td><td>${esc(ticker(h.symbol))}</td><td>${esc(h.side)}</td><td>${fmtNum(h.qty, 4)}</td><td>${h.cancelled ? "—" : fmtPrice(h.price, h.symbol)}</td><td class="${h.realized >= 0 ? "up" : "down"}">${h.realized ? fmtPrice(h.realized) + (h.currency && !h.rate ? ` ${esc(h.currency)}` : "") : ""}</td><td class="muted">${h.currency && h.rate ? `${esc(h.currency)} at ${h.rate.toFixed(6)}` : h.currency ? `no ${esc(h.currency)} rate` : ""}${h.priceKind ? ` · ${h.priceKind === "last" ? "last price" : esc(h.priceKind)}` : ""}${h.cancelled ? esc(h.note) : ""}</td></tr>`,
        )
        .join("")}</tbody></table>
    </div></div>`;
    drawPaperNumbers();
    const place = async (side) => {
      const type = $("#ppType").value,
        amt = Number($("#ppAmt").value);
      let cur = price(sym) ?? app.active?.bars.at(-1)?.close;
      if (!cur) {
        try {
          cur = (await api.quotes([sym]))[sym]?.price;
        } catch {
          /* none */
        }
      }
      if (!cur || !(amt > 0))
        return app.toast("Need a live price and an amount.", "err");
      // Amount is in the account's dollars: a contract's point value and its currency's rate count. The
      // replay account counts in the symbol's own money.
      const t = termsOf(sym);
      if (t.pointValue === -1) return app.toast(`The contract multiplier of ${ticker(sym)} isn't known, so it can't be traded.`, "err");
      const rate = replayPane() ? 1 : ccyRate(livePaper(), t.currency === "?" ? "" : t.currency);
      if (!rate) return app.toast(`There is no ${t.currency} to USD rate yet: try again in a moment.`, "err");
      const per = pointValue(t) * rate;
      const qty = amt / (cur * per);
      const sl = Number($("#ppSl").value),
        tp = Number($("#ppTp").value);
      const entry = type === "market" ? cur : Number($("#ppPrice").value);
      const exitSide = side === "buy" ? "sell" : "buy",
        dir = side === "buy" ? 1 : -1;
      if (!replayPane()) {
        // The live account: the server places it, and fills it as prices arrive.
        const order = { symbol: sym, side, type, qty: type === "market" ? qty : amt / (entry * per) };
        const refused = refusesOpening(livePaper(), sym, side, order.qty);
        if (refused) return app.toast(refused, "err");
        if (type !== "market") {
          if (!(entry > 0)) return app.toast("Set a price for the order.", "err");
          order.price = entry;
        }
        if (sl > 0) order.stopLoss = entry * (1 - (dir * sl) / 100);
        if (tp > 0) order.takeProfit = entry * (1 + (dir * tp) / 100);
        const waits = marketShut(sym) ? "the market is closed, so it fills at the next session's first price" : noTradeYet(sym) ? "the session has no trade yet, so it fills at the first one" : "";
        if ((await paperRoute(() => placeOrder(api.post, order))) && (type !== "market" || waits))
          app.toast(type === "market" ? `Market ${side} order placed: ${waits}.` : `${type} ${side} order placed.`);
        return;
      }
      // A position opened before point values counted can be closed or reversed, not added to, as on the
      // desktop.
      if (addsToOld(paper(), sym, side))
        return app.toast(`The position in ${ticker(sym)} was opened before point values counted, so it can't be added to: close it first.`, "err");
      const addBracket = (parent = null) => {
        const oco = sl > 0 && tp > 0 ? `oco${Date.now()}` : null;
        if (sl > 0)
          paper().orders.push({
            id: `o${Date.now()}s`,
            symbol: sym,
            side: exitSide,
            type: "stop",
            price: entry * (1 - (dir * sl) / 100),
            qty,
            oco,
            bracket: true,
            parent,
            note: "stop loss",
          });
        if (tp > 0)
          paper().orders.push({
            id: `o${Date.now()}t`,
            symbol: sym,
            side: exitSide,
            type: "limit",
            price: entry * (1 + (dir * tp) / 100),
            qty,
            oco,
            bracket: true,
            parent,
            note: "take profit",
          });
      };
      if (type === "market") {
        fill(sym, side, qty, cur);
        addBracket();
      } else {
        if (!(entry > 0)) return app.toast("Set a price for the order.", "err");
        const id = `o${Date.now()}`;
        paper().orders.push({
          id,
          symbol: sym,
          side,
          type,
          price: entry,
          qty: amt / (entry * per),
        });
        addBracket(id);
        app.toast(`${type} ${side} order placed.`);
      }
      app.persist();
      renderPaper();
      refreshQuotes();
    };
    $("#ppBuy").onclick = () => place("buy");
    $("#ppSell").onclick = () => place("sell");
    $("#ppReset").onclick = () => {
      if (
        !confirm(
          "Reset the paper account? Positions, orders and history are cleared.",
        )
      )
        return;
      if (!replayPane()) return paperRoute(() => api.post("/api/paper/reset", { initial: Number($("#ppInit").value) || 100000 }));
      app.state.replayPaper = {
        initial: Number($("#ppInit").value) || 100000,
        balance: Number($("#ppInit").value) || 100000,
        feePct: Number($("#ppFee").value) || 0,
        positions: {},
        orders: [],
        history: [],
      };
      app.persist();
      renderPaper();
    };
    $("#ppFee").onchange = (e) => {
      if (!replayPane()) return; // the live account's commission is the app's
      paper().feePct = Number(e.target.value) || 0;
      app.persist();
    };
    // Close, Reverse and Cancel each ask first (askTrade), unless One-click trading is on.
    bottom.onclick = (e) => {
      const replay = !!replayPane();
      const close = e.target.closest("[data-close]")?.dataset.close;
      if (close) askTrade("close", close, null, replay);
      const reverse = e.target.closest("[data-reverse]")?.dataset.reverse;
      if (reverse) askTrade("reverse", reverse, null, replay);
      const cancel = e.target.closest("[data-cancel]")?.dataset.cancel;
      if (cancel) askTrade("cancel", null, cancel, replay);
    };
  }

  // ---------- the confirmations (measurements 50.3, 50.4 item 8) ----------
  // Closing or reversing a position and cancelling an order each ask first, in a dialog with Discard and
  // Confirm, as tradingview.com does; Close position can close a part. One-click trading (the app's
  // Settings › Trading, off at first) skips them.
  const oneClick = () => app.state.settings?.trading?.oneClick === true;
  const accountOf = (replay) => (replay ? replayAccount() : livePaper());
  const afterReplayChange = () => {
    app.persist();
    if (bottomTab === "paper" && !bottomEl.classList.contains("collapsed")) renderPaper();
  };
  // doTrade is what a confirmation confirms: one close of qty (all of the position for 0), one reverse or
  // one cancel. The live account's are the server's; the replay account's are made here.
  function doTrade(kind, sym, id, replay, qty) {
    const enc = encodeURIComponent;
    if (!replay) {
      if (kind === "close") return paperRoute(() => api.post(`/api/paper/positions/${enc(sym)}/close`, { qty }));
      if (kind === "reverse") return paperRoute(() => api.post(`/api/paper/positions/${enc(sym)}/reverse`, {}));
      return paperRoute(() => api.del(`/api/paper/orders/${enc(id)}`));
    }
    const p = replayAccount();
    if (kind === "close") {
      const pos = p.positions[sym];
      if (!pos) return;
      const rp = replayPane();
      const px = (rp && sym === rp.cfg.symbol ? rp.bars[rp.replay.index]?.close : null) ?? pos.avg;
      const all = !(qty > 0) || qty >= Math.abs(pos.qty);
      // A part closed leaves its stop loss and take profit, shrunk to what is left (fill's syncBrackets).
      fill(sym, pos.qty > 0 ? "sell" : "buy", all ? Math.abs(pos.qty) : qty, px, "closed", rp ? null : p); // at the replayed bar's time
      if (all) dropOrders(p, (o) => o.symbol === sym);
    } else if (kind === "cancel") {
      // An entry's take profit and stop loss go with it.
      dropOrders(p, (o) => o.id === id || o.parent === id);
    }
    afterReplayChange();
  }
  function askTrade(kind, sym, id, replay) {
    const p = accountOf(replay);
    const order = kind === "cancel" ? knownOrders(p).find((o) => o.id === id) : null;
    if (kind === "cancel" && !order) return;
    if (order) sym = order.symbol;
    const pos = kind === "cancel" ? null : p.positions[sym];
    if (kind !== "cancel" && !pos?.qty) return;
    if (kind === "reverse" && replay) return;
    if (oneClick()) return doTrade(kind, sym, id, replay, 0);
    const long = pos?.qty > 0, asked = pos?.qty; // the dialog names this quantity: another at Confirm is refused
    const held = pos ? `${long ? "Long" : "Short"} ${qtyText(pos.qty)} @ ${fmtPrice(pos.avg, sym)}` : "";
    let title = "Close position", body = `<p><b>${esc(sym)}</b></p><p>${esc(held)}</p><label><input type="checkbox" id="taPartial"> Partial close</label><label class="field hidden" id="taQtyRow">Quantity<input id="taQty" type="number" step="any" value="${exactQty(pos?.qty || 0)}"></label>`;
    if (kind === "reverse") {
      title = "Reverse position";
      const exits = knownOrders(p).some((o) => o.symbol === sym && !o.parent && (o.bracket || o.note === "take profit" || o.note === "stop loss"));
      body = `<p><b>Reverse ${esc(sym)} position?</b></p><p>${esc(held)}</p><p class="muted">One market order to ${long ? "sell" : "buy"} ${qtyText(2 * pos.qty)}.</p>${exits ? '<p class="muted">The position\'s take profit and stop loss are cancelled.</p>' : ""}`;
    } else if (kind === "cancel") {
      title = "Cancel order";
      const name = order.note === "stop loss" ? "Stop loss" : order.note === "take profit" ? "Take profit" : order.type === "limit" ? "Limit" : "Stop";
      const brackets = knownOrders(p).some((o) => o.parent === order.id);
      body = `<p><b>${esc(sym)}</b></p><p>${order.side === "sell" ? "Sell" : "Buy"} ${name} ${qtyText(order.qty)} @ ${fmtPrice(order.price, sym)}</p>${brackets ? '<p class="muted">Its take profit and stop loss are cancelled with it.</p>' : ""}`;
    }
    const card = app.modal(title, `<div class="trade-ask">${body}<p class="err hidden" id="taErr"></p></div>`, {
      foot: '<button class="btn" id="taDiscard">Discard</button><button class="btn primary" id="taConfirm">Confirm</button>',
    });
    const q = (sel) => card.querySelector(sel);
    if (kind === "close")
      q("#taPartial").onchange = (e) => {
        q("#taQtyRow").classList.toggle("hidden", !e.target.checked);
        q("#taErr").classList.add("hidden");
        if (e.target.checked) q("#taQty").select();
      };
    // The dialog answers once: after Discard or Confirm nothing of it sends anything.
    let answered = false;
    q("#taDiscard").onclick = () => {
      answered = true;
      app.closeModal();
    };
    const confirmed = () => {
      if (answered) return;
      let qty = 0;
      if (kind !== "cancel") {
        // A position that grew, shrank, closed or turned while the dialog was open isn't touched.
        const now = accountOf(replay).positions[sym];
        if (!now?.qty || now.qty !== asked) {
          answered = true;
          app.closeModal();
          return app.toast(`The position in ${ticker(sym)} changed: nothing was sent.`, "err");
        }
        if (kind === "close" && q("#taPartial").checked) {
          const part = partialQty(q("#taQty").value, Math.abs(now.qty));
          if (part.error) {
            q("#taErr").textContent = part.error;
            return q("#taErr").classList.remove("hidden");
          }
          qty = part.all ? 0 : part.qty;
        }
      }
      answered = true;
      app.closeModal();
      doTrade(kind, sym, id, replay, qty);
    };
    q("#taConfirm").onclick = confirmed;
    // Enter in the quantity confirms; on a button it is the button's own click. Nothing listens on the
    // card, which the next dialog shares.
    if (kind === "close")
      q("#taQty").onkeydown = (e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          confirmed();
        }
      };
    q("#taConfirm").focus();
  }

  // ---------- the lines on the charts (measurements 50.3, 50.4 items 6 and 7) ----------
  // Each chart draws its symbol's position and working orders: a chart in replay the replay account's, the
  // others the live account's. An order's line that was dragged stays where it was dropped with a ✓ and a ↶,
  // and nothing is sent until the ✓; with One-click trading the drop sends it.
  let lineDrag = null; // { id, replay, price, live (still held), sent }
  const paneLines = (pane) => {
    const sym = pane.cfg.symbol, replay = !!pane.replay;
    const p = toBalance(replay ? app.state.replayPaper : app.state.paper);
    if (!p?.positions || !Array.isArray(p.orders)) return [];
    const pos = p.positions[sym];
    const b = !replay && books[sym];
    const quote = pos && b && Date.now() - b.at < 10000 ? (pos.qty > 0 ? b.bid : b.ask) : null; // a long at the bid, a short at the ask
    const last = replay ? pane.bars[pane.replay.index]?.close : (quote ?? app.prices[sym] ?? pane.bars.at(-1)?.close);
    // Settings › Trading's "Reverse position button" and "Trading controls", as the desktop app reads them.
    const set = app.state.settings?.trading;
    return tradeLines(p, sym, { mark: last ?? null, rate: (c) => ccyRate(p, c), currency: ccy(p), reverse: !replay && set?.reverse !== false && tradable(sym),
      always: set?.controls === "always",
      drag: lineDrag && lineDrag.replay === replay ? lineDrag : null });
  };
  const sendDrag = async () => {
    const d = lineDrag;
    d.sent = true;
    if (d.replay) {
      const o = knownOrders(replayAccount()).find((x) => x.id === d.id);
      if (o) o.price = d.price;
      afterReplayChange();
    } else {
      await paperRoute(() => api.patch(`/api/paper/orders/${encodeURIComponent(d.id)}`, { price: d.price }));
    }
    if (lineDrag === d) lineDrag = null;
  };
  const lineHandlers = (pane) => {
    const replay = !!pane.replay, sym = pane.cfg.symbol;
    const orderOf = (id) => id.slice("order:".length);
    return {
      act: (id, act) => {
        if (id === POSITION_LINE) return act === "close" || act === "reverse" ? askTrade(act, sym, null, replay) : null;
        const oid = orderOf(id), d = lineDrag;
        if (act === "close") askTrade("cancel", null, oid, replay);
        else if (act === "confirm" && d && d.id === oid && d.replay === replay && !d.live && !d.sent) sendDrag();
        else if (act === "discard" && d && d.id === oid && d.replay === replay && !d.sent) lineDrag = null;
      },
      drag: (id, price) => {
        if (lineDrag?.sent) return;
        lineDrag = { id: orderOf(id), replay, price: dropPrice(price, pane.shown.at(-1)?.close, pane.cfg.symbol), live: true };
      },
      drop: (id, price) => {
        if (lineDrag?.sent) return;
        lineDrag = { id: orderOf(id), replay, price: dropPrice(price, pane.shown.at(-1)?.close, pane.cfg.symbol) };
        if (oneClick()) sendDrag();
      },
      // The browser took the gesture away: the line is back at the order's price and nothing is sent.
      cancel: (id) => {
        if (lineDrag?.live && lineDrag.id === orderOf(id)) lineDrag = null;
      },
    };
  };
  const lineFrame = () => {
    // A dragged line whose order filled or was cancelled meanwhile is forgotten.
    if (lineDrag && !lineDrag.live && !knownOrders(accountOf(lineDrag.replay)).some((o) => o.id === lineDrag.id)) lineDrag = null;
    for (const pane of app.panes) {
      if (pane.main) drawTradeLines(pane, paneLines(pane), lineHandlers(pane));
    }
    requestAnimationFrame(lineFrame);
  };
  if (typeof requestAnimationFrame === "function") requestAnimationFrame(lineFrame);

  // ======================= INDICATOR EDITOR =======================
  const TEMPLATE = `export default {
  name: 'EMA ribbon squeeze',
  overlay: true, // true = drawn on the price chart, false = its own pane
  inputs: [
    { key: 'fast', label: 'Fast EMA', type: 'int', default: 8 },
    { key: 'slow', label: 'Slow EMA', type: 'int', default: 34 },
  ],
  outputs: [
    { key: 'fast', label: 'Fast', kind: 'line', color: '#26a69a' },
    { key: 'slow', label: 'Slow', kind: 'line', color: '#ef5350' },
  ],
  // bars: [{ time, open, high, low, close, volume }], p: your inputs,
  // ta: sma, ema, rma, wma, hma, rsi, atr, stdev, highest, lowest, crossover, crossunder, source, compute(...)
  calc(bars, p, ta) {
    const close = ta.source(bars, 'close');
    const fast = ta.ema(close, p.fast), slow = ta.ema(close, p.slow);
    const up = ta.crossover(fast, slow);
    return {
      fast,
      slow,
      markers: bars.filter((b, i) => up[i]).map((b) => ({ time: b.time, position: 'belowBar', shape: 'arrowUp', color: '#26a69a', text: 'Cross' })),
    };
  },
};
`;
  let edFile = null;
  const edListHtml = (list) =>
    list.map((c) => `<div class="card" data-file="${esc(c.file)}"><div class="top"><span>${esc(c.file)}</span><span class="row-flex"><button class="btn small" data-act="open">Edit</button><button class="btn small" data-act="add">Add to chart</button><button class="btn small danger" data-act="del">Delete</button></span></div>${c.error ? `<div class="sub down" style="white-space:pre-line">${esc(c.error)}</div>` : ""}</div>`).join("") || '<p class="hint-text">None yet.</p>';
  async function renderEditor() {
    let list = [];
    try {
      list = await api.get("/api/custom");
    } catch {
      /* none */
    }
    bottom.innerHTML = `<div class="tester"><div class="left"><div class="row-flex"><button class="btn primary" id="edNew">New indicator</button></div>
      <h4>Your indicators</h4><div id="edList">${edListHtml(list)}</div>
      <p class="hint-text">Each indicator is a small JavaScript file in the app's <code>custom</code> folder, in the format in <code>docs/custom-indicators.md</code> (start from <code>docs/indicator-template.js</code>). Each one is checked for format before it's saved. An indicator is a program that runs on your computer with the app's access to your files, so only add code you wrote, your agent wrote, or you've read. You can also ask your AI agent: "add an indicator to TradeCraft that…" and it will write the file for you.</p></div>
      <div class="right"><div class="row-flex"><input class="in" id="edName" placeholder="Indicator name" style="flex:1"><button class="btn" id="edSave">Save</button><button class="btn primary" id="edSaveAdd">Save and add to chart</button></div><textarea class="in" id="edCode" spellcheck="false" style="flex:1;min-height:220px"></textarea><div id="edErr" class="down" style="white-space:pre-line"></div></div></div>`;
    const code = $("#edCode");
    code.value = TEMPLATE;
    $("#edName").value = "EMA ribbon squeeze";
    code.onkeydown = (e) => {
      if (e.key !== "Tab") return;
      e.preventDefault();
      const s = code.selectionStart;
      code.setRangeText("  ", s, code.selectionEnd, "end");
    };
    $("#edNew").onclick = () => {
      edFile = null;
      code.value = TEMPLATE.replace("'EMA ribbon squeeze'", "'My indicator'");
      $("#edName").value = "My indicator";
    };
    const save = async (add) => {
      $("#edErr").textContent = "";
      const name = $("#edName").value.trim() || "indicator";
      let src = code.value;
      try {
        const r = await api.post("/api/custom", { name, code: src });
        const def = await app.importCustom(r.file);
        if (!def)
          throw new Error(
            "Saved, but the browser could not load it. Check the code.",
          );
        app.toast(`Saved ${r.file}`);
        if (add) app.active.addIndicator(def.id);
        else app.panes.forEach((p) => p.render(false));
        edFile = r.file;
        renderEditorList();
      } catch (e) {
        $("#edErr").textContent = e.message;
      }
    };
    $("#edSave").onclick = () => save(false);
    $("#edSaveAdd").onclick = () => save(true);
    $("#edList").onclick = async (e) => {
      const btn = e.target.closest("[data-act]");
      if (!btn) return;
      const file = btn.closest("[data-file]").dataset.file;
      if (btn.dataset.act === "open") {
        code.value = await (
          await fetch(`/custom/${encodeURIComponent(file)}?v=${Date.now()}`)
        ).text();
        $("#edName").value = file.replace(/\.js$/, "").replace(/-/g, " ");
        edFile = file;
      }
      if (btn.dataset.act === "add") {
        const def = await app.importCustom(file);
        if (def) app.active.addIndicator(def.id);
      }
      if (btn.dataset.act === "del" && confirm(`Delete ${file}?`)) {
        await api.del(`/api/custom/${encodeURIComponent(file)}`);
        renderEditor();
      }
    };
  }
  const renderEditorList = async () => {
    const box = $("#edList");
    if (box) box.innerHTML = edListHtml(await api.get("/api/custom").catch(() => []));
  };

  // Limit and stop orders in the replay account fill when a replayed bar's range reaches them.
  function checkReplayOrders(pane, bar) {
    if (!app.state.replayPaper?.orders.length) return;
    const p = replayAccount();
    for (const o of knownOrders(p)) {
      if (o.symbol !== pane.cfg.symbol) continue;
      let px = null;
      if (o.type === "limit" && o.side === "buy" && bar.low <= o.price) px = Math.min(o.price, bar.open);
      if (o.type === "limit" && o.side === "sell" && bar.high >= o.price) px = Math.max(o.price, bar.open);
      if (o.type === "stop" && o.side === "buy" && bar.high >= o.price) px = Math.max(o.price, bar.open);
      if (o.type === "stop" && o.side === "sell" && bar.low <= o.price) px = Math.min(o.price, bar.open);
      if (px == null) continue;
      if (cancelIfAddsToOld(p, o, bar.time * 1000, px)) {
        app.persist();
        app.toast(`Paper ${o.type} order cancelled: it can't add to a position opened before point values counted.`, "err");
        continue;
      }
      dropOrders(p, (x) => x === o || (o.oco && x.oco === o.oco));
      fill(o.symbol, o.side, o.qty, px, o.note || `${o.type} order`, null, o.id);
    }
  }
  let paperRenderAt = 0;
  P.onReplayBar = (pane, bar) => {
    if (pane !== app.active || !bar) return;
    checkReplayOrders(pane, bar);
    if (bottomTab === "paper" && !bottomEl.classList.contains("collapsed") && Date.now() - paperRenderAt > 250) { paperRenderAt = Date.now(); renderPaper(); }
  };
  P.onReplayChange = () => {
    if (bottomTab === "paper" && !bottomEl.classList.contains("collapsed")) renderPaper();
  };

  // ---------- hooks for the app ----------
  P.showBottom = showBottom;
  P.openAlertDialog = openAlertDialog;
  let lastSymbol = null;
  P.onActiveChange = () => {
    if (sideTab === "watchlist") drawRows();
    const sym = app.active?.cfg.symbol;
    if (sym !== lastSymbol) {
      lastSymbol = sym;
      if (sideTab === "news") renderNews(side, app);
      if (!bottomEl.classList.contains("collapsed") && bottomTab === "seasonals") renderSeasonals(bottom, app);
      if (!bottomEl.classList.contains("collapsed") && bottomTab === "financials") renderFinancials(bottom, app);
    }
    if (bottomTab === "paper" && !bottomEl.classList.contains("collapsed"))
      renderPaper();
  };
  // The server changed the live account: draw it.
  P.onPaper = () => {
    if (bottomTab === "paper" && !bottomEl.classList.contains("collapsed") && !replayPane()) renderPaper();
  };
  P.onAlertFired = () => {
    if (sideTab === "alerts") renderAlerts();
  };
  P.onTheme = () => {
    renderBottom();
  };
  showSide("watchlist");
  return P;
}

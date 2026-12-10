import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import { Saver } from "../js/persist.js";
import { itemsMissingFrom, mergeDrawings } from "../js/drawings-merge.js";

const SYM = "US:AAPL";
const d = (id, price = 10, extra = {}) => ({
  id,
  type: "hline",
  points: [{ time: 1, price }],
  ...extra,
});

// The server's drawings merge, as Store.Patch does it on the Go side: a
// symbol in the patch replaces that symbol's whole stored list.
function mergePatch(server, patch) {
  for (const [k, v] of Object.entries(patch)) {
    if (k !== "drawings" || !v) server[k] = v;
    else
      for (const [sym, list] of Object.entries(v)) {
        if (list === null) delete server.drawings[sym];
        else (server.drawings ||= {})[sym] = list;
      }
  }
}

// One browser tab on `server`, as persist.test.mjs builds them, plus the
// fetchDrawings the Saver uses to get the server's current drawings before
// sending this tab's. PATCHes and (in gated mode) fetches wait for the test.
function tab(server, { gatedFetches = false, loaded = null } = {}) {
  const patches = [], errors = [], fetches = [];
  let fetchAttempts = 0, fetchError = null;
  const state = structuredClone(loaded || server);
  const saver = new Saver({
    state,
    ready: async () => {},
    fetchDrawings: () => {
      fetchAttempts++;
      if (fetchError) return Promise.reject(new Error(fetchError));
      if (!gatedFetches) return Promise.resolve(structuredClone(server.drawings || {}));
      return new Promise((resolve) => fetches.push(() => resolve(structuredClone(server.drawings || {}))));
    },
    patch: (patch, keepalive) => {
      const body = structuredClone(patch);
      return new Promise((resolve, reject) =>
        patches.push({
          body,
          keepalive,
          ok() { mergePatch(server, body); resolve(); },
          fail: () => reject(new Error("no server")),
        }),
      );
    },
    onError: (e) => errors.push(e.message),
    delay: 400,
    retry: 5000,
  });
  return {
    state, patches, errors, fetches, saver,
    get fetchAttempts() { return fetchAttempts; },
    setFetchError: (e) => (fetchError = e),
    resolveFetch: async (i = 0) => { fetches[i](); fetches.splice(i, 1); await settle(); },
    tick: async (ms) => { tRef.mock.timers.tick(ms); await settle(); await settle(); },
  };
}

let tRef;
beforeEach((t) => { tRef = t; t.mock.timers.enable({ apis: ["setTimeout"] }); });
const settle = async () => { for (let i = 0; i < 5; i++) await new Promise((r) => setImmediate(r)); };

const serverWith = (...items) => ({ layout: "1", drawings: { [SYM]: items } });

test("moving one drawing keeps drawings another tab added after this page loaded", async () => {
  const a = d("a", 10), aMoved = d("a", 11), b = d("b", 20), c = d("c", 30);
  const server = serverWith(a, b, c);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [aMoved];
  saver.changed();
  await tick(400);
  assert.equal(patches.length, 1);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [aMoved, b, c]);
});

test("deleting a drawing here removes only that drawing", async () => {
  const a = d("a", 10), b = d("b", 20), c = d("c", 30);
  const server = serverWith(a, b, c);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a, b) });
  state.drawings[SYM] = [b];
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [b, c]);
});

test("a drawing changed elsewhere and not here keeps the other side's version and unknown keys", async () => {
  const a = d("a", 10), b = d("b", 20);
  const bTheirs = d("b", 25, { style: { width: 3 }, futureField: "keep me" });
  const server = serverWith(a, bTheirs);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a, b) });
  state.drawings[SYM] = [d("a", 11), b]; // this tab moved a only; b is as loaded
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), bTheirs]);
});

test("an id-less drawing on the server is kept as it is", async () => {
  const a = d("a", 10);
  const idless = { type: "note", points: [{ time: 2, price: 5 }], owner: "desktop" };
  const server = serverWith(a, idless);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [d("a", 11)];
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), idless]);
});

test("a drawing created here is added without dropping the server's", async () => {
  const a = d("a", 10), b = d("b", 20), created = d("new", 99);
  const server = serverWith(a, b);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [a, created];
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, b, created]);
});

test("a second save still keeps drawings added between saves", async () => {
  const a = d("a", 10), b = d("b", 20), c = d("c", 30);
  const server = serverWith(a, b);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [d("a", 11)];
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  server.drawings[SYM].push(c);          // another tab adds c
  state.drawings[SYM] = [];               // this tab deletes a
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [b, c]);
});

test("a drawing merged in but never visible isn't deleted when the only visible drawing is deleted", async () => {
  const a = d("a", 10), b = d("b", 20);
  const server = serverWith(a);
  const { state, patches, saver, tick } = tab(server);
  server.drawings[SYM].push(b);           // added elsewhere after this tab loaded
  state.drawings[SYM] = [d("a", 11)];     // move a: the save merges b in, unseen
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), b]);
  state.drawings[SYM] = [];               // delete the only drawing this page shows
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [b], "b was never visible here, so it isn't this tab's to delete");
});

test("clearing drawings removes only what this page could see", async () => {
  const a = d("a", 10), b = d("b", 20), c = d("c", 30);
  const server = serverWith(a, b);
  const { state, patches, saver, tick } = tab(server);
  server.drawings[SYM].push(c);           // unseen by this tab
  state.drawings[SYM] = [d("a", 11), b];  // a save, which merges c in unseen
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  state.drawings[SYM] = [];               // "clear drawings" on this symbol
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [c]);
});

test("two tabs saving in the same round trip don't lose each other's new drawing", async () => {
  const a = d("a", 10), x = d("x", 1), y = d("y", 2);
  const server = serverWith(a);
  const A = tab(server, { gatedFetches: true });
  const B = tab(server, { gatedFetches: true });
  A.state.drawings[SYM] = [a, x];
  B.state.drawings[SYM] = [a, y];
  A.saver.changed();
  B.saver.changed();
  await A.tick(400); // both fetch [a] before either PATCH lands
  assert.equal(A.fetches.length + B.fetches.length, 2);
  await A.resolveFetch(0);
  await B.resolveFetch(0);
  assert.equal(A.patches.length, 1);
  assert.equal(B.patches.length, 1);
  A.patches[0].ok(); // server gains x; A's verification fetch is held
  await settle();
  B.patches[0].ok(); // B's stale list overwrites the server, losing x
  await settle();
  assert.deepEqual(server.drawings[SYM].map((i) => i.id), ["a", "y"]);
  await A.resolveFetch(0); // A verifies: x is missing, so A merges again and resends
  await B.resolveFetch(0); // B verifies: what B sent is there
  await settle();
  assert.equal(A.patches.length, 2, "A re-sends the merged list including x and y");
  A.patches[1].ok();
  await settle();
  await A.resolveFetch(0);
  await settle();
  assert.deepEqual(server.drawings[SYM].map((i) => i.id), ["a", "y", "x"], "neither new drawing is lost");
});

test("a failed fetch of the server drawings sends nothing and retries with backoff, telling once", async () => {
  const a = d("a", 10), b = d("b", 20);
  const server = serverWith(a, b);
  const tab1 = tab(server, { loaded: serverWith(a) });
  const { state, patches, errors, saver, tick } = tab1;
  state.drawings[SYM] = [d("a", 11)];
  tab1.setFetchError("server down");
  saver.changed();
  await tick(400);
  assert.equal(patches.length, 0, "nothing is sent when the server's drawings can't be fetched");
  assert.deepEqual(errors, ["server down"]);
  const tries = tab1.fetchAttempts;
  await tick(4999);
  assert.equal(tab1.fetchAttempts, tries, "no retry before the backoff");
  await tick(1);
  assert.equal(tab1.fetchAttempts, tries + 1, "retried after 5 s");
  assert.deepEqual(errors, ["server down"], "not told again");
  tab1.setFetchError(null);
  await tick(9999);
  assert.equal(patches.length, 0, "the next wait is twice as long");
  await tick(1);
  assert.equal(patches.length, 1);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), b]);
});

test("leaving sends no drawings, sends other keys, and says the drawings may be lost", async () => {
  const a = d("a", 10), b = d("b", 20);
  const server = serverWith(a, b);
  server.layout = "1";
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a) });
  state.layout = "2v";
  state.drawings[SYM] = [d("a", 11)];
  saver.changed();
  // No fetch-merge is possible while the page closes, and the server has no
  // per-drawing form, so the drawings are not sent at all on this path.
  assert.equal(saver.leave(), false);
  assert.deepEqual(patches.map((p) => p.body), [{ layout: "2v" }]);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, b], "the stale list was not sent over the server's");
  // The page stayed after all (back-forward cache): the drawings save merges.
  await tick(400);
  assert.equal(patches.length, 2);
  assert.deepEqual(patches[1].body, { drawings: { [SYM]: [d("a", 11), b] } });
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), b]);
});

test("leaving with only drawings changed sends nothing at all", async () => {
  const a = d("a", 10), b = d("b", 20);
  const server = serverWith(a, b);
  const { state, patches, saver } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [d("a", 11)];
  saver.changed();
  assert.equal(saver.leave(), false);
  assert.equal(patches.length, 0);
  assert.deepEqual(server.drawings[SYM], [a, b]);
});

test("an edit made while a save is in flight is merged and sent after it", async () => {
  const a = d("a", 10), b = d("b", 20);
  const server = serverWith(a, b);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [d("a", 11)];
  saver.changed();
  await tick(400);
  assert.equal(patches.length, 1);
  state.drawings[SYM] = [d("a", 12)]; // edited again while the PATCH is under way
  saver.changed();
  await tick(10000);
  assert.equal(patches.length, 1, "never beside the PATCH under way");
  patches[0].ok();
  await settle();
  await tick(0);
  assert.equal(patches.length, 2);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 12), b]);
});

test("duplicate ids on the server keep their second copy", async () => {
  const first = d("a", 10), second = d("a", 20, { note: "second copy" });
  const server = serverWith(first, second);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(first) });
  state.drawings[SYM] = [d("a", 11)]; // this page has and moves the first copy only
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), second]);
});

test("both sides editing one drawing keeps the server's new keys", async () => {
  const base = { id: "a", type: "hline", points: [{ time: 1, price: 10 }], color: "red", text: "hi" };
  const theirs = { ...structuredClone(base), points: [{ time: 1, price: 99 }], style: { width: 3 }, futureField: "keep me" };
  const server = serverWith(theirs);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(base) });
  state.drawings[SYM] = [{ ...structuredClone(base), color: "blue" }]; // this page recolors only
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [
    { id: "a", type: "hline", points: [{ time: 1, price: 99 }], color: "blue", text: "hi", style: { width: 3 }, futureField: "keep me" },
  ]);
});

test("mergeDrawings resolves a drawing both sides edited key by key", () => {
  const base = { id: "a", type: "hline", points: [{ time: 1, price: 10 }], color: "red", text: "hi" };
  const theirs = { ...structuredClone(base), points: [{ time: 1, price: 99 }], text: "theirs", futureField: "keep me" };
  const mine = { id: "a", type: "hline", points: structuredClone(base.points), color: "blue" };
  assert.deepEqual(mergeDrawings([theirs], [mine], [base]), [
    { id: "a", type: "hline", points: [{ time: 1, price: 99 }], color: "blue", futureField: "keep me" },
  ]);
});

test("mergeDrawings matches duplicate ids by occurrence", () => {
  const first = d("a", 10), second = d("a", 20), secondMoved = d("a", 21);
  // This page has both copies and moves the second.
  assert.deepEqual(mergeDrawings([first, second], [first, secondMoved], [first, second]), [first, secondMoved]);
  // This page has one copy and clears it: the server's second copy, which it never had, stays.
  assert.deepEqual(mergeDrawings([first, second], [], [first]), [second]);
  // This page ends with one of two copies it had: one copy stays (occurrences are matched in
  // order, so which of the two it was is indistinguishable, and either way one copy remains).
  assert.deepEqual(mergeDrawings([first, second], [second], [first, second]), [second]);
});

test("mergeDrawings leaves server-dropped drawings dropped unless this page changed them", () => {
  const a = d("a", 10);
  assert.deepEqual(mergeDrawings([], [a], [a]), []);
  assert.deepEqual(mergeDrawings([], [d("a", 11)], [a]), [d("a", 11)]);
});

test("itemsMissingFrom finds sent items a concurrent send overwrote", () => {
  const a = d("a", 10), b = d("b", 20);
  const idless = { type: "note", points: [{ time: 2, price: 5 }] };
  assert.deepEqual(itemsMissingFrom([a, b, idless], [d("b", 99), idless]), [a]);
  assert.deepEqual(itemsMissingFrom([a, a], [a]), [a]);
  assert.deepEqual(itemsMissingFrom([a], [a, b]), []);
});

test("App.saveDrawings keeps every field of a drawing and drops only done", async () => {
  globalThis.window = { LightweightCharts: {} }; // as panekeys.test.mjs: app.js boots on import
  globalThis.fetch = () => new Promise(() => {}); // never answers, so the booted App touches no page
  const { App } = await import("../js/app.js");
  const app = new App();
  app.panes = [];
  app.state = { drawings: {}, panes: [] };
  app.saver = { changed() {} };
  const item = { id: "a", type: "hline", points: [{ time: 1, price: 1 }], style: { width: 2 }, futureField: "keep me", done: true };
  app.saveDrawings(SYM, [item]);
  assert.deepEqual(app.state.drawings[SYM], [
    { id: "a", type: "hline", points: [{ time: 1, price: 1 }], style: { width: 2 }, futureField: "keep me" },
  ]);
  item.style.width = 9;
  assert.equal(app.state.drawings[SYM][0].style.width, 2, "the saved copy is a clone");
});

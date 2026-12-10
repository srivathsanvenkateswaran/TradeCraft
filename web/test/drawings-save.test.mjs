import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import { Saver } from "../js/persist.js";
import { adoptInto, mergeDrawings } from "../js/drawings-merge.js";

const SYM = "US:AAPL";
const d = (id, price = 10, extra = {}) => ({
  id,
  type: "hline",
  points: [{ time: 1, price }],
  ...extra,
});

// The server's drawings merge, as Store.PatchIf does it on the Go side: a symbol in the patch replaces
// that symbol's whole stored list, and a patch that names a revision is refused whole, with 409, when
// the drawings aren't the ones of that revision.
const revOf = (server) => JSON.stringify(server.drawings || {});
function mergePatch(server, patch, rev) {
  if (rev !== undefined && rev !== revOf(server))
    throw Object.assign(new Error("the drawings changed since this page read them"), { status: 409 });
  for (const [k, v] of Object.entries(patch)) {
    if (k !== "drawings" || !v) server[k] = v;
    else
      for (const [sym, list] of Object.entries(v)) {
        if (list === null) delete server.drawings[sym];
        else (server.drawings ||= {})[sym] = list;
      }
  }
}

// One browser tab on `server`, as persist.test.mjs builds them, plus the fetchDrawings the Saver uses
// to get the server's current drawings and their revision before sending this tab's. PATCHes and (in
// gated mode) fetches wait for the test. `shown` is the symbols the Saver told the page to draw again.
function tab(server, { gatedFetches = false, loaded = null } = {}) {
  const patches = [], errors = [], fetches = [], shown = [];
  let fetchAttempts = 0, fetchError = null;
  const state = structuredClone(loaded || server);
  const read = () => ({ rev: revOf(server), drawings: structuredClone(server.drawings || {}) });
  const saver = new Saver({
    state,
    ready: async () => {},
    fetchDrawings: () => {
      fetchAttempts++;
      if (fetchError) return Promise.reject(new Error(fetchError));
      if (!gatedFetches) return Promise.resolve(read());
      return new Promise((resolve) => fetches.push(() => resolve(read())));
    },
    patch: (patch, keepalive, rev) => {
      const body = structuredClone(patch);
      return new Promise((resolve, reject) =>
        patches.push({
          body,
          keepalive,
          rev,
          ok() {
            try {
              mergePatch(server, body, rev);
              resolve();
            } catch (e) {
              reject(e);
            }
          },
          fail: () => reject(new Error("no server")),
          // The server takes it (unless its revision is stale), but the answer never comes.
          lose() {
            try {
              mergePatch(server, body, rev);
            } catch {}
            reject(new Error("timeout"));
          },
        }),
      );
    },
    onDrawings: (symbols) => shown.push(...symbols),
    onError: (e) => errors.push(e.message),
    delay: 400,
    retry: 5000,
  });
  return {
    state, patches, errors, fetches, saver, shown,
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
  assert.deepEqual(state.drawings[SYM], [d("a", 11), b]); // the first save showed b here
  state.drawings[SYM] = [b];              // this tab deletes a
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [b, c]);
});

test("a drawing merged in from the server is shown after the save, and is then this page's to delete", async () => {
  const a = d("a", 10), b = d("b", 20);
  const server = serverWith(a);
  const { state, patches, saver, shown, tick } = tab(server);
  server.drawings[SYM].push(b);           // added elsewhere after this tab loaded
  state.drawings[SYM] = [d("a", 11)];     // move a: the save merges b in
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), b]);
  assert.deepEqual(state.drawings[SYM], [d("a", 11), b], "the page has the list the server has");
  assert.deepEqual(shown, [SYM]);
  await tick(10000);
  assert.equal(patches.length, 1, "showing the server's list is nothing to save");
  state.drawings[SYM] = [b];              // delete a
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [b]);
  assert.deepEqual(shown, [SYM], "a save that changes nothing here doesn't draw again");
});

test("clearing removes what this page shows, keeps what it never saw and then shows that", async () => {
  const a = d("a", 10), b = d("b", 20), c = d("c", 30);
  const server = serverWith(a, b);
  const { state, patches, saver, tick } = tab(server);
  server.drawings[SYM].push(c);           // unseen by this tab
  state.drawings[SYM] = [];               // "clear drawings" on this symbol
  saver.changed();
  await tick(400);
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [c], "c was never on this page, so it isn't this tab's to delete");
  assert.deepEqual(state.drawings[SYM], [c], "and the page shows it from here on");
  state.drawings[SYM] = [];               // cleared again, with everything in view
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [], "nothing comes back on a reload");
  assert.deepEqual(state.drawings[SYM], []);
});

test("a second tab whose send lands after the first tab's whole save is refused, merges again and keeps both new drawings", async () => {
  const a = d("a", 10), x = d("x", 1), y = d("y", 2);
  const server = serverWith(a);
  const A = tab(server, { gatedFetches: true });
  const B = tab(server, { gatedFetches: true });
  A.state.drawings[SYM] = [a, x];
  B.state.drawings[SYM] = [a, y];
  A.saver.changed();
  B.saver.changed();
  await A.tick(400); // both read [a] before either PATCH lands
  assert.equal(A.fetches.length + B.fetches.length, 2);
  await A.resolveFetch(0);
  await B.resolveFetch(0);
  assert.equal(A.patches.length, 1);
  assert.equal(B.patches.length, 1);
  A.patches[0].ok(); // the server has [a, x], and A is done: nothing of its save is still under way
  await settle();
  assert.equal(A.fetches.length, 0, "A doesn't read back");
  await A.tick(10000);
  B.patches[0].ok(); // B's list, made from [a], reaches the server only now
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, x], "the server refused the list that would have dropped x");
  await B.resolveFetch(0); // B reads again and merges into [a, x]
  assert.equal(B.patches.length, 2);
  B.patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, x, y], "neither new drawing is lost");
  assert.deepEqual(B.state.drawings[SYM], [a, x, y], "B shows A's drawing");
  assert.deepEqual(B.errors, []);
  // A's next save doesn't take x, which it still shows, for deleted elsewhere.
  A.state.drawings[SYM] = [d("a", 11), x];
  A.saver.changed();
  await A.tick(400);
  await A.resolveFetch(0);
  A.patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), x, y]);
  assert.deepEqual(A.state.drawings[SYM], [d("a", 11), x, y]);
});

test("the first tab's send landing between the second tab's read and send is refused the same way", async () => {
  const a = d("a", 10), x = d("x", 1), y = d("y", 2);
  const server = serverWith(a);
  const A = tab(server, { gatedFetches: true });
  const B = tab(server, { gatedFetches: true });
  A.state.drawings[SYM] = [a, x];
  B.state.drawings[SYM] = [a, y];
  A.saver.changed();
  B.saver.changed();
  await A.tick(400);
  await A.resolveFetch(0);
  await B.resolveFetch(0);
  B.patches[0].ok();
  await settle();
  A.patches[0].ok();
  await settle();
  await A.resolveFetch(0);
  A.patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, y, x]);
});

test("a desktop change to another symbol between the read and the send costs one more round, and nothing else", async () => {
  const a = d("a", 10);
  const server = serverWith(a);
  const T = tab(server, { gatedFetches: true });
  T.state.drawings[SYM] = [d("a", 11)];
  T.saver.changed();
  await T.tick(400);
  await T.resolveFetch(0);
  server.drawings["US:NVDA"] = [d("n")]; // the desktop app, in the same process
  T.patches[0].ok();
  await settle();
  await T.resolveFetch(0);
  T.patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings, { [SYM]: [d("a", 11)], "US:NVDA": [d("n")] });
  assert.deepEqual(T.errors, []);
});

test("drawings that keep changing under three sends fail the save, which the backoff tries again", async () => {
  const a = d("a", 10);
  const server = serverWith(a);
  const { state, patches, errors, saver, tick } = tab(server);
  state.drawings[SYM] = [d("a", 11)];
  saver.changed();
  await tick(400);
  for (let i = 0; i < 3; i++) {
    server.drawings.OTHER = [d(`o${i}`)]; // changed elsewhere before each send lands
    assert.equal(patches.length, i + 1);
    patches[i].ok();
    await settle();
  }
  assert.equal(patches.length, 3, "three rounds, then the save fails");
  assert.equal(errors.length, 1);
  assert.deepEqual(server.drawings[SYM], [a]);
  await tick(5000);
  patches[3].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11)]);
});

test("a layout change goes out though the drawings can't be read", async () => {
  const a = d("a", 10);
  const server = serverWith(a);
  const T = tab(server);
  T.state.layout = "2v";
  T.state.drawings[SYM] = [d("a", 11)];
  T.setFetchError("server down");
  T.saver.changed();
  await T.tick(400);
  assert.deepEqual(T.patches.map((p) => [p.body, p.rev]), [[{ layout: "2v" }, undefined]], "sent alone, with no condition");
  T.patches[0].ok();
  await settle();
  assert.equal(server.layout, "2v");
  assert.deepEqual(T.errors, ["server down"]);
  T.setFetchError(null);
  await T.tick(5000);
  assert.deepEqual(T.patches[1].body, { drawings: { [SYM]: [d("a", 11)] } }, "the layout isn't sent again");
  T.patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11)]);
});

test("a symbol whose value on the server isn't a list is left to the server", async () => {
  const server = { layout: "1", drawings: { [SYM]: { weird: true }, OK: [] } };
  const { state, patches, errors, saver, tick } = tab(server, { loaded: { layout: "1", drawings: { OK: [] } } });
  state.drawings[SYM] = [d("a", 10)];
  state.drawings.OK = [d("b", 20)];
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[0].body, { drawings: { OK: [d("b", 20)] } });
  patches[0].ok();
  await settle();
  assert.deepEqual(server.drawings, { [SYM]: { weird: true }, OK: [d("b", 20)] });
  assert.deepEqual(errors, []);
  await tick(60000);
  assert.equal(patches.length, 1, "and it isn't tried over and over");
});

test("the list the server has after a save keeps what the page changed while it was under way", async () => {
  const a = d("a", 10), b = d("b", 20), mine = d("mine", 5);
  const server = serverWith(a, b);
  const { state, patches, saver, tick } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [d("a", 11)];
  saver.changed();
  await tick(400);
  state.drawings[SYM] = [d("a", 11), mine]; // drawn while the PATCH is under way
  saver.changed();
  patches[0].ok();
  await settle();
  assert.deepEqual(state.drawings[SYM], [d("a", 11), b, mine], "b is shown, and the new drawing stays");
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [d("a", 11), b, mine]);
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

test("a drawing made here, saved with a lost answer and then deleted here, stays deleted", async () => {
  const a = d("a"), m = d("m", 20);
  const server = serverWith(a);
  const { state, patches, saver, tick } = tab(server);
  state.drawings[SYM] = [a, m];
  saver.changed();
  await tick(400);
  patches[0].lose(); // the server has [a, m]
  await settle();
  state.drawings[SYM] = [a];
  saver.changed();
  await tick(400);
  assert.equal(patches.length, 2);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a]);
  assert.deepEqual(state.drawings[SYM], [a]);
});

test("after a lost answer, the server's list of that save keeps what it merged in from elsewhere", async () => {
  const a = d("a"), m = d("m", 20), x = d("x", 30);
  const server = serverWith(a, x);
  const { state, patches, saver, tick, shown } = tab(server, { loaded: serverWith(a) });
  state.drawings[SYM] = [a, m];
  saver.changed();
  await tick(400);
  patches[0].lose(); // the server has [a, x, m], and the page still shows [a, m]
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, x, m]);
  await tick(5000); // the retry has nothing to send: it shows x
  assert.equal(patches.length, 1);
  assert.deepEqual(state.drawings[SYM], [a, x, m]);
  assert.deepEqual(shown, [SYM]);
  state.drawings[SYM] = [a, m]; // and x is then this page's to delete
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, m]);
});

test("after a lost answer, a drawing added elsewhere and taken back before the save stays away", async () => {
  const a = d("a"), m = d("m", 20), n = d("n", 30), x = d("x", 40);
  const server = serverWith(a);
  const { state, patches, saver, tick } = tab(server);
  state.drawings[SYM] = [a, m];
  saver.changed();
  await tick(400);
  patches[0].lose(); // the server has [a, m]
  await settle();
  state.drawings[SYM] = [a, m, n];
  saver.changed();
  server.drawings[SYM] = [a, m, x]; // the desktop app adds x
  await tick(400);
  assert.deepEqual(patches[1].body.drawings[SYM], [a, m, x, n]);
  server.drawings[SYM] = [a, m]; // and takes it back (undo) before the PATCH arrives
  patches[1].ok(); // refused: the drawings changed
  await settle();
  assert.equal(patches.length, 3);
  patches[2].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, m, n]);
  assert.deepEqual(state.drawings[SYM], [a, m, n]);
});

test("after two lost answers, a removal elsewhere that leaves the first one's list stays", async () => {
  const a = d("a"), m = d("m", 20), n = d("n", 30), p = d("p", 40);
  const server = serverWith(a);
  const { state, patches, saver, tick } = tab(server);
  state.drawings[SYM] = [a, m];
  saver.changed();
  await tick(400);
  patches[0].lose(); // the server has [a, m]
  await settle();
  state.drawings[SYM] = [a, m, n];
  saver.changed();
  await tick(400);
  patches[1].lose(); // the server has [a, m, n], the list of the second save
  await settle();
  state.drawings[SYM] = [a, m, n, p];
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[2].body.drawings[SYM], [a, m, n, p]);
  server.drawings[SYM] = [a, m]; // the desktop app removes n: the list of the first save again
  patches[2].ok(); // refused
  await settle();
  assert.equal(patches.length, 4);
  assert.deepEqual(patches[3].body.drawings[SYM], [a, m, p]);
  patches[3].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, m, p]);
  assert.deepEqual(state.drawings[SYM], [a, m, p]);
});

test("a failed save's list no longer counts once a later save went through", async () => {
  const a = d("a"), m = d("m", 20), n = d("n", 30), p = d("p", 40);
  const server = serverWith(a);
  const { state, patches, saver, tick } = tab(server);
  state.drawings[SYM] = [a, m];
  saver.changed();
  await tick(400);
  patches[0].fail(); // it never arrived, but the page can't know that
  await settle();
  state.drawings[SYM] = [a, m, n];
  saver.changed();
  await tick(400);
  patches[1].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, m, n]);
  server.drawings[SYM] = [a, m]; // the desktop app removes n: the list of the failed save
  state.drawings[SYM] = [a, m, n, p];
  saver.changed();
  await tick(400);
  patches[2].ok();
  await settle();
  assert.deepEqual(server.drawings[SYM], [a, m, p]);
  assert.deepEqual(state.drawings[SYM], [a, m, p]);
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

test("adoptInto keeps the page's own objects for the drawings it already draws", () => {
  const a = { id: "a", points: [{ time: 1, price: 1 }], old: true }, b = { id: "b", points: [] };
  const items = [a, b];
  const list = [{ id: "a", points: [{ time: 1, price: 2 }], fromServer: 1 }, { id: "c", points: [] }];
  const next = adoptInto(items, list);
  assert.deepEqual(next, list);
  assert.equal(next[0], a, "a drag that holds this object goes on moving the drawing that is drawn");
  assert.notEqual(next[1], list[1], "a copy, not the saved state's own object");
  assert.equal(next.includes(b), false);
});

test("adoptInto leaves the drawing that is being dragged as the drag has it", () => {
  const dragged = { id: "a", points: [{ time: 1, price: 9 }] }, other = { id: "b", points: [] };
  const list = [{ id: "a", points: [{ time: 1, price: 1 }], color: "red" }, { id: "b", points: [], color: "blue" }];
  const next = adoptInto([dragged, other], list, dragged);
  assert.equal(next[0], dragged);
  assert.deepEqual(dragged, { id: "a", points: [{ time: 1, price: 9 }] }, "not the points from before the drag");
  assert.deepEqual(next[1], list[1]);
  // The end of the drag takes the rest in.
  assert.deepEqual(adoptInto(next, list)[0], list[0]);
});

test("after two failed saves of the same list, the later one's baseline counts", async () => {
  const a = d("a"), aRed = d("a", 10, { color: "red" }), m = d("m", 20);
  const server = serverWith(a);
  const { state, patches, saver, tick } = tab(server);
  server.drawings[SYM] = [aRed]; // another page colours a red
  state.drawings[SYM] = [structuredClone(aRed), m]; // this one colours it red too, and adds m
  saver.changed();
  await tick(400);
  assert.deepEqual(patches[0].body.drawings[SYM], [aRed, m]);
  patches[0].fail(); // it never arrived
  await settle();
  state.drawings[SYM] = [a, m]; // the user takes the colour back
  saver.changed();
  await tick(5000);
  assert.deepEqual(patches[1].body.drawings[SYM], [aRed, m]);
  patches[1].lose(); // it arrived, the answer didn't
  await settle();
  await tick(60000);
  for (let i = 2; i < patches.length; i++) { patches[i].ok(); await settle(); }
  assert.deepEqual(server.drawings[SYM], [aRed, m]);
});

import { test } from "node:test";
import assert from "node:assert/strict";
import { api } from "../js/api.js";

test("a request with a timeout fails when no answer comes", async (t) => {
  t.mock.method(globalThis, "fetch", (url, { signal }) =>
    new Promise((_, reject) => signal.addEventListener("abort", () => reject(signal.reason))),
  );
  await assert.rejects(api.patch("/api/state", {}, { timeout: 5 }), /doesn't answer/);
});

test("a request with a timeout is sent at once, as it is without one", async (t) => {
  const sent = [];
  t.mock.method(globalThis, "fetch", async (url, init) => (sent.push({ url, ...init }), new Response('{"ok":true}')));
  const answer = api.patch("/api/state", { a: 1 }, { timeout: 60000, keepalive: true });
  assert.equal(sent.length, 1, "a page that closes has no next turn");
  assert.deepEqual(await answer, { ok: true }); // and no timer keeps node alive
  const { url, method, body, keepalive, headers } = sent[0];
  assert.deepEqual([url, method, body, keepalive, headers["x-qt"]], ["/api/state", "PATCH", '{"a":1}', true, "1"]);
});

test("a page whose browser is no longer paired goes to the pairing page, and back to /classic after it", async (t) => {
  const went = [];
  globalThis.location = { pathname: "/classic", search: "?symbol=AAPL", assign: (u) => went.push(u) };
  t.after(() => delete globalThis.location);
  t.mock.method(globalThis, "fetch", async () => new Response('{"error":"This browser isn\'t paired"}', { status: 401 }));
  await assert.rejects(api.get("/api/health"), /isn't paired/);
  assert.deepEqual(went, ["/pair?next=%2Fclassic%3Fsymbol%3DAAPL"]);
});

test("a request's own headers go with the one every write has", async (t) => {
  const sent = [];
  t.mock.method(globalThis, "fetch", async (url, init) => (sent.push({ url, ...init }), new Response('{"ok":true}')));
  await api.patch("/api/state", { panes: [] }, { timeout: 60000, headers: { "X-TradeCraft-Layout": "k3J9xQ2a" } });
  await api.patch("/api/state", { panes: [] }, { keepalive: true });
  await api.get("/api/health", { timeout: 1000 });
  assert.deepEqual(sent[0].headers, { "Content-Type": "application/json", "x-qt": "1", "X-TradeCraft-Layout": "k3J9xQ2a" });
  assert.deepEqual(sent[1].headers, { "Content-Type": "application/json", "x-qt": "1" });
  assert.deepEqual(sent[2].headers, { "x-qt": "1" });
});

test("the refusal of charts that fit no layout says so", async (t) => {
  t.mock.method(globalThis, "fetch", async () =>
    new Response('{"error":"the layout was opened elsewhere; reload to go on","staleLayout":true}', { status: 409 }));
  await assert.rejects(api.patch("/api/state", { panes: [] }), (e) => e.status === 409 && e.staleLayout === true && /reload/.test(e.message));
  t.mock.method(globalThis, "fetch", async () => new Response('{"error":"the drawings changed since this page read them"}', { status: 409 }));
  await assert.rejects(api.patch("/api/state?drawingsRev=x", { drawings: {} }), (e) => e.status === 409 && e.staleLayout === false);
});

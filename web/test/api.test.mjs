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

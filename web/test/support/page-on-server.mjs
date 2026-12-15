// Today's browser version against a TradeCraft server, as internal/server's
// TestTheBrowsersSaveAfterASwitchGoesToItsOwnLayout runs it: node page-on-server.mjs <the server's URL>.
//
// It loads the state with the page's own code and saver, as app.js does, and says "loaded" and the layout it
// loaded. Once it reads a line, it moves its first chart to 15m and saves, and says "saved" or "refused" and
// the server's answer.
import { createInterface } from "node:readline";

const base = process.argv[2];
const realFetch = globalThis.fetch;
globalThis.fetch = (url, init) => realFetch(new URL(url, base), init); // the page asks its own origin

const { api } = await import("../../js/api.js");
const { Saver, layoutHeaders, openLayoutId, snapshot } = await import("../../js/persist.js");
const { panesFor } = await import("../../js/layouts.js");

const state = await api.get("/api/state");
const loaded = snapshot(state); // before the charts become the shown ones, as app.js's startSaving takes it
state.panes = panesFor(state.layout, state.panes); // app.js setLayout and collectPanes
const headers = layoutHeaders(state);
let done;
const sent = new Promise((resolve) => (done = resolve));
const saver = new Saver({
  state,
  loaded,
  ready: async () => {},
  patch: async (patch, keepalive) => {
    try {
      await api.patch("/api/state", patch, { keepalive, headers });
      done("saved");
    } catch (e) {
      done(`refused ${e.status} ${e.message}`);
      throw e;
    }
  },
  onError: () => {},
});
console.log(`loaded ${openLayoutId(state)}`);

const lines = createInterface({ input: process.stdin });
for await (const _ of lines) break;
state.panes[0].tf = "15m";
saver.changed();
await saver.save();
console.log(await sent);
process.exit(0);

// The live paper account is the server's: it places, changes and fills the orders (/api/paper/*), and this page
// shows the account the state has under "paper". The page never sends that key back.

/** What the page says when the server refused its copy of the account: it was loaded before the server filled
 * orders, or is this page's unpatched version in another tab. */
export const PAPER_MOVED = "Paper trading moved to the app. Reload this page.";

/** The words for a save that failed. */
export const saveErrorText = (e) => (e?.paper ? PAPER_MOVED : `Couldn't save, trying again: ${e?.message}`);

/** A client id for one order: the same on every try of it, so the server places it once. */
export const newCid = () =>
  `c${Date.now().toString(36)}${Math.random().toString(36).slice(2, 10).padEnd(8, "0")}`;

/**
 * Places an order through the server and resolves to the account. A request that got no answer may have
 * arrived, so it is sent again, with the same cid, up to `tries` times, `wait` ms apart; an answer that
 * refuses it isn't tried again.
 */
export async function placeOrder(post, order, { tries = 3, wait = 1000 } = {}) {
  const body = { ...order, cid: order.cid || newCid() };
  for (let i = 1; ; i++) {
    try {
      return await post("/api/paper/orders", body);
    } catch (e) {
      if (e?.status || i >= tries) throw e;
      if (wait) await new Promise((r) => setTimeout(r, wait));
    }
  }
}

/** Takes the account the state has now, as what the server has: the saver doesn't send it back. */
export async function takePaper(app) {
  const res = await fetch("/api/state?keys=paper", { headers: { "x-qt": "1" } });
  if (!res.ok) return;
  const { paper = null } = await res.json();
  app.saver?.assume("paper", paper);
  app.state.paper = paper;
  app.panels?.onPaper?.();
}

/** A "state" event: when the account changed, the page takes it. */
export async function onStateEvent(app, data) {
  if (data?.keys?.includes("paper")) await takePaper(app);
}

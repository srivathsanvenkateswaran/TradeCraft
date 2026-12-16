// What the alerts panel sends of an alert and how it names triggers, in a module of their own so that the
// round trips with the app (web/test/stage4-roundtrip.test.mjs) run the panel's own code.

// The triggers' words in the list. An alert of a later version with another trigger shows its name.
export const TRIGGER_LABEL = {
  once: "only once",
  oncePerBar: "once per bar",
  oncePerBarClose: "once per bar close",
  oncePerMinute: "once per minute",
};

// The Stop and Restart buttons' PATCH: the alert on or off, checked again from the next bar. The server
// changes only these keys (PATCH /api/alerts/:id), so the fields this page doesn't know are kept.
export function toggleBody(a) {
  return { active: !a.active, lastBar: null, lastBars: {} };
}

// The Create alert dialog's POST: f is what the form has, c its rules as compileRules made them.
export function createBody(f, c) {
  return {
    symbol: f.symbol,
    watchlist: f.watchlist || undefined,
    tf: f.tf,
    left: c.rules[0].left,
    op: c.rules[0].op,
    right: c.rules[0].right,
    conditions: c.rules,
    match: f.match,
    indicators: c.indicators,
    trigger: f.trigger,
    message: f.message,
    webhook: f.webhook,
  };
}

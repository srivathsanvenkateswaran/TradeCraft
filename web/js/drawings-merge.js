// Merging this page's drawings with the server's, by drawing id.
//
// This page loads the state once, so its copy goes stale: another tab or the
// desktop app can add drawings to a symbol this page never saw, and the
// server's PATCH replaces a symbol's whole list with what it is sent. Sending
// the stale list would delete those drawings. So before a symbol's list is
// sent, the server's current list is fetched and merged three ways:
//
//   baseline  the drawings this page had the last time it saved this symbol:
//             its own visible list at that save, nothing merged in from the
//             server (see persist.js for why the baseline is not the merged
//             result)
//   local     what this page has now
//   server    what the server has now
//
// A drawing this page changed or created wins over the server's copy, key by
// key: a key this page changed takes this page's value, a key it deleted is
// removed, and a key it never touched keeps the server's value, including
// keys this page has never seen. A drawing this page deleted since its
// baseline is removed, and only that one. Everything else keeps the server's
// version verbatim, including drawings without an id, which this page cannot
// tell apart, and any second copy of a duplicated id: drawings are matched
// by id and occurrence, so the copy this page never had is not the one it
// deleted or changed.
//
// "Clear drawings" is this same rule with an empty local list: it removes
// the drawings in the baseline, which is everything this page could see the
// last time it saved, and keeps drawings added elsewhere since, which this
// page never saw and so was never asked to remove.

const clone = (v) => structuredClone(v);

const hasId = (item) =>
  item != null &&
  typeof item === "object" &&
  item.id !== undefined &&
  item.id !== null &&
  item.id !== "";

const isPlainObject = (v) => v != null && typeof v === "object" && !Array.isArray(v);
const has = (obj, k) => Object.hasOwn(obj, k) && obj[k] !== undefined;

// Key-order-insensitive equality for plain JSON values.
function canonical(v) {
  if (Array.isArray(v)) return `[${v.map(canonical).join(",")}]`;
  if (v != null && typeof v === "object")
    return `{${Object.keys(v)
      .sort()
      .filter((k) => v[k] !== undefined)
      .map((k) => `${JSON.stringify(k)}:${canonical(v[k])}`)
      .join(",")}}`;
  return JSON.stringify(v) ?? "null";
}

const same = (a, b) => canonical(a) === canonical(b);

// id -> its items, in order. The nth item with an id on one side is the same
// drawing as the nth with that id on another, which is what keeps a second
// server copy that this page never had from being dropped or overwritten.
function byId(items) {
  const m = new Map();
  for (const item of items) {
    if (!hasId(item)) continue;
    if (!m.has(item.id)) m.set(item.id, []);
    m.get(item.id).push(item);
  }
  return m;
}

// This page's version of a drawing both sides edited, key by key against the
// baseline: keys changed here win, keys deleted here go, and every other key
// keeps the server's value, including ones this page never saw.
function mergeChanged(serverItem, localItem, baseItem) {
  if (!isPlainObject(serverItem) || !isPlainObject(localItem)) return clone(localItem);
  const out = clone(serverItem);
  const keys = new Set([...Object.keys(baseItem || {}), ...Object.keys(localItem)]);
  for (const k of keys) {
    if (has(localItem, k)) {
      if (baseItem && has(baseItem, k) && same(localItem[k], baseItem[k])) continue;
      out[k] = clone(localItem[k]);
    } else if (baseItem && has(baseItem, k)) delete out[k];
  }
  return out;
}

export function mergeDrawings(serverItems, localItems, baselineItems) {
  const server = Array.isArray(serverItems) ? serverItems : [];
  const local = Array.isArray(localItems) ? localItems : [];
  const baseline = Array.isArray(baselineItems) ? baselineItems : [];
  const localById = byId(local);
  const baselineById = byId(baseline);
  const serverCount = new Map();
  for (const item of server) if (hasId(item)) serverCount.set(item.id, (serverCount.get(item.id) || 0) + 1);

  const out = [];
  const seen = new Map(); // id -> occurrences emitted from the server list so far
  for (const sItem of server) {
    if (!hasId(sItem)) {
      out.push(clone(sItem));
      continue;
    }
    const k = seen.get(sItem.id) || 0;
    seen.set(sItem.id, k + 1);
    const base = baselineById.get(sItem.id)?.[k];
    const loc = localById.get(sItem.id)?.[k];
    if (base !== undefined && loc === undefined) continue; // deleted here
    if (loc !== undefined && (base === undefined || !same(loc, base)))
      out.push(mergeChanged(sItem, loc, base)); // changed (or created) here
    else out.push(clone(sItem)); // untouched here: the server copy stands
  }

  // Drawings only this page has: ones it created, and ones the server dropped
  // but this page changed in the meantime. Unchanged ones the server dropped
  // stay dropped.
  const localSeen = new Map();
  for (const lItem of local) {
    if (!hasId(lItem)) continue;
    const k = localSeen.get(lItem.id) || 0;
    localSeen.set(lItem.id, k + 1);
    if (k < (serverCount.get(lItem.id) || 0)) continue; // handled with the server list
    const base = baselineById.get(lItem.id)?.[k];
    if (base !== undefined && same(lItem, base)) continue;
    out.push(clone(lItem));
  }
  return out;
}

export function mergeAllDrawings(serverDrawings, localDrawings, baselineDrawings) {
  const server = isPlainObject(serverDrawings) ? serverDrawings : {};
  const local = isPlainObject(localDrawings) ? localDrawings : {};
  const baseline = isPlainObject(baselineDrawings) ? baselineDrawings : {};
  const out = {};
  const symbols = new Set([...Object.keys(server), ...Object.keys(local), ...Object.keys(baseline)]);
  for (const sym of symbols) out[sym] = mergeDrawings(server[sym], local[sym], baseline[sym]);
  return out;
}

// The items of `sent` that `server` no longer has, occurrence by occurrence:
// an item with an id counts as present when the server has that copy's
// occurrence of the id (another tab editing it meanwhile still counts, its
// version is the later save), and an id-less item counts by value.
export function itemsMissingFrom(sentItems, serverItems) {
  const sent = Array.isArray(sentItems) ? sentItems : [];
  const server = Array.isArray(serverItems) ? serverItems : [];
  const keyOf = (item) => (hasId(item) ? `id:${canonical(item.id)}` : `value:${canonical(item)}`);
  const present = new Map();
  for (const item of server) present.set(keyOf(item), (present.get(keyOf(item)) || 0) + 1);
  const missing = [];
  for (const item of sent) {
    const k = keyOf(item);
    const n = present.get(k) || 0;
    if (n > 0) present.set(k, n - 1);
    else missing.push(clone(item));
  }
  return missing;
}

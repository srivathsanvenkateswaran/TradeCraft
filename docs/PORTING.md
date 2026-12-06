# Porting Quant Terminal to Go

`quant-terminal/` is the original Node.js app (MIT, Lewis Jackson). It stays in the repo,
unchanged, as the reference implementation. TradeCraft is the Go rewrite at the repo root.

## What runs where

- **Browser (`web/`)**: the UI. HTML, CSS and ES modules served as static files, embedded in
  the Go binary. `web/lib/*.js` (indicators, backtest, series, robustness) also run in the browser
  for charting, so they stay JavaScript. No Node anywhere.
- **Go server**: everything `quant-terminal/server.js` and `quant-terminal/lib/*.js` do, plus
  native Go ports of the parts of `public/lib/*.js` the server uses (indicators, backtest,
  quant checks) for scan, backtest API and alert evaluation.
- **Custom indicators (`custom/*.js`)** are user JavaScript by format; the server runs them in
  an embedded Go JS interpreter (goja), only for features that compute server-side.

## Layout

| Path | Ported from |
|---|---|
| `cmd/tradecraft` | `server.js` startup |
| `internal/server` | `server.js` routes. Each area registers its routes in `routes_<area>.go` via `register()` in an `init()` |
| `internal/httpx` | `getJson`, `cached`, host skip list in `lib/providers.js` |
| `internal/store` | `lib/store.js` |
| `internal/series` | `public/lib/series.js` (server-side parts) |
| `internal/jsonx` | `jsonx.F`: float that encodes NaN/Inf as `null`, like `JSON.stringify` |
| `internal/providers` | `lib/providers.js`, `lib/feeds.js` |
| `internal/ta` | `public/lib/indicators.js` |
| `internal/backtest`, `internal/quant` | `public/lib/backtest.js`, `public/lib/quant.js` |
| `internal/imports`, `internal/marketinfo`, `internal/alerts`, `internal/ptq` | the matching `lib/*.js` |

## Rules for the port

- **JSON responses must match the Node app byte-for-byte in shape**: same keys, same nesting,
  same `null`s, same error messages. The browser code depends on them. When in doubt, call the
  running Node app (`http://localhost:3777`) and the Go one and diff.
- Numbers that can be NaN/Infinity in JS must be `jsonx.F` (or `null`) in Go, never a raw float64.
- Keys JS omits when `undefined` need `omitempty` or pointer fields in Go.
- Upstream failures return `httpx.Error{Upstream: true}` → the server answers 502.
- Request errors return `server.Errorf(status, msg)`.
- Port the Node tests (`quant-terminal/test/*.test.js`) to Go table tests in the same package.

## Status

Every route in `quant-terminal/server.js` is served natively by Go. The Node fallback proxy used
during the port (`-legacy`) has been removed. Checked against the running Node app: replies are
byte-identical except where the values are live (latest bar, quotes, probe latencies) and where
Go writes map keys in sorted order (quotes, probe, health, saved state), which the UI reads by key.

Known differences, all deliberate or upstream:

- Custom indicators run in goja with a 10 s timeout per call (Node has none), and syntax errors
  are worded by esbuild rather than V8.
- DELETE /api/custom also unregisters the indicator; Node only removed the file.
- Strategies sent to PTQ are named "TradeCraft: ..." (`ptq.NamePrefix`).
- The UI matches `quant-terminal/public/` except for the name, the logo, the Help link and the
  removed Academy ad ribbon (docs/BRAND.md).

## Open items

- Offline mode (`QT_OFFLINE=1`) and many tests read fixtures from `quant-terminal/test/fixtures`.
  Move them under `testdata/` before `quant-terminal/` is ever removed.
- `alerts` has no Stop() call on shutdown (the process exits anyway).

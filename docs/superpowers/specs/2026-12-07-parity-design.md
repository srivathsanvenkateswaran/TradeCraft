# Parity with TradingView on the web and on the desktop

Status: draft for the owner's approval, 2026-12-07. It changes `2026-12-06-native-desktop-design.md`
(called "the desktop design" here). Where the two differ, this document counts.

## Why

TradeCraft is the owner's alternative to TradingView. On 7 December 2026 the owner set the end goal:

- the desktop app matches the TradingView Desktop app;
- the web version, served locally, matches tradingview.com's chart;
- both come as close as possible to what TradingView's Ultimate plan offers.

The desktop design kept the browser version as it is and put new features only into the desktop app.
That no longer holds. The owner also wants as little JavaScript as possible and an app that is light on
weak machines, and both still hold.

## Goals

- One interface, written once in Go with Gio, that runs as a native app and in the browser.
- Feature parity per surface: what TradingView has on both is on both; what only TradingView Desktop has
  (tabs, several windows, the native menu) is only in the desktop app.
- Both look and behave exactly like TradingView's web app ("Exactly like TradingView" below).
- The Ultimate plan's chart features, wherever free data and a local program allow.
- Today's browser version stays usable until the new one can do everything it does.

## Non-goals

- A hosted website, accounts, cloud sync. "Web" means served by TradeCraft on the user's own machine or
  network.
- Phone apps. The web version should open on a phone; it is designed for a mouse or trackpad first.
- Placing real orders with a broker. Paper trading only, as decided before. (My call to keep; TradingView
  offers broker connections on all its plans, so this isn't part of Ultimate.)
- TradingView's community: ideas, chat, published scripts, contests.

## Anti-goals

- Building a feature twice, in Go and in JavaScript.
- A web version that loses edits, or that fights with the desktop app over saved data.
- Anything that looks licensed but isn't: no TradingView assets, no scraped exchange data.

## Approaches

| Approach | Trade-off | |
|---|---|---|
| **A. One Go interface for both.** Compile the desktop interface to WebAssembly for the browser. | Every feature is built and tested once. The page is drawn on a canvas, so screen readers see nothing, text on the page can't be selected, and phone touch needs its own work. About 6 MB to load the first time. | **Chosen by the owner** |
| B. Two interfaces. Extend today's JavaScript version to website parity. | Light to load, better on phones and with screen readers. About a hundred drawing tools and every panel and dialog are built twice, and the JavaScript grows. | Rejected |

The desktop design rejected WebAssembly because the goal then was one native app and the browser's own
memory stays. With two surfaces to bring to parity, building everything once outweighs that.

**What a trial showed** (7 December 2026, Apple M4, headless Chrome, 1280 × 800 at 2×, the stage 1a chart
compiled without any change, 50,000 one-hour candles):

| | |
|---|---|
| Size | 23 MB, 6.2 MB with gzip |
| Panning for 10 s | 592 frames; half of them 16.7 ms apart, the slowest 1% 33 ms; the page's main thread busy for 3.9 s |
| Idle for 10 s | main thread busy for 2 ms |
| WebAssembly memory | 36 MB, 44 MB after panning (Chrome's own memory comes on top and wasn't measured) |

Not tried: Firefox, Safari, Windows, a weak machine, a phone, text input.

## How it is built

```
                 internal/desktop: chart, kit, icons, shell (one interface)
                        |                                   |
          shell.Data, shell.State                shell.Data, shell.State
          straight calls                         HTTP to the server it came from
                        |                                   |
   cmd/tradecraft-desktop (native window,         cmd/tradecraft-web (WebAssembly,
   server in the same process)                    served by that server or by
                                                  tradecraft-server)
```

- **The shell asks for everything through two interfaces,** `shell.Data` (candles, live updates, symbol
  search, quotes, custom indicators, later alerts and panels) and `shell.State` (view, update, subscribe, as
  `state.Store` has). The shell imports neither `internal/server` nor `os`, and CI compiles it for
  WebAssembly from stage 1b on. The desktop fills the interfaces with direct calls. The web version fills
  them with the server's HTTP API, because browsers don't let a page ask most data sources directly and
  keys for paid feeds must stay on the server.
- **Saving from the web version** follows the rules that the browser got in stage 1b's first part: only the
  keys that changed, drawings by symbol, retries, nothing saved when the state didn't load. They are
  written in Go, next to `internal/state`, and tested against the same cases.
- **Changes show everywhere at once.** The server sends an event when the state changes, so the desktop app
  and open pages follow each other without a reload. Two people changing the same thing: the last one wins.
- **Calculations run where the interface runs.** `internal/ta` and `series` are plain Go and work in the
  page. Custom indicators are the user's JavaScript files and run on the server for the web version.
- **Address:** the new version is at `/app` while it is incomplete, and today's stays at `/`. At the
  switch-over (stage 6) the new one takes `/` and today's moves to `/classic`. `/classic` and its JavaScript
  are removed in a later pull request, when the owner says so.
- **JavaScript that remains:** Go's own loader file, about 30 lines that start the page and show a message
  if the browser can't run it, and the user's custom indicators.
- **Delivery:** the page is built into the server program, compressed. The start scripts and the release
  workflow build it first.
- **What differs per surface:** the macOS menu bar, windows and tabs, OS notifications and the trackpad
  pinch hook are native only. In the browser, shortcuts the browser keeps for itself (⌘T, ⌘W, ⌘L, ⌘N) aren't
  used, notifications are the browser's, and pinch arrives as Ctrl + wheel.

**Limits for the web version,** measured in Chrome on the reference Mac with the 50,000-bar fixture: at most
8 MB to load with gzip for the stage 1b app; first chart within 2 s on the same machine, cached loads within
1 s; at least 55 frames a second while panning 1,280 candles; no frames when idle. Firefox and Safari must
work; their numbers are recorded, not limited. (These numbers are my proposal.)

**Check before relying on it.** The first web pull request is a go/no-go: the stage 1b app in current Chrome,
Firefox and Safari, on macOS and Windows, with typing, paste, an input method for another language, and a
touch screen. If typing or frame rate fails and can't be fixed in Gio or in our code, the web version goes
back to approach B from that point, and the desktop app isn't affected.

## Exactly like TradingView

The owner's rule: the Go app looks and behaves exactly like TradingView's web app. In practice:

- **tradingview.com is the reference,** not today's browser version. Where today's version differs, the new one
  follows TradingView: layout, sizes, spacing, colours, text sizes, hover and pressed states, delays and fades,
  menus and their order, shortcuts, defaults, number and date formats, what a click, drag, scroll or Esc does.
- **Measured, not guessed.** Before a part is built, it is measured on tradingview.com, without signing in: sizes, colours and
  timings from the page's own styles, behaviour by trying it. The numbers go into the repository's TradingView
  spec with the date. What needs a paid or signed-in account and can't be seen is marked, and the owner may
  check it.
- **Compared at the end of each stage.** Every screen the stage touched is put next to TradingView's, in light
  and dark, at the same size. Each difference is fixed or listed in the pull request with its reason. After
  approval, the golden images keep it that way.
- **Colours:** both themes change to TradingView's current colours. Its dark theme is now neutral grey (menus
  `#131313`, for example), and ours is its older blue-grey. This happens at the end of stage 1b's widget kit, and the
  chart's golden images are redrawn.
- **Differences that stay:** the name and logo; our own icons, drawn in the same style, never copies; our own
  wording where TradingView has whole sentences; no TradingView services (sign-in, ideas, ads, upgrade offers),
  and no empty space where they were; the font, which is Inter everywhere, where TradingView uses each system's
  own font, which a WebAssembly page can't read. Inter is the closest free match to the Mac's.
- **In the browser,** things a web page gives for free are built by hand where TradingView has them: its own
  right-click menus, text fields that work with the clipboard and input methods, a page address that opens
  the same symbol and interval, the browser's back button and zoom. Screen readers stay behind TradingView, as
  said under Approaches.

## Parity, item by item

TradingView's side was read from its pricing, desktop and support pages on 7 December 2026.

**Already there in today's browser version, and brought over by the stages below:** 16 charts per tab, the 15
chart types, custom minute, hour and day intervals, spreads, any number of indicators, indicators on
indicators, volume profiles, alerts with several conditions on one symbol or a watchlist, webhooks to
Discord, Slack and Telegram, bar replay, strategy tester, screener for crypto, US stocks and ETFs, CSV and
image export.

**Missing, and added to the plan:**

| | Surface | Stage |
|---|---|---|
| Named layouts, indicator templates, drawing templates | both | 3 |
| Tabs, several windows, windows on several monitors, restoring them at launch | desktop | 3 |
| Symbol, interval, date range and crosshair sync across tabs and windows | desktop | 3 |
| Following the system's light or dark theme, launch at login, proxy setting | desktop | 3 |
| Financials drawn on the chart | both | 4 |
| Alerts checked as prices arrive instead of every 15 s; alerts on financial figures; alert volume | both | 4 |
| Watchlist import and export | both | 4 |
| Volume candles; second-based intervals of any length; tick bars | both | 8 |
| Volume footprint and TPO (market profile) | both | 8 |
| Automatic chart patterns | both | 8 |
| Replay by seconds and ticks; deep backtesting; backtest report as XLSX | both | 9 |
| Bond screener; options volume profile and expected move; saved options strategies; portfolios | both | 9, each only if a free data source is found |

**Limited by data:** second intervals, tick bars and footprint need every trade. Crypto exchanges give that
for free. For stocks and futures it needs a paid feed, so there they work only with the user's own key for a
provider that has trades. Free stock data stays delayed or daily in places, as today.

**Can't be matched:**

| | Instead |
|---|---|
| Alerts that run with everything switched off | TradeCraft's server can run on a machine that stays on, such as a Raspberry Pi, and checks alerts day and night |
| Exchange-licensed real-time data | The user's own Alpaca, Polygon or OANDA key |
| Pine Script and the Pine screener | Custom indicators in JavaScript, strategies as rules, as today |
| TradingView's AI assistant | The MCP server: the user's own AI tool can read charts and set alerts |
| Community, cloud sync, phone apps | None |

## Stages

Each stage now ends with both surfaces working, except where the table above says desktop only. A stage's
golden images and tests are shared; each surface adds a short checklist of its own.

| Stage | Content | Change |
|---|---|---|
| 1b | Window, search, live prices, watchlist, indicators | The shell takes `Data` and `State` as interfaces, and CI compiles it for WebAssembly |
| **1c** | **The stage 1b app in the browser, at `/app`**, with the go/no-go above | New |
| 2 | Drawing toolbar with 17 tools and beginner tooltips | On both |
| 3 | Up to 16 charts, sync, compare, replay; named layouts and templates; then tabs and windows on the desktop | Grown |
| 4 | Alerts, tester, screener, heatmap, news, paper trading and the other panels | Grown by the rows above |
| 5 | Installers and the ArtCraft launcher request | Includes the web version in the server packages |
| 6 | The new version becomes the default, on the desktop and at `/` | Both, once each does what today's browser version does |
| 7 | The rest of TradingView's drawing tools | On both |
| **8** | **Ultimate's charts:** volume candles, second and tick intervals, footprint, TPO, automatic patterns | New |
| **9** | **Depth:** deep backtesting, finer replay, reports, the further screeners and panels | New |

The Gio checkpoint after stage 1b stays. Its fallback, Qt, can't run in the browser. If that checkpoint
fails, the web version goes to approach B.

## Decided

- The goal and "web to web, desktop to desktop" (owner, 7 December 2026).
- Approach A (owner, 7 December 2026).
- It looks and behaves exactly like TradingView's web app (owner, 7 December 2026).
- TradingView's look and behaviour, with only the name and logo our own; as little JavaScript as possible;
  pull requests for everything (owner, earlier).

## My calls, to overrule while reading

1. Web comes as its own stage right after 1b, before the drawing toolbar, so that the toolbar is built for
   both from the start.
2. Today's version stays at `/` until stage 6 and is kept at `/classic` after it.
3. Real broker orders stay out.
4. Stages 8 and 9 come after the release (5) and the switch-over (6).
5. The limits for the web version.
6. "Exactly" includes TradingView's current neutral grey dark theme, and Inter stays as the font.

## Left to the builder

Names of packages and routes besides `/app` and `/classic`, the event format, how the page is built and
embedded, the order inside a stage.

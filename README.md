# TradeCraft

A trading terminal that runs on your own computer: charts, 89 indicators, 13 drawing tools, alerts, a screener, a heatmap, seasonals, earnings and dividend calendars, news, company financials, a strategy tester with quant checks, bar replay and paper trading. No account, no subscription, no ads, no limit on indicators per chart.

The server is a single Go binary. The UI is plain HTML, CSS and JavaScript served from that binary, so there is no Node.js, no `npm install` and no build step for the front end. Your watchlists, drawings, alerts and paper account are plain JSON files in the `data` folder, on your machine.

There is also a desktop app (preview): the same data folder in a native window drawn in Go, with the look of TradingView Desktop. See [Desktop app](#desktop-app-preview) below. The same window also runs in your browser, at `/app`: see [The same app in the browser](#the-same-app-in-the-browser-preview).

## Run it

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
git clone https://github.com/srivathsanvenkateswaran/TradeCraft.git
cd TradeCraft
./start.sh
```

`start.sh` builds the page for `/app` (see [The same app in the browser](#the-same-app-in-the-browser-preview)) and then `bin/tradecraft`, which has it embedded, and opens http://localhost:3777 (or the next free port) in your browser. On a Mac you can double-click `start.command`; on Windows, `start.bat`. Once it's built you can run `bin/tradecraft -open` directly, or copy the binary anywhere: the UI is embedded in it.

Your data is in `data/` and your indicators are in `custom/`, both in the checkout that holds the binary or, if there is none, the one you start it from. A copy outside a checkout uses its own folder when that has a `data` folder or a file named `portable.txt`, and otherwise `TradeCraft` in your user's config folder (`~/Library/Application Support` on a Mac, `%AppData%` on Windows, `~/.config` on Linux). `TRADECRAFT_ROOT` names another folder for both, and `QT_DATA_DIR` one for the data alone. `tradecraft-cli` takes only a checkout as `TRADECRAFT_ROOT`, so with another folder there, give it `QT_DATA_DIR` instead (see [docs/cli.md](docs/cli.md#headless-or-connected)). The `Data:` line at startup says which folder is in use. One TradeCraft process runs per data folder: a second one prints the address of the first (with `-open`, as the start scripts have it, it also opens that in your browser) and stops. The desktop app below counts as one of these processes, and a second launch of it brings the first window forward instead.

To use the desktop app (preview) instead of a browser tab, run it from the same checkout, on macOS or Windows:

```bash
go run ./cmd/tradecraft-desktop
```

On a Mac it needs Xcode's command line tools, for its C parts. On Windows it needs only Go; CI builds it there and runs its tests, but opens no window. On Linux it needs a C toolchain and the libraries listed under "Install Gio's build dependencies" in `.github/workflows/desktop.yml`.

It opens a window on the same `data/` folder and serves the browser version from the same process, on http://localhost:3777 or the next free port, for as long as the window is open. The browser and the window show the same symbol, interval and chart type. A change in the browser reaches the window at once; the browser shows the window's changes after a reload, and until then a change in that tab saves its own symbol, interval, type and settings over the window's. The app doesn't print that address; it is the `url` in `data/tradecraft-app.json`. If `bin/tradecraft` already runs on the folder, the app shows a small "already running" window instead of a second chart.

Earlier versions looked only at the folder you started them from. A copied binary that you start from a folder outside a checkout used to keep its data in `data` there, and now uses the config folder. To go on with that data, set `TRADECRAFT_ROOT` to the folder that has `data` in it, or move the binary next to `data`.

## What's in it

| You get | Notes |
|---|---|
| 15 chart types | Candles, hollow candles, bars, Heikin Ashi, line, line with markers, step, area, baseline, columns, Renko, line break, range bars, Kagi, point & figure |
| Spreads and ratios | Type `BTCUSDT/ETHUSDT`, `AAPL - MSFT` or `SPY*2` to chart one symbol against another |
| Any timeframe | 1m to 1M plus custom ones like 7m, 2h, 3D, 2W. 1-second bars on Binance crypto |
| Up to 16 charts at once | 1, 2, 3, 4, 6, 8 or 16 charts, with symbol sync and crosshair sync |
| 89 built-in indicators, no cap per chart | Moving averages, RSI, MACD, Bollinger, Ichimoku, Supertrend, VWAP and anchored VWAP, session, visible-range and fixed range (anchored) volume profiles, ADX, pivots, volume tools, candlestick patterns and more. Formulas follow the Pine Script reference |
| Indicators on indicators, any timeframe | Build one indicator on another's output (an SMA of RSI), or show a higher timeframe's value (daily RSI on a 1h chart) without look-ahead |
| Volume profile | Visible-range, session and fixed range (anchored) profiles with point of control and value area |
| Your own indicators | Write one in the Indicator editor tab, or ask your AI agent to add a file to `custom/` |
| 13 drawing tools | Trend line, ray, extended line, horizontal line and ray, vertical line, parallel channel, rectangle, fib retracement, measure, long and short position, text. Drag a drawing to move it or drag its points to resize it; hold Shift for 45° steps and Ctrl (Cmd on Mac) to snap to a candle's open, high, low or close |
| Alerts | Up to 5 price or indicator conditions (all or any), or price crossing a drawn trend line, ray or horizontal line. One alert can watch a single symbol or every symbol on a watchlist. Checked every 15 seconds on your machine. Desktop pop-up, sound, and an optional Discord, Slack or Telegram webhook |
| Strategy tester | Rule builder or JSON, fees and slippage, stop loss, take profit, trailing stop, long and short, equity curve, trade list, CSV export |
| Bar replay | Pick a start bar, then step or play forward at 0.5x to 10x, on one chart or every chart in the layout. Paper trade while it plays, in a separate practice account |
| Screener | Crypto (Binance USDT pairs), US stocks, US ETFs and India's 100 largest NSE stocks, with a technical filter such as RSI below 30 |
| Heatmap | The 200 largest US companies by sector, or the 100 most traded crypto pairs |
| Paper trading | Market, limit and stop orders, bracket stop and target, positions and P&L |
| Calendars | Economic events by impact, plus US earnings and dividends for the next five trading days |
| News and financials | Headlines for crypto and US stocks; income statement, balance sheet, cash flow, ratios and key stats for US companies; market cap, supply, volume and all-time high for coins |
| Seasonals | Each year's path from 1 January, the average year, and a monthly returns table |
| A desktop app (preview) | TradingView's window drawn natively: header, symbol search, live prices, the watchlist, indicators in panes, the bottom bar with range tabs, Go to and a clock, the Settings dialog, and on a Mac the menu bar. [Details below](#desktop-app-preview); what it lacks next to the browser version is under [Limits](#limits) |
| Also | Compare symbols, log scale, chart image download, CSV export of bars and indicator values in your own format (columns, separator, date pattern, decimals), light and dark themes |

## Desktop app (preview)

A native version of TradeCraft, drawn in Go with [Gio](https://gioui.org) instead of a browser, is being built in stages. Started with no flags it opens its window on the same data folder as the browser version and serves the browser UI from the same process.

```bash
go run ./cmd/tradecraft-desktop                         # on the data folder the browser version uses
go run ./cmd/tradecraft-desktop -home /tmp/tc -port 0   # on another existing folder, on any free port
```

`-home` takes a folder that exists, and `-port` is the first port to try (3777 by default; 0 is any free one). `-h` lists every flag.

The window has TradingView's header, the chart under it, the bottom bar under the chart, and at the right a rail with a side panel:

- The button at the left opens the main menu: Help, which opens this README on GitHub, and a dark-theme switch.
- The symbol button opens symbol search, and so does typing a letter anywhere in the window. Pick a result with the arrow keys and Enter, or click it.
- The starred intervals sit next to it. The interval menu lists seconds, minutes, hours and days, and a star in it adds or removes a button in the header. Typing a digit (or a comma) opens the change-interval box: `4h` and Enter. The stars are saved in `state.json` and the browser version keeps them too.
- The chart-type menu has all 15 types.
- The Indicators button after the chart type, or `/`, opens TradingView's indicator dialog: a column at the left with Technicals (the built-in indicators) and My scripts (your own), chips for Indicators, Profiles and Patterns, and a list by name. Search matches a name or the first letters of its words ("ma" finds Moving Average Ribbon). A click, or Enter on the marked row, adds the indicator and leaves the dialog open; Esc closes it. An indicator anchored to a bar (Anchored VWAP, Fixed Range volume profile) closes the dialog instead and waits for a click on the chart. There are no favourites yet.
- Custom indicators draw in the colours their outputs name, as the browser does: CSS names, hex, `rgb()` or `hsl()`, and Lightweight Charts' blue (a line) or teal (a histogram) when an output names none.
- A chart with nothing saved yet has the volume and no indicators, as on TradingView. Today's browser version starts such a chart with an EMA and an RSI; the one that saves first decides what both show.
- Indicators on the price (moving averages, bands) draw over the candles with a tag on the price axis. The others get a pane of their own below it, half as high as the price pane, with its own scale, tags and legend; one indicator built on another goes into its parent's pane. The panes' sizes are fixed for now.
- Each indicator has a legend row at the top of its pane: its short name, its inputs with the source ("EMA 21 close") and its values, with 2 decimals for oscillators such as the RSI and the symbol's price decimals for the rest, at least 2 in a pane of their own, as on TradingView. Hovering it shows three buttons: Hide (Show when hidden), Settings and Remove. The volume's row has Hide and Remove (a hidden volume keeps its row until the app closes, as `state.json` has only whether the volume shows); after Remove, Volume in the Indicators dialog brings it back (with the volume shown, it adds a volume pane, as the browser does; TradingView adds a second volume on the price pane). The arrow under the rows folds the price pane's rows away.
- Settings opens a dialog with Inputs, Style and a timeframe for the indicator (daily RSI on a 1h chart, say). Every change shows on the chart while the dialog is open. Ok, Esc and a click outside keep the changes; Cancel puts back what the indicator had. Defaults › Reset settings returns the fields and the chart to the indicator's own values and leaves the dialog open. A colour button opens a palette of 80 colours. An input that takes a bar (Anchored VWAP) has "Pick on chart": click the bar to anchor it to.
- An indicator's markers (arrows, circles and squares, with text if it gives any, as MA Cross does) and bar colours (RSI Candle Colours) are drawn on the chart; on the line-like types a marker sits at the close, and bar colours show on candles, hollow candles and bars only.
- Visible Range, Session and Fixed Range volume profiles are drawn into the chart: the visible one follows what's on screen, the session one has a profile per session (day, week or month), and the fixed range one is anchored by clicking a bar. Each has a point of control and a value area.
- The gear before the dot (or `⌘,` on a Mac) opens Settings, TradingView's dialog with the sections TradeCraft has settings for. Symbol has the time zone (UTC or the local time) and how many bars a chart loads (200 to 50,000); Status line has Volume, which puts the bar's volume at the end of the legend's price line (off at the start; the volume bars are the Volume indicator's); Canvas has the vertical and horizontal grid lines and the price scale's margins, 10% above and 8% below at the start as on TradingView, for the price pane and every indicator pane. Number fields have step buttons, and the arrow keys step them too; a typed number is taken when you leave the field or press Enter. The dialog floats over the window, which stays in use: every change shows on the chart while it is open, but the number of bars, which loads again when the dialog closes. Ok, Esc and the close button keep the changes; Cancel puts them back; Enter closes nothing. Template › Apply defaults puts every section back at once. The volume isn't there: as on TradingView it is an indicator, which its legend row hides or removes and the Indicators dialog brings back.
- The dot at the right end says whether the data sources answer; hover it for the list.
- Under the chart is TradingView's bottom bar. Its tabs 1D, 5D, 1M, 3M, 6M, YTD, 1Y, 5Y and All show that range on the interval TradingView uses for it, and the tab stays marked until the chart is moved; tabs that the symbol's history can't fill are hidden once the data source has said where the history starts, and All goes to an interval that fits it. In a narrow window the tabs give way to one Date Range button with a menu of the same ranges. The clock at the right shows the chart's time, and a click on it picks UTC or the local time. The chart follows a daylight saving change by itself; a time zone changed in System Settings needs a restart.
- Go to, the calendar button after the tabs or `⌥G` (Alt+G on Windows), opens TradingView's dialog: a date as `YYYY-MM-DD`, a time for bars shorter than a day, and a calendar that also shows a year's months and twenty years to pick from. `Go to` or Enter puts that date's bar in the middle of the chart and keeps the zoom. The date and time are read in the chart's time zone. A day the market was closed goes to the next bar, a day after the last bar to the last one, and a date older than the bars on screen loads older bars first (up to 50,000 on the interval); a date before the symbol's first bar goes to the first bar. The tab `Custom range` takes two dates and shows the bars between them. In a narrow window the button is the last row of the `Date Range` menu.
- On a Mac the menu bar is TradingView Desktop's: TradeCraft (Settings…, Color theme, Quit), Edit (Undo, Redo, Cut, Copy, Paste and Select all, which act on the field you are typing in), Window (Hide TradeCraft, Hide others, Minimize) and View (Toggle full screen). Windows has no menu bar; Settings is the gear in the header.
- At the right edge is a rail with one button, Watchlist, which opens the side panel between the chart and the rail. Drag the panel's left edge to resize it (200 dp at least); drag it almost to the rail, or click the small tab on its edge, and it hides. The rail's button brings it back. At 600 dp or less neither the rail nor the panel shows, and once a narrow window has closed the panel it stays closed after the window is widened, until the rail's button opens it.
- On the chart: live bars (see [Where the data comes from](#where-the-data-comes-from)), log, percent and inverted scales, the crosshair, the legend, volume, the last price with its bar-close countdown, and panning and zooming with a mouse, wheel or trackpad. The wheel and a pinch zoom around the chart's right edge, as on TradingView, and with `⌘` held (Ctrl on Linux; not on Windows) the wheel zooms around the pointer. Over the price axis the wheel stretches the prices. `←` and `→` move the chart by a bar. `⌥L`, `⌥P` and `⌥I` (Alt on Windows and Linux) turn on log, percent and inverted scales, and `⌥R` resets the view. Shortcuts never fire while you type in a field. A chart opens with TradingView's bar spacing and room after the last bar, and keeps both, and how far it is scrolled, when you pick another symbol or interval. The time axis and the crosshair go on into the bars to come, in the hours the market had in the last week.
- With the pointer on the price axis, TradingView's two buttons show at its foot: `A` fits the scale to the bars in view (it goes off when you drag the axis, and a click turns it on again) and `L` is the log scale. The log scale keeps a range you set by hand; turning on percent turns `A` on. Each indicator pane has its own `A` and `L` for its own scale.

Both themes use TradingView's current colours, read off tradingview.com. A load that fails or returns no bars says why in the chart area, and the header keeps working. Indicators are computed off the interface thread, so the window keeps answering while a long one runs; an indicator that fails shows its reason in its legend row. While live bars come they are computed again at most every 1.5 seconds, as in the browser, and at once when earlier bars change under them (bricks of a new Renko box, bars reloaded after a gap). What the window doesn't have yet is under [Limits](#limits).

### Watchlist

The panel shows one list at a time, with each symbol's last price, the day's change and the change in percent.

- **Lists.** The name at the top of the panel opens the list menu: Make a copy, Rename, Clear list and Delete list for the list on screen, Create new list, then the lists themselves and All lists. Clear list and Delete list ask first, and the last list can't be deleted. All lists shows every list under a heading of its own; there the menu's actions name the list they act on, the active one (its heading is blue), and a click on a heading makes that list the active one.
- **Adding and removing.** The + button opens symbol search; the dialog stays open after a pick so you can add several, and a symbol the list already has stays where it is. Hovering a row shows a button that removes it. A click on a row shows its symbol on the chart.
- **Sorting.** Click Symbol, Last, Chg or Chg% to sort by it, again to reverse it, and the button at the right end of the titles to go back to the list's own order. The sort isn't saved. In a panel too narrow for all the numbers, the Chg column is left out.
- **Reordering.** Drag a row up or down in its list; near the top or bottom edge the list scrolls. In All lists you can also drop it on another list, on a row or on the list's heading (a drop on the heading's upper half goes to the end of the list above it, the lower half to the top of its own list). A drop on sorted rows keeps the order they are shown in and ends the sorting, as on TradingView. Esc cancels the drag.
- **Prices.** Every 5 seconds the panel asks for the prices of the symbols it shows, and not at all while it is hidden or the window is minimised (on macOS also while the window is covered). A price that changed is drawn plain, then half a second later its digits from the first one that changed turn green or red, as on TradingView. The row of the chart's symbol also takes each live price the chart gets, and shows whichever of that and its quote came last. A symbol without a quote shows dashes.

The lists, the list on screen and whether All lists is on are `watchlists`, `activeWatchlist` and `watchlistShowAll` in `data/state.json`. The browser version reads and writes the same three, so a list changed in the window shows in the browser after a reload, in the same order, and one changed in the browser shows in the window at its next frame. The panel's width and whether it is open are `sideW` and `sideOpen` in `data/desktop.json`.

Symbol, interval, chart type, log scale, the percent and inverted scales (the pane's `scale` and `inverted`, which the browser version keeps without reading them), theme, the chart's indicators (which, their settings, colours, timeframe and whether hidden) and what Settings changes (`settings.utc`, `settings.bars`, and `settings.look`'s `grid`, `marginTop`, `marginBottom` and `legendVolume`) are in `data/state.json`, which the browser version reads and writes too. The browser version draws the same margins, 10% and 8% when `settings.look` has none, shows the legend's volume when `legendVolume` is on, and its own Settings page keeps the look keys it doesn't show. What only the window remembers, its size, whether it is windowed, maximized or full screen, the side panel, and whether the legend's rows are folded (`legendCollapsed`), is in `data/desktop.json`, which the browser never reads.

The flags of the first stage open its bare window instead of the app: one chart and a row of timeframe buttons, for measuring and benchmarks. It doesn't take `-home` or `-port`. To try it with 50,000 hours of BTCUSDT that ship with the source, and no network:

```bash
go run ./cmd/tradecraft-desktop -fixture internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz
```

`-bare` opens it on the network (`-symbol BINANCE:ETHUSDT -tf 4h`), and `-theme light` in the light theme. There `T` and `Shift+T` step through the chart types and `K` switches the theme. How fast and how small it is on an Apple M4 is in `docs/desktop-perf.md`.

`-shell` with `-fixture` opens the app's whole window on the same bars instead, for measuring it: it starts no server, takes no lock, and keeps its state in a temp folder that it removes when it closes. `-indicators ema:21,rsi,macd` puts indicators on its chart. `cmd/tradecraft-desktop/perf.sh shell` measures it against the first stage's limits; the numbers are in `docs/desktop-perf.md` under "Stage 1b shell".

The widgets the app is made from (buttons, text fields, menus, switches, dialogs, lists, tabs, tooltips and toasts, and the icons) are in a gallery window with no chart:

```bash
go run ./cmd/tradecraft-desktop -gallery               # dark
go run ./cmd/tradecraft-desktop -gallery -theme light
```

A row of buttons at the top picks the page. The gallery goes with `-theme` and no other flag.

## The same app in the browser (preview)

The desktop app's window also runs in a browser page, compiled to WebAssembly. `tradecraft` and `tradecraft-desktop` serve it at `/app`, next to today's browser version at `/`. Today's version stays at `/` and stays the complete one until the new page does everything it does.

### Open it

`./start.sh` builds the page and then the server, so after it the page is at http://localhost:3777/app (or the port the server prints). From a checkout by hand:

```bash
go generate ./internal/webapp     # build the page (about 5.4 MB with gzip); needs only Go
go build -o bin/tradecraft ./cmd/tradecraft
bin/tradecraft                    # then open http://localhost:3777/app
```

`go generate` has to come before `go build`, because the page is built into the server. A `tradecraft` built without it still answers at `/app`, with a page that says how to build it, and `/` works as always. When the start scripts can't build the page, for example without a network the first time, they stop and print the command that starts TradeCraft without it.

The page needs a browser with WebAssembly and WebGL. It loads about 5.4 MB once; after that the browser keeps it and asks only whether it changed.

### What works

- The same window as the desktop app: the header, symbol search, the interval box and the starred intervals, the 15 chart types, indicators with their panes, legend rows, Indicators and settings dialogs, the watchlist panel, the bottom bar's range tabs, Go to and clock, the price axis' `A` and `L`, the Settings dialog, and live bars.
- One saved state for everything. The page reads and writes the same `state.json` as the desktop app and today's version. A change in one tab shows in the other tabs and in an open desktop window at once, without a reload, and the other way round. When the same thing is changed in two places at nearly the same time, the last change wins. Today's version at `/` shows the page's changes when you reload it.
- The keyboard as in the desktop app: a letter opens symbol search, a digit the interval box, `/` the Indicators dialog, `←` and `→` move the chart by a bar, and `⌥L`, `⌥P`, `⌥I`, `⌥R` and `⌥G` (Alt on Windows and Linux) do what they do there. `⌘T`, `⌘L`, reload, zoom, the other Alt keys and the browser's other shortcuts stay the browser's. On a keyboard for another alphabet, such as Cyrillic or Greek, the letter that opens symbol search, select all, undo and redo go by the key's place.
- Text fields take your system's editing keys. Copy, cut and paste use the browser's own clipboard events, so they ask no permission and also work when you open the page from another computer.
- The wheel, two fingers on a trackpad and a pinch zoom and pan the chart, as in the desktop app, without zooming the page. With `⌘` on a Mac the wheel zooms around the pointer; on Windows and Linux the page has no key for that.
- On a touch screen one finger drags the chart, an axis or a list, two fingers zoom the chart around their middle, and a tap is a click.
- An address opens a chart: `/app?symbol=BINANCE:BTCUSDT&interval=4h`. Either part can be left out. `symbol` takes what symbol search takes, and `interval` what the interval box takes, TradingView's `240` and `D` included; an interval that isn't one is ignored, with a message. The address's chart is saved as the one on screen, so an open desktop window shows it too. Without either part, `/app` opens the saved chart and changes nothing. The address stays as you opened it, as on TradingView: another symbol in the page doesn't change it, and a reload opens the address's chart again. Back leaves the page.
- The tab's title has the symbol, its price and the day's change, also while another tab is in front.
- If the server stops, the page says it couldn't save and keeps trying. Once the server is back, the change is saved and a chart that couldn't load meanwhile loads.
- If the saved state can't be read when the page starts, the page says so and saves nothing, so your file stays as it was.
- The main menu's "Classic version" opens today's version in the same tab.

### What it can't do yet

- Everything that the desktop app doesn't have yet either: drawing tools, more than one chart, alerts, the strategy tester, the screener and the other panels (see [Limits](#limits)).
- A screen reader sees nothing: the page is one drawn canvas. Text on it can't be selected with the mouse.
- It isn't designed for a phone. What shows only under a mouse, such as the crosshair and the buttons of the legend's rows, can't be reached with a finger.
- Chinese, Japanese and Korean text shows as boxes: only the Inter font is in the program. The desktop app has the same limit.
- Custom indicators are computed by the server, which gets all the chart's bars for each run. With one on the chart, a pan has a frame of up to about 70 ms when it is computed again.
- Each open tab keeps a connection to the server for its changes, and a browser opens six to one server. With six tabs of TradeCraft open in Chrome, a seventh stays on its loading screen until you close one.

### Where it was tried

Chrome 158 on a Mac (Apple M4, macOS 26.6.2), through Playwright, with touches, pinches and an input method imitated by Chrome's developer tools. Firefox, Safari, Windows, a real touch screen, a real input method and a page opened from another computer haven't been tried yet.

Measured in that Chrome with 50,000 one-hour bars, at a window of 1280 × 800 ([docs/web-perf.md](docs/web-perf.md) has how and the rest):

| | Limit | Measured |
| --- | --- | ---: |
| Size of the program with gzip | 8 MB | 5.41 MB |
| First chart, first visit | 2 s | 233 ms |
| First chart, cached | 1 s | 252 ms |
| Panning 1,280 candles | 55 frames a second | 60.1 |
| The same with EMA 21, an RSI pane and a MACD pane | | 60.0 |
| Idle for 10 s | no frames | 0 |

### On another computer

`bin/tradecraft -host 0.0.0.0` lets other devices on your network open the page, at the `Also on your network` address the server prints. Each browser there has to be paired with the code the server prints before it gets anything; see Open it from another machine.

## Where the data comes from

All free and public, with automatic fallbacks:

| Market | Sources | Limits |
|---|---|---|
| Crypto | Binance, then Binance's market-data mirror, Binance.US, Coinbase, Kraken | Live. If Binance is blocked where you are, Coinbase and Kraken take over |
| US stocks, ETFs, NDX | Yahoo when reachable, Nasdaq's public API | About 10 years of daily history. Intraday history is today's session only unless Yahoo is reachable |
| Forex | Yahoo, then Kraken (your own OANDA token goes first, below) | Kraken gives the last 720 bars per timeframe |
| CME futures: NQ, MNQ, ES, MES | Yahoo's continuous front month (type `NQ`, `MNQ`, `MES` or `ES1!`) | About 10 minutes delayed, and the chart says so. Live with your own Polygon futures key (below) |
| Crypto perpetual futures | Binance USD-M futures, then Bybit (type `BTCUSDT.P` or `BTC.P`). `BYBIT:BTCUSDT.P` or `BLOFIN:BTCUSDT.P` picks that exchange's own perpetual | Live |
| Indices, other futures, non-US stocks | Yahoo (type `YAHOO:^FTSE`, `YAHOO:GC=F`, `YAHOO:VOD.L`) | Only when Yahoo isn't rate limiting your connection |
| Deriv synthetic indices (Volatility 75, Boom, Crash, Jump, Step) and Deriv's forex | Deriv's public feed (type `R_75`, `BOOM1000` or `DERIV:frxEURUSD`; search "vol 75") | No account needed. Deriv keeps about a year of daily bars |
| Economic calendar | Forex Factory's weekly feed | This week only |

The status dot at the top right of the app, or `GET /api/probe`, shows which sources work from your connection.

Bars older than a chart's load, which replay and compare will ask for, come from Binance (spot and futures), Bybit, Coinbase, Yahoo (daily bars back to the first trade, hourly 730 days, 2 to 30 minutes 60 days, 1 minute 30 days), your own Alpaca and OANDA keys, and your CSV imports: `GET /api/candles?…&end=<seconds>` in the server, `Data.CandlesBefore` in the desktop app and in the page at `/app`. They come only from the symbol's own source, never from a fallback that charts another instrument (Coinbase's BTC-USD while Binance is down), and an end before the first bar is an empty answer that says so. [docs/data-sources.md](docs/data-sources.md) has how far back each source goes and how that was checked.

In the desktop app, the chart stays up to date once its bars have loaded. A Binance symbol that Binance itself served gets Binance's kline stream on every interval Binance streams (1s to 1M; Binance futures from 1m). A spot stream is tried on Binance's main host first, then on its market-data mirror. Everything else asks for the last five bars every 3 seconds on a crypto exchange (Binance, Coinbase, Kraken, Bybit, BloFin) and every 10 seconds otherwise. A poll goes through the data sources' cache, which keeps an answer for 1.5 seconds below 1m, 4 seconds from 1m, 15 seconds from 1h and a minute from 1D up, so a polled chart can be that much older than the poll: a polled 1h chart moves about every 15 seconds, a daily one about once a minute. A stream that drops is opened again 3 seconds later. While no stream opens, after a drop or from the start, the chart polls and the stream is tried again after 3, 6, 12 seconds and so on, up to once a minute. Each time a stream opens, the last five bars are asked for once, so the bar that was forming when it dropped gets its close. A stream that says nothing for a minute is pinged, and counts as dropped if no answer comes within 10 seconds. After the computer wakes from sleep, the stream is opened again at once. Bars missed while the connection was down are loaded again, at most every 30 seconds, instead of being drawn as a jump. The status dot is the data sources' answer to a check made after each load and each time the live connection changes; while the chart polls, the first poll that brings bars also turns a red dot green. Renko, line break, range bars, Kagi and point & figure redraw every brick from all the bars on each update, so they take live bars at most once a second. They and Heikin Ashi do that work off the thread that draws the window. A poll that brings nothing new redraws nothing.

## Your own data feed (optional)

The public sources need no account. If you have a market data key, add it and charts use it first. When your key can't load a chart, the public sources carry it and the chart says why. Every chart's legend names the source it's on.

| Provider | Covers | What it costs |
|---|---|---|
| Alpaca | US stocks and ETFs, any timeframe | A free account at alpaca.markets gives live prices on the IEX feed. Alpaca's paid plan adds the full market feed (`"feed": "sip"`) |
| Polygon (now called Massive) | US stocks, any timeframe | The free plan is end-of-day only, 5 requests a minute. Paid plans are 15-minute delayed or live |
| Polygon futures | NQ, MNQ, ES and MES, 1m to 1D | A Polygon futures plan; the Advanced plan is live. Charts the front contract (NQZ6 and so on), which moves to the next one 8 days before expiry |
| OANDA | Forex and metals (EURUSD, XAUUSD), and anything your account lists as `OANDA:XAU_USD` or `OANDA:NAS100_USD`, 1m to 1D | A token from a free demo account or a real one. These are OANDA's own prices, not exchange data, so `NAS100_USD` is OANDA's index CFD price and not CME futures. What you can chart depends on your account and country |

Put your keys in `data/feeds.json` (make the file with any text editor, and leave out the provider you don't use):

```json
{
  "alpaca": { "keyId": "PK...", "secretKey": "...", "feed": "iex" },
  "polygon": { "apiKey": "..." },
  "oanda": { "token": "...", "account": "practice" }
}
```

For OANDA, use `"account": "practice"` with a demo account's token and `"live"` with a real account's. Each token only works on its own server.

For Alpaca, sign up at alpaca.markets and generate an API key pair in your dashboard (a paper trading account's keys read market data too). TradeCraft only reads prices with it.

The file stays on your computer. The data folder isn't in git, updates leave it alone, and each key goes only to its own provider, in a request header. A change to the file applies on the next chart load.

## Your own data files

The strategy tester's **Your own data** row imports two kinds of CSV, kept in `data/imports/` on your computer.

- **Bars.** Columns `time, open, high, low, close, volume`, one symbol per file. An Alpaca export (`symbol, timestamp, open, ...`), a TradingView export and MetaTrader's separate date and time columns all read as they are. Times can be ISO (`2026-10-14T14:30:00Z`), `2026-10-14 14:30:00` (read as UTC) or Unix seconds. The file charts as `CSV:NAME` on its own timeframe and any longer one, built from its bars (1-minute bars give 5m, 1h, 1D and the rest), and backtests like any other symbol. Charts and tests use the most recent 20,000 bars at the timeframe you pick.
- **Signal.** Columns `time, position`, where position is `1` (long), `0` (flat) or `-1` (short), or the words long, short and flat. Each row is the position to hold from that bar's close; it fills at the next bar's open, like every signal in the tester. The file becomes an indicator (`custom/signal-<name>.js`) and loads into the tester as rules, so **Run on chart** and **Run quant checks** test your strategy exactly as your own code decided it. Open the bars the signal was made on first.

With no settings to vary, a signal gets the deflated Sharpe, cost stress and Monte Carlo checks; walk-forward, overfitting and nearby settings need a setting like an indicator's length. `POST /api/import/bars?name=NAME` and `POST /api/import/signal?name=NAME` take the CSV as the request body, for scripts (see [`docs/api.md`](docs/api.md)).

## Your own indicators

Each custom indicator is a JavaScript file in `custom/`, in one standard format: [`docs/custom-indicators.md`](docs/custom-indicators.md) sets out the inputs, outputs, plotting and how to add one, and [`docs/indicator-template.js`](docs/indicator-template.js) is a file to start from. Every indicator is checked against the format before it loads, and a file that doesn't fit is refused with each problem named. This one is included as an example:

```js
export default {
  name: 'EMA ribbon squeeze',
  overlay: true,
  inputs: [{ key: 'fast', label: 'Fast EMA', type: 'int', default: 8 }, { key: 'slow', label: 'Slow EMA', type: 'int', default: 34 }],
  outputs: [{ key: 'fast', label: 'Fast', kind: 'line', color: '#26a69a' }, { key: 'slow', label: 'Slow', kind: 'line', color: '#ef5350' }],
  calc(bars, p, ta) {
    const close = ta.source(bars, 'close');
    return { fast: ta.ema(close, p.fast), slow: ta.ema(close, p.slow) };
  },
};
```

The desktop app's Indicators dialog lists these under My scripts. One saved in the Indicator editor of the browser version it serves shows up while the app runs; one you write into `custom/` yourself, or have the command line add, shows up after a restart.

`ta` has `sma, ema, rma, wma, hma, rsi, atr, stdev, highest, lowest, crossover, crossunder, source` and `compute(id, bars, params)` for any built-in indicator. Return `markers` to put arrows or labels on the chart. To turn a Pine `alertcondition` into an alert, return the signal as an output (1 or 0) and alert on it: [`docs/alert-example.js`](docs/alert-example.js) is a working one.

## Strategy format

The tester, alerts and screener share one rule format, so an AI agent can write strategies for you:

```json
{
  "indicators": { "fast": { "id": "ema", "params": { "length": 9 } }, "slow": { "id": "ema", "params": { "length": 21 } } },
  "entryLong": [{ "left": "fast", "op": "crossesAbove", "right": "slow" }],
  "exitLong": [{ "left": "fast", "op": "crossesBelow", "right": "slow" }],
  "stopLossPct": 5, "feePct": 0.1, "slippagePct": 0.05
}
```

Entry conditions must all be true. Exits need all of theirs too, unless you set `"exitMatch": "any"` to exit on whichever one fires first. `"maxBarsInTrade": 10` closes a trade after 10 bars if nothing else has.

`"spreadPct"` is the bid to ask spread: buys fill at the ask, sells at the bid, and stops trigger on that side (the tester's Live spread button reads it from Binance, Coinbase or Kraken). `"intrabar"` sets how stops and targets fill inside a bar: `"worst"` (stop first when a bar touches both, the default), `"ohlc"` (TradingView's path: open, the nearer of high and low, the other, close) or `"magnifier"` (the real lower-timeframe bars inside each bar, like TradingView's bar magnifier).

Operators: `>`, `<`, `>=`, `<=`, `crossesAbove`, `crossesBelow`, `crosses`. Operands: a number, a price field (`close`, `high`, `hl2`...), an indicator key, or `key.output` such as `macd.signal`. Signals use a bar's close and fill at the next bar's open.

A backtest shows how rules did on past prices. It doesn't tell you whether the result was luck.

## Drive it from your own code

Everything in the app runs through a local HTTP API on your computer, so your own scripts can use it: bars and quotes, backtests with the quant checks (`POST /api/backtest`), alerts with webhooks, and a live stream of alerts as they fire and of changes to your saved charts and lists. [`docs/api.md`](docs/api.md) lists every request. `examples/` has working Python and Rust programs, with nothing extra to install:

```bash
python3 examples/python/tradecraft.py
cd examples/rust && cargo run --release
```

Add `--listen` to either one to print alerts as they fire. Trading real money happens in PTQ (below).

## Command line and AI agents

`tradecraft-cli` runs the same operations from a terminal, and `tradecraft-cli mcp` serves them to AI agents (Claude Code, Codex, Cursor) as MCP tools: search, quotes, bars, indicators, backtests with the quant checks, scans, screeners, news, financials, calendars and alerts. It works without the app running, on the same data folder (alert changes go to the app when it's running on that folder), or against a running app with `--connect http://127.0.0.1:3777`.

```bash
go build -o bin/tradecraft-cli ./cmd/tradecraft-cli
bin/tradecraft-cli compute rsi BTCUSDT --tf 4h
bin/tradecraft-cli backtest BTCUSDT --strategy ema-cross.json --quant-checks   # the JSON from Strategy format above
claude mcp add tradecraft -- "$PWD/bin/tradecraft-cli" mcp
```

Every command and tool, and setup for other agents, is in [`docs/cli.md`](docs/cli.md). It reads data and runs research; nothing in it places orders or reaches PTQ.

## Works with PTQ

If you run [PTQ](https://www.part-timequant.com/) on the same computer (`ptq serve`), TradeCraft finds it automatically:

- **Check with PTQ** appears under every strategy tester result. It sends the rules to PTQ, which backtests them on its own engine and checks whether the result was luck: walk-forward, overfitting (PBO), deflated Sharpe and higher costs. The strategy is saved in your PTQ.
- **The PTQ tab** shows your PTQ account, positions, armed strategies and recent orders, with a button that stops all PTQ trading.
- **Trading it** happens in PTQ. Connect your account in PTQ, then arm the strategy on the command line (`ptq arm-strategy <id> --max-notional 100`). PTQ shows what you're agreeing to before anything trades.

TradeCraft never sees your PTQ licence key or your exchange keys, never places an order and never arms a strategy. It can only make PTQ do less: engage its stop, or disarm a strategy. It reads the lease `ptq activate` saved on this computer and talks to PTQ on `127.0.0.1:8787` (set `PTQ_URL` to change that). PTQ's builder takes SMA, EMA, RSI, ATR, ROC, standard deviation, Bollinger Bands, MACD, Donchian highs and lows and volume; anything else is refused with the reason rather than approximated.

## Open it from another machine

`bin/tradecraft -host 0.0.0.0` makes TradeCraft answer other machines on your network as well. A browser on another machine has to be paired first: until then it gets a "Pair this browser" page and nothing else, not the charts, the API, the alerts or the event stream.

- **The code.** TradeCraft prints it in the terminal where it runs (`Pair:  ABCD-EFGH  (until 14:05)`), shows it at `http://localhost:3777/pair` on that machine, and `tradecraft-cli pairing` prints it too. Type it on the other machine's pairing page. A code pairs one browser and lasts 15 minutes; a new one is printed whenever one is needed, and a restart makes a new one.
- **Wrong codes.** Five wrong codes from one address (one IPv6 /64) pause that address for 10 minutes. Twenty wrong codes from anywhere within 10 minutes pause pairing for everyone for 10 minutes and replace the code. The host's `/pair` page shows a pause and has a Resume pairing button; `tradecraft-cli pairing resume` does the same. Behind a reverse proxy every visitor has the proxy's address, so one of them can pause pairing for all, and Resume is the way out.
- **After pairing.** The browser gets a cookie that its scripts can't read and other websites can't make it send. It stays paired after a restart, for at most 400 days and until it goes 90 days without a visit; then it pairs again. TradeCraft keeps only a hash of the cookie, in `pairing.json` in the data folder.
- **Unpairing.** Revoke a browser on `http://localhost:3777/pair` on the host, or with `tradecraft-cli pairing revoke <id>` (or `all`). Its open pages stop getting answers at once. A paired browser can also unpair itself on its own `/pair` page.
- **The host itself needs no pairing.** A request from the machine TradeCraft runs on, over loopback and addressed to `localhost`, `127.0.0.1` or `[::1]`, is answered as before. The CLI, the MCP server and your scripts on that machine work unchanged. The desktop app's server listens on its own machine only, so it never shows a code. On the host, open `http://localhost:3777`: the same machine opened by its network address (`http://192.168.1.5:3777`) asks to pair, because that connection doesn't come over loopback and the server can't tell it from another machine's. In Docker with a bridge network, connections come from the bridge, so the host's browser pairs like any other and the code is in `docker logs`. The name must be spelled `localhost`, `127.0.0.1` or `[::1]`: `LOCALHOST` or `localhost.` gets 403.
- **Host only.** Stopping the server (`POST /api/shutdown`), the list of paired browsers, and adding or deleting custom indicators are for the host, not for paired browsers. A custom indicator is code that the host's own page runs, so a paired browser could otherwise use one to act as the host.
- **Revoking doesn't undo changes.** What a paired browser changed stays: its alerts (with any webhook it set, which keeps receiving alerts), watchlists, drawings and imports. Check them after revoking a browser you don't trust.

**Plain HTTP.** TradeCraft doesn't do HTTPS. The code typed on the other machine, and the cookie after it, cross the network in clear text, so anyone who can watch that network can copy them. Pair only on a network you trust (your home Wi-Fi, or a VPN such as WireGuard or Tailscale), or put TradeCraft behind a reverse proxy that does TLS, such as Caddy or nginx.

**Other names and reverse proxies.** TradeCraft answers only to its own addresses, so `http://pi.local:3777` or a proxy's domain gets 403 until you list the name: `-host-name pi.local,trade.example.com`. A proxy on the same machine connects over loopback, so TradeCraft counts a request as coming from another machine when its Host isn't a loopback name, when it is HTTP/1.0, or when it carries a forwarding header (`X-Forwarded-For`, `X-Real-IP`, `Forwarded`, `Via` and the like). It never believes what those headers say. Have your proxy send one: Caddy and Traefik add `X-Forwarded-For` by default, and in nginx add `proxy_set_header X-Forwarded-For $remote_addr;`. nginx's defaults (HTTP/1.0 to TradeCraft) are caught as well, but nginx with `proxy_http_version 1.1` and no forwarding header is not.

Don't open TradeCraft to the network with a bare TCP forwarder: socat, `ssh -R` with `GatewayPorts`, `kubectl port-forward --address 0.0.0.0`, Windows `netsh portproxy`, `tailscale serve --tcp`. It adds no header and passes on whatever Host the visitor sends, so everyone who reaches it counts as the host, with no pairing, the pairing code and the right to stop the server. Use `-host 0.0.0.0` or an HTTP proxy instead.

## Commands

| Command | What it does |
|---|---|
| `./start.sh` | Build the page for `/app` and the server, start, and open your browser |
| `bin/tradecraft` | Start without opening a browser (`-open` opens it) |
| `bin/tradecraft -port 4000` | Start on another port (`PORT=4000` works too) |
| `bin/tradecraft -host 0.0.0.0` | Let other devices on your network open it, each browser once it is paired with the code the server prints (see Open it from another machine) |
| `go run ./cmd/tradecraft -dev` | Serve the UI from `web/` on disk, so edits show on reload, and the page at `/app` from `internal/webapp/dist`, so a rebuilt one shows without building the server again |
| `go generate ./internal/webapp` | Build the app as a WebAssembly page for `/app`, and print its size |
| `go run ./build/webbench` | Serve the page with 50,000 bars to measure it in a browser ([`docs/web-perf.md`](docs/web-perf.md)) |
| `go build -o bin/tradecraft-cli ./cmd/tradecraft-cli` | Build the command line and MCP server ([`docs/cli.md`](docs/cli.md)) |
| `go run ./cmd/tradecraft-desktop` | Open the desktop app (preview) on the data folder, and serve the browser version from it |
| `build/wasm-imports.sh` | Check that the desktop shell imports nothing a browser build can't have; prints nothing when it holds |
| `GOOS=js GOARCH=wasm go build ./internal/desktop/...` | Build the desktop shell for WebAssembly, as CI does |
| `go test ./...` | Offline tests: indicators, backtester, quant checks, providers, imports, alerts, server, CLI and MCP |
| `PTQ_URL=http://127.0.0.1:8787 bin/tradecraft` | Point the PTQ connector somewhere else |
| `bin/tradecraft -host 0.0.0.0 -host-name pi.local` | Answer other machines, each browser once it is paired with a code, also by another name such as `pi.local` or a reverse proxy's domain (see Open it from another machine) |
| `bin/tradecraft -version` | Print the version and the commit it was built from, as `tradecraft-server 0.1.0 (a1b2c3d4e5f6)`. `tradecraft-cli -version` (or `tradecraft-cli version`) and the desktop app's `-version` print theirs; the desktop app opens no window. A build without the release's `-ldflags` says `0.1.0-dev`, with the commit when `go build` recorded one, and `+dirty` after it when the checkout had uncommitted changes |
| `go run ./build/notices` | Regenerate the third-party licences (`internal/notices/THIRD_PARTY_NOTICES.txt`) after adding, removing or updating a dependency; `-check` only compares, as CI does |

`QT_DATA_DIR` moves the data folder, `QT_OFFLINE=1` serves bundled test data instead of the network, and `QT_TIMEOUT_MS` changes the upstream request timeout (10 seconds by default).

## How it's built

| Path | What it is |
|---|---|
| `cmd/tradecraft` | The binary: flags, port selection, startup |
| `cmd/tradecraft-cli`, `internal/cli` | The command line and the MCP server for AI agents |
| `internal/server` | Routes, the host-name check, pairing for other machines (`pairing.go`), static files, server-sent events |
| `internal/providers` | Market data from every source, with fallbacks and caching |
| `internal/ta` | The indicator engine (all 89 built-ins) |
| `internal/backtest`, `internal/quant` | Strategy tester and quant checks |
| `internal/alerts` | Alert rules, the 15-second checker, webhooks |
| `internal/customjs` | Runs your `custom/*.js` indicators in an embedded JavaScript interpreter ([goja](https://github.com/dop251/goja)) |
| `internal/imports`, `internal/marketinfo`, `internal/ptq` | CSV imports; news, financials and calendars; the PTQ connector |
| `web/` | The UI, embedded into the binary |
| `internal/paths`, `internal/state`, `internal/instance`, `internal/filelock` | Where the data folder is; a Go model of `state.json` and the one `Store` that writes it; the record and lock of the process that owns a folder; the file lock under both |
| `cmd/tradecraft-desktop`, `internal/desktop` | The desktop app (preview), drawn with Gio: the window's content (`shell`), the chart engine and its scales (`chart`), live bars from Binance's streams or by polling (`live`), the colour tokens (`theme`), the bundled Inter font (`fonts`), the widget kit (`kit`) and its icons (`icons`), the watchlists' operations (`watch`), the indicators' calculation off the interface thread (`indicators`), one background load at a time (`loader`), and small native pieces (`single` for one window per folder, `quit`, `pinch`, `macmenu` for the Mac's menu bar, `visible` for whether the window can be seen) |
| `cmd/tradecraft-web` | The page at `/app`: the desktop app's window in a browser, with what touches the browser (requests, events, reading the address, the title, the keyboard, the clipboard, pinches, stored preferences) |
| `internal/webclient` | The page's side of the server's HTTP API: bars, quotes, search, indicators and the event stream, for the shell's `Data` |
| `internal/state/remote` | The saved state in a page: it sends only the keys that changed, tries again when the server is away, sends what is left when the tab closes, and takes in changes from elsewhere |
| `internal/webapp` | Builds the page (`go generate`) and serves it under `/app`, compressed and embedded in the server |
| `build/webbench` | A server with 50,000 bars for measuring the page in a browser |
| `internal/version` | The one version and commit every binary prints with `-version`, set by the release build with `-ldflags "-X tradecraft/internal/version.Version=… -X tradecraft/internal/version.Commit=…"` |
| `build/notices`, `internal/notices` | The generator of the third-party licences and the package that embeds what it writes |
| `quant-terminal/` | The original Node.js app TradeCraft was ported from, kept as the reference the Go code is tested against |

`internal/desktop/shell` is what the window shows: the header, symbol search, the interval box, the chart-type menu, the shortcuts, the chart under them with its indicator panes and legend, the bottom bar (range tabs, Go to, clock), the Settings dialog, and the rail and side panel with the watchlist. It asks for everything through two interfaces. `shell.Data` supplies bars, symbol search, quotes and the data sources' state (the watchlist's prices come from its quotes); the desktop app fills it with direct calls into `internal/providers`, and the web version with the server's HTTP API. `shell.State` is the saved state (`View`, `Update`, `Subscribe`), which `*state.Store` already is. A small third interface holds what one surface remembers for itself, which is `desktop.json` on the desktop. `internal/desktop/watch` ports the browser version's watchlist operations (add, move, rename, delete, the order the lists are shown in, price formatting) to the lists of `state.json`; it draws nothing, and the panel and its tests share it. The shell imports no server, providers, `os` or cgo, so CI compiles it for WebAssembly: the `wasm` job runs `build/wasm-imports.sh`, which lists what it may import (`internal/state`'s types are a known exception), builds `./internal/desktop/...` with `GOOS=js GOARCH=wasm`, vets `cmd/tradecraft-web` and starts it under Node, builds the page with `go generate ./internal/webapp`, and fails when it is more than 8 MB gzipped. What is native stays in `cmd/tradecraft-desktop`: the lock, the window, the pinch hook, the menu bar's wiring and the HTTP server.

The desktop widget kit's sizes, spacings and colours are measured on tradingview.com, not guessed: the numbers, how each was read and what still differs from TradingView (the font, the icons, the glass behind dark dialogs) are in `docs/superpowers/specs/tradingview-ui-measurements.md`, and a test checks the colour tokens against that file. Each gallery page has golden images in both themes at 1× and 2×, and so do the shell's header, menus and dialogs; the tests compare against them. The icons are the app's own drawings, kept as SVG in `internal/desktop/icons/src` and compiled to Go by `internal/desktop/icons/gen`.

The browser draws charts with its own copy of the indicator code (`web/lib/`). The Go engine computes the same values for the screener, backtests and alerts, and its tests check it against that JavaScript to floating-point tolerance. See `docs/PORTING.md` for how the port was done and `docs/BRAND.md` for the name and logo.

The page in a browser is the desktop app's interface compiled to WebAssembly and drawn on a canvas with WebGL. It asks the server it came from for everything, and the desktop app and every open page follow each other's changes through the server's event stream. Its numbers are in [`docs/web-perf.md`](docs/web-perf.md).

The desktop window's numbers are in [`docs/desktop-perf.md`](docs/desktop-perf.md), measured on an Apple M4: panning 1,280 candles takes a build p99 of 0.98 ms and a frame p99 of 5.30 ms at 60.0 fps, with a peak of 209 MB; with EMA 21, an RSI pane and a MACD pane, 1.71 ms, 7.26 ms and 243 MB; idle for 10 s, 0 frames and 0.71 ms of CPU at 83 MB.

On an Apple M4 with 50,000 bars, all 89 built-in indicators take 68 ms in Go against 302 ms in Node, and the quant checks on ten years of daily bars take 14 ms against about 130 ms. Custom JavaScript indicators are the exception: the embedded interpreter is slower than V8, so a custom indicator on 50,000 bars takes tens of milliseconds instead of a few. On the few hundred bars alerts use, it's under a millisecond.

## Where it's going

TradeCraft is turning into two things that look and behave exactly like TradingView: a desktop app for macOS, Windows and Linux that matches TradingView Desktop, and a web version you run on your own machine that matches tradingview.com. Both are one interface, written in Go and drawn with [Gio](https://gioui.org): native on the desktop, and compiled to WebAssembly for the browser. The aim is to come as close as a local app can to TradingView's Ultimate plan, with free data where it exists and your own keys where it doesn't.

It is built in stages, each a pull request: the chart, then the app around it, the same app in the browser, TradingView's drawing toolbar, layouts and tabs, the panels, installers, and then the rest of Ultimate's charts and tools. Built so far: the chart engine (stage 1a); a lock that makes one process the writer of the data folder, and a Go model of `state.json`; the widget kit with its gallery; and stage 1b, the window: a desktop app that starts from the saved state, serves the browser version, keeps one window per data folder, and has TradingView's header, symbol search, the interval box, the chart types and the shortcuts, a chart that live bars keep up to date, the right-hand rail and side panel with the watchlist, and indicators with their panes, legend rows, Indicators and settings dialogs, markers, bar colours and the three volume profiles, the bottom bar's range tabs, Go to and clock, the price axis' A and L buttons, the Settings dialog and the Mac menu bar, with the shell building for WebAssembly in CI. Left over from 1b: resizable indicator panes, indicator favourites and the rest of TradingView's settings sections. Stage 1c put the same app in the browser, at `/app` beside today's version; it still has to be checked in Firefox, Safari and on Windows. Next is the drawing toolbar (stage 2), built once for the desktop app and the page, then up to 16 charts, replay and layouts (3), and alerts, the tester, the screener and the other panels (4). The web version described above stays at `/` until the new one does everything it does. The design is in `docs/superpowers/specs/2026-12-07-parity-design.md` and `2026-12-06-native-desktop-design.md`. Where the data for stage 4 and later comes from, which free keys add what, and how keys get a settings screen instead of `data/feeds.json` is in `docs/superpowers/specs/2026-12-09-data-sources-design.md`.

## Limits

- It runs on your computer. Close the laptop and alerts stop.
- No broker connection. Paper trading only, on purpose.
- Free data: crypto is strong, US stocks are daily-first, and non-US markets depend on Yahoo.
- Older bars before a chart's load can't come from Kraken, BloFin, Nasdaq, Deriv or a Polygon key (its free plan's 5 requests a minute would run out after a few pages); a symbol served only by those has just the bars one load brings, up to 50,000.
- No social feed, no mobile app, no cloud sync.
- The page at `/app` has the desktop app's limits and a few of its own: a screen reader sees nothing, text can't be selected, it isn't made for phones, Chinese, Japanese and Korean text shows as boxes, and a seventh tab of TradeCraft doesn't load while six are open. It was tried in Chrome on a Mac only. See [What it can't do yet](#what-it-cant-do-yet).
- The desktop app (preview) is missing what today's browser version has: drawing tools, more than one chart per window (and so sync, compare and bar replay), alerts, the strategy tester, the screener, heatmap, news, financials, calendars and paper trading. Its symbol search has no spread calculator, and its Settings dialog has three sections: Symbol, Status line and Canvas.

## Licence and credits

TradeCraft is licensed under either of [MIT](LICENSE-MIT) or [Apache-2.0](LICENSE-APACHE), at your option. It is a Go port of [Quant Terminal](https://part-timequant.com/) by Lewis Jackson, which is MIT-licensed; that copyright notice is kept in `LICENSE-MIT`, and `quant-terminal/` itself stays under its own MIT licence. Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in TradeCraft by you, as defined in the Apache-2.0 license, shall be dual licensed as above, without any additional terms or conditions. The chart engine is TradingView's open-source [Lightweight Charts](https://github.com/tradingview/lightweight-charts) (Apache 2.0), and the chart keeps TradingView's attribution logo as its licence asks. TradeCraft isn't affiliated with or endorsed by TradingView, Inc. or Part-Time Quant. See `NOTICE`.

The licences of everything else the programs link or carry, the Go modules, Go itself, the Inter typeface, Lightweight Charts and Quant Terminal, are in [`internal/notices/THIRD_PARTY_NOTICES.txt`](internal/notices/THIRD_PARTY_NOTICES.txt): an index of each module, its version and its licence as an SPDX expression, then every licence, NOTICE and patent grant file in full. The programs embed it, a running TradeCraft serves it at `/licenses` (to any browser, paired or not, on a name the server answers to), every release package will carry it, and from stage 5's second pull request the About dialog shows it. It is generated, never edited: after a dependency changes, run `go run ./build/notices` and commit the file. CI runs `go run ./build/notices -check` and fails when the file is out of date, when a licence can't be named, or when one isn't on the allowed list (MIT, BSD-2-Clause, BSD-3-Clause, ISC, Apache-2.0, Unlicense, MPL-2.0, OFL-1.1, CC0-1.0, SMLNJ, Unicode-3.0 and HPND-sell-variant). The generator names a licence file from its `SPDX-License-Identifier` line, else from the licence text it holds; one it can't name gets its expression, the hash of the text that was read and the reason in `build/notices/overrides.txt`, one line per file, reviewed like code; a line there can also add a licence file the walk from the linked packages doesn't reach, or the notice in a source file's header comment, as for Gio's Wayland glue. When that text changes, the line no longer holds and CI fails until someone reads it again. Licences that sit beside the code they cover, such as goja's ported number formatting or the HarfBuzz port in go-text, come with the packages that use them.

Nothing here is financial advice.

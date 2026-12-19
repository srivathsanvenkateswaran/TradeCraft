# Stage 4: the owner's checks

Stage 4 is done once these lists are ticked by hand. Tick a row with `[x]`, and write what went wrong under a row that
failed; each failure is fixed in the file it belongs to. The automated tests and measurements behind them are named in
`docs/superpowers/plans/2026-12-09-stage-4-pr16-web-and-checks.md` and in `docs/web-perf.md` and `docs/desktop-perf.md`
("Stage 4").

Use a data folder made for these checks, not your own: start the desktop app with `-home <a new folder>`, and the
browsers on the server that app serves. Keys are the exception: Settings › Data asks for real keys, and the rows
that need one name only "a key you have". A provider you have no key for is checked by its own tests against a fake
server (stage 4's PR 2) and is skipped here.

## The desktop app

Check each row on macOS and on Windows. Where a row says "macOS only" or "Windows only", check it there.

| | macOS | Windows |
| --- | --- | --- |
| **Alerts** | | |
| An alert made from each entry point fires: the header's Alert button, `⌥A` (Alt+A), the chart's right-click menu, the crosshair's `+`, a drawing's menu and its toolbar's bell, an indicator's and a compare symbol's More on the legend, the watchlist's list menu | [ ] | [ ] |
| A fire with the window open shows one toast in the shown tab of each window, plays one sound and shows one system notification, however many windows and tabs are open | [ ] | [ ] |
| A fire with every window closed (the app still in the Dock) plays one sound and shows one notification. macOS only | [ ] | |
| Closing the last window quits the app. Start it again: an alert whose crossing happened while it was closed fires once, on the bar it happened on, and its log says so. Windows only | | [ ] |
| Quit the app hard (Activity Monitor › Force Quit, or Task Manager › End task) right after a fire. Start it again: that alert doesn't fire a second time, and a webhook it had to send is in the log as not sent | [ ] | [ ] |
| Two charts of one symbol, in two tabs or two windows: an alert's line is on both, and dragging it on one moves it on the other | [ ] | [ ] |
| **Paper trading** | | |
| A limit order, placed from the Trade button's ticket, fills while every window is closed (macOS), or after the app quit with the server (`tradecraft`) running on the same data folder (Windows), and the fill is in the history at the next start | [ ] | [ ] |
| `⌥⇧B` and `⌥⇧S` (Alt+Shift+B, Alt+Shift+S) place limit orders at the last price; `⇧T` opens the ticket | [ ] | [ ] |
| Two tabs on two layouts: one in bar replay with a practice trade in Replay Trading, the other live with its orders' lines on the chart. Switching between them keeps each account to its tab | [ ] | [ ] |
| **Strategies** | | |
| A strategy from the Indicators dialog's Strategies runs on the chart; the Strategy Tester shows its overview (the chart, the four cards, All metrics, Performance analysis and Trades analysis), the list of trades with each trade's orders, and Quant checks; Export as CSV saves a file that opens in a spreadsheet | [ ] | [ ] |
| **Pages and panels** | | |
| Each page in a tab of its own: the stock screener, the ETF screener, the crypto pairs screener, the stock and crypto heatmaps, News Flow and a symbol's financials. Quit and start again: the tabs come back as they were | [ ] | [ ] |
| The rail's Screeners and Calendars open over the right half of the window; Split puts them beside the chart; Collapse and Close do what they say | [ ] | [ ] |
| The object tree hides a drawing (its eye), and the drawing is hidden on the chart; `⌥D` (Alt+D) opens the data window | [ ] | [ ] |
| The indicator editor saves an indicator with `⌘S` (Ctrl+S) and finds with `⌘F` (Ctrl+F); the indicator is in the Indicators dialog after | [ ] | [ ] |
| A snapshot: `⌥⌘S` (Ctrl+Alt+S) saves the chart's image, `⇧⌘S` (Ctrl+Shift+S) copies it, and the copy pastes into another program | [ ] | [ ] |
| **Data** | | |
| Settings › Data with a real free key you have, of each kind you have: Save tests it, the row says it works, and what it adds shows (its news, its calendar rows, its symbols in search). Remove takes it away | [ ] | [ ] |
| SEC EDGAR's contact (no key): set it, and a US stock's financials page fills | [ ] | [ ] |
| A delayed symbol (a CME future such as `NQ`, without a key) says "10 min delayed" in its legend, with the source and the reason in its tooltip, and the watchlist has its **D** | [ ] | [ ] |
| ADJ at the bottom right adjusts a dividend stock's older bars, and switching it off puts them back | [ ] | [ ] |

## The page at `/app`

Check each row in Chrome, Firefox and Safari: first from the host (the browser on the machine TradeCraft runs on, at
`http://localhost:3777/app`), and then from a paired machine. "Host only" rows are for the host's page.

To pair a second computer on the same network: stop TradeCraft, start it again with `HOST=0.0.0.0 ./start.sh` in the
checkout, and find the host's address on the network (on a Mac: System Settings › Wi-Fi › Details › IP address).
On the other computer open `http://<that address>:3777/app` and type the code that Settings › Network shows on the
host. Afterwards start it with plain `./start.sh` again, so it only listens on the host.

To block notifications for the page, for the row that asks for it: in Chrome, the icon left of the address › Site
settings › Notifications › Block; in Firefox, the icon left of the address › Permissions › Send notifications › Block;
in Safari, Settings › Websites › Notifications › the site › Deny. Set it back to Ask afterwards.

| | Chrome | Firefox | Safari |
| --- | --- | --- | --- |
| **Alerts and notifications** | | | |
| An alert from `⌥A` (Alt+A) and from the header's button fires with a toast in the page | [ ] | [ ] | [ ] |
| With the desktop app open on the host: the host's page stays quiet (the app notifies), and a paired machine's page plays the sound and shows the browser's notification after asking once | [ ] | [ ] | [ ] |
| With the browser's notifications blocked for the site: the page says once how to allow them, and asks nothing again; the toasts still show | [ ] | [ ] | [ ] |
| Before any click on the page, a fire's sound waits, the page says so once, and the sound plays at the first click | [ ] | [ ] | [ ] |
| **Paper trading and strategies** | | | |
| An order placed in the page, and the tab closed: the order fills on the server, and the fill is in the Trading panel when the page is opened again | [ ] | [ ] | [ ] |
| `⌥⇧B`, `⌥⇧S` and `⇧T` are the page's, not the browser's | [ ] | [ ] | [ ] |
| A strategy added to the chart, and its tester read | [ ] | [ ] | [ ] |
| **Addresses** | | | |
| Each address opens its page, also typed in a new tab and reloaded: `/app/screener/`, `/app/heatmap/stock/`, `/app/news-flow/`, `/app/symbols/NASDAQ-AAPL/financials-overview/` | [ ] | [ ] | [ ] |
| On the screener, set a filter and click a row: the chart shows that symbol. Back returns to the screener with the filter still set; Forward goes to the chart again | [ ] | [ ] | [ ] |
| An address no page has, such as `/app/foo/`, shows a Not found page, not a blank one or the loader | [ ] | [ ] | [ ] |
| **Panels and keys** | | | |
| The Calendars panel, the object tree and the data window (`⌥D`, Alt+D), which the browser's address bar doesn't take on Windows | [ ] | [ ] | [ ] |
| The indicator editor: `⌘S` (Ctrl+S) saves the file and the browser's Save page dialog doesn't open; `⌘F` (Ctrl+F) finds in the editor and the browser's find bar doesn't open. Host only | [ ] | [ ] | [ ] |
| A snapshot downloads with `⌥⌘S` (Ctrl+Alt+S) and copies with `⇧⌘S` (Ctrl+Shift+S) | [ ] | [ ] | [ ] |
| `⌘T`, `⌘W`, `⌘N`, `⌘L` and `⌘F` over the chart stay the browser's | [ ] | [ ] | [ ] |
| **Settings › Data** | | | |
| On the host: a key you have can be typed, saved and tested | [ ] | [ ] | [ ] |
| On a paired machine: the rows show which keys are set, masked, with no field to type in and no Save, Test or Remove | [ ] | [ ] | [ ] |

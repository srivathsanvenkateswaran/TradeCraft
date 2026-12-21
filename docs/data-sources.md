# Data sources

Where TradeCraft's bars come from is in `internal/providers` (its package comment lists the chains, the
registry below builds them) and the README's data sources section. This file keeps what was checked against
the sources themselves.

## The registry

Every source is a declared provider (`providers.Register`, one `declare_<source>.go` file per source or
group). A declaration names what the source serves (an asset class and a kind of data: bars, quotes, the
screener, the catalogue, the calendar, news), how current its answers are, its limits, its terms, whether it
may serve a chart on screen (`Interactive`) and its rank. `providers.ChainFor` is the providers serving a class
and kind, keyless ones and those whose key is set, in rank order; a capability can carry its own rank, and a
bars capability can be for intraday or daily timeframes only (Nasdaq's daily bars go before Yahoo's, its
intraday bars after). A chart's chain is that list, each provider adding its links for the symbol: Binance
has none for a Coinbase symbol, Coinbase a stand-in BTC-USD for Binance's BTCUSDT. The quotes' batch calls,
the screeners and symbol search ask their chains the same way. `TestChainsAreTodays` pins every chain to the
order the hand-written one had.

| Provider | Serves | Freshness | Limit kept (published) |
|---|---|---|---|
| Binance | crypto bars, quotes, screener; PAXG for gold, from api.binance.com, then its market-data mirror | live | 5,000 request weight a minute (6,000), shared by the two hosts |
| Binance.US | the last host the Binance link asks; a separate exchange, so no chain of its own | live | 1,200 request weight a minute, its own |
| Binance futures | perpetual bars | live | 2,000 weight a minute (2,400) |
| Bybit | perpetual bars; a stand-in for Binance's | live | 500 per 5 s (600) |
| BloFin | perpetual bars | live | 10 a second (not checked) |
| Coinbase | crypto bars; stand-in -USD pairs, PAXG-USD | live | 8 a second (10, bursts to 15) |
| Kraken | crypto bars, the screener when Binance is blocked; stand-in USD pairs and forex after Deriv and Yahoo | live | 10 per 10 s (no public number) |
| Yahoo | US, Indian and world stocks, indices, forex, metals (gold futures stand in), CME futures | unknown delay until stage 4's measurements; CME futures delayed 10 minutes | 120 a minute (undocumented); a 429 rests it 10 minutes, or longer when its `Retry-After` says so |
| Nasdaq | US bars, batch quotes, screener, lookup | unknown delay until measured | 120 a minute (undocumented) |
| Deriv | synthetic indices and Deriv's markets; forex bars of 29 pairs, before Yahoo | live | not limited yet: it dials its own socket, which the limiter doesn't see; the 5 a second declared is for when the hub holds the socket. Deriv's own limit for `ticks_history` with a start or end more than 60 days old ("ticks_history_expensive") is 30 a minute ([developers.deriv.com/docs/limits](https://developers.deriv.com/docs/limits)) |
| Alpaca (key) | US bars | live from IEX only (volume undercounted), live on `"feed": "sip"` | 200 a minute: 50 at once and 150 a minute after that |
| Massive (key) | US bars; CME futures on a futures plan | end of day on `"plan": "stocks-basic"`, where it fills the background only; unknown on a key without a plan, which charts use as before | 5 a minute on the free plan: 2 at once and 3 a minute |
| OANDA (key) | forex, metals, your account's instruments | OANDA's own prices, not exchange data | 100 a second: 30 at once and 70 a second; the stream's 2 new connections a second come with the stream |
| Finnhub (key) | US quotes, company and market news, the earnings and IPO calendars, basic and reported financials, the company profile, US holidays; the panels ask them (below) | live | 60 a minute and 30 a second: 20 and 15 at once, 40 and 15 after that. Its candles, economic calendar, dividends and splits are for paying users and never asked |
| Tiingo (key) | US daily bars with dividends and splits, in the background only | end of day | 50 an hour (10 at once and 40 after that), 1,000 a day, 500 distinct symbols and 1,000,000,000 bytes a month. Bars are always asked for up to today and cut here, so that a split after the window adjusts them |
| FRED (key) | economic series as `FRED:` symbols, search, release dates with the figure published that day | as published | 120 a minute: 30 at once and 90 a minute |
| SEC EDGAR (a contact) | US companies' filed figures | as filed | 10 a second: 5 at once and 5 a second |
| FMP (key) | US statements | end of day | 250 a day, 500 MB a month |
| Upstox (key, daily login) | NSE and BSE bars, quotes, instruments | live | 40 a second, 450 a minute and 1,800 per half hour, with bursts that keep any window at the published 50, 500 and 2,000 |
| Angel One (key, daily login) | the same, after Upstox | live | 2 a second, 150 a minute, 4,500 an hour, with bursts up to 3, 180 and 5,000 (from forum posts, not confirmed) |
| CoinGecko, Forex Factory, the news feeds | coin details, the economic calendar, headlines | minutes | 10 a minute, or with a Demo key 100 a minute (30 at once and 70 after that) and 10,000 a month, after which it is asked without the key; 2 per 5 minutes; the news feeds' 30 a minute isn't kept yet, as `internal/marketinfo` fetches them outside `httpx.Do` |
| CSV imports | your files | none said | not limited: read from disk |

Every chart carries a `freshness` beside `provider` and `notes`: its kind (`live`, `live-partial`, `delayed`
with `delayMin`, `eod`, `indicative`, `not-exchange`, `unknown-delay`, `stand-in`), the venue, the provider's
name, our reason and the provider whose key would make it better (`fix`). A stand-in says which instrument
serves (`"Coinbase's BTC-USD stands in for BTCUSDT"`); a spread takes the worse of its two sides. A chart
without one (an imported file, the offline fixture) has no `freshness` field, so an older page reads the same
body as before.

## Limits, priorities and rests

Every request `httpx.Do` sends to a declared host, and every request to a key provider, waits on that
provider's token buckets (`providers.Limiter`), one per limit in the table above. Deriv's socket, the news
feeds and CSV files aren't limited (see the table). When a source is short, requests go in this order: a
chart on screen, the desktop app's live polls, watchlist quotes, the alert checker, the screener and
heatmap, then backfill, which never waits: it is turned away (`ErrBusy`) rather than take a source's last
request or the last tenth of a daily or monthly budget. A request the cache shares between callers (a
watchlist's quote and a chart asking for the same bars) waits at the most urgent of their priorities. The
page in the browser polls through `/api/candles`, which counts as a chart. Binance's buckets count request
weight (futures klines by the bars asked), corrected from its `X-MBX-USED-WEIGHT-1M` header.

A source that asks to wait rests: a 429 with `Retry-After` for the time given, Binance's 418 for its
`Retry-After` (two minutes when it doesn't say), Yahoo's 429 ten minutes or its longer `Retry-After`, a key
provider's 401 or 429 a minute or its longer `Retry-After`. Binance rests by host: a refusal from api.binance.com
rests that host, and its market-data mirror and Binance.US go on serving. A resting source isn't asked; the
chain's next source serves, and `/api/health` lists the source under `providers` with `resting` (the time it
comes back) and `restingWhy`, and Binance's resting hosts under `restingHosts`, each with its `host`, `until` and
`why`.

Daily and monthly counts are kept in `data/usage.json`, written at most once a second by the process that
holds the data folder's lock and at its stop; a request that ends after the stop counts in memory only. Each
write goes to a temporary file of its own, synced, then renamed over the old one; the server removes those that
a crash left behind when it starts. A budget (a limit marked `Budget`, none of today's sources has
one) refuses a request over it with the time it counts again; a provider that reports its own count
(`X-RateLimit-Limit` and `X-RateLimit-Remaining`) raises ours to it. A `usage.json` that can't be read is
kept as `usage.json.bad-<time>` and counting starts again.

## Keys and daily logins

The providers read a key through `providers.KeySource`, which the app sets to its key store (`internal/keys`) with `providers.SetKeys`, and `data/feeds.json` after it. The README's "Where keys are kept" says where that is. `secrets.json` is there with a credential store too: it lists which fields the store has, so a folder that never had a key asks the store nothing.

A request with a key (`keyask.go`) goes over HTTPS to a host its provider has declared, or not at all: that is checked in one place, which the pages a provider names itself (Massive's `next_url`) pass too. It follows no redirect, because Go's client would carry a header such as `X-Finnhub-Token`, or a URL in the Referer, to the other host. A host that can't be reached isn't asked again for a minute. What a request says of a failure is TradeCraft's own words: a provider's message may repeat the key. FRED takes the key in the URL, which is redacted before it reaches a log, an error or a cache key; the others take it in a header.

A limit of a key provider is kept as a burst and a rate that add up to the published number, so no window of that length has more.

Upstox's access token ends at 03:30 India time whenever it was given, and Angel One's session is taken to last until midnight (not confirmed; a refusal ends it sooner). The token is stored beside the key with its end. Once it is over the provider leaves the chain, Yahoo serves, and the chart has a note and `fix: "upstox"`. A login on Upstox's page brings a `state` back that TradeCraft made for it, so an address from anywhere else is refused, and works once.

Upstox's, Angel One's, OANDA's and Alpaca's instrument lists are fetched at most once a day into `data/cache/ref/<id>.json` by the process that holds the data folder's lock, and searched after the other sources. The fetch has five minutes of its own, whatever asked for it, and the old list serves meanwhile. Without one, a chart waits up to 4 seconds and then says that the list is still loading, which isn't the same as a symbol that the source doesn't have. Removing a key deletes the list.

What the new sources answer is written from their documentation: no key was at hand, so no request was made to them.

## History before the loaded bars

Replay and compare ask for bars that opened before a time: `providers.CandlesBefore`, `GET /api/candles?end=`
on the server, and `Data.CandlesBefore` in the desktop app and the page. A symbol is asked in the same order
as a chart load, leaving out the sources that can't take an end time. When none of its sources can, the
answer is "this data source can't give older bars" (`ErrNoHistory`, a 422 with `"noHistory": true` from the
server), and replay and compare work within the bars one load brings (up to 50,000).

Checked on 9 December 2026 with one request to each keyless source; the key providers' rows are from their
documentation, as no key was at hand.

| Source | End time sent as | How far back | Per request | Checked |
|---|---|---|---|---|
| Binance spot | `endTime`, ms, end·1000 − 1 (Binance's `endTime` includes a bar that opens at it) | each pair's listing: BTCUSDT from 17 Aug 2017, on every interval down to 1s | 1,000 bars | live: the first BTCUSDT bar, and a bar opening at `endTime` comes back |
| Binance USD-M futures | `endTime`, as spot | listing: BTCUSDT perpetual from 8 Sep 2019 | 1,500 bars upstream; TradeCraft asks 1,000 a page, as for spot | live |
| Bybit linear perpetuals | `end`, ms, end·1000 − 1 (inclusive, as Binance's) | listing: BTCUSDT from 25 Mar 2020 | 1,000 bars | live; an end before the listing is an empty list |
| Coinbase | `end` and `start` 300 bars before it, ISO times; both inclusive, so a bar at the end is dropped | listing: BTC-USD from 20 Jul 2015, 1m to 1D | 300 bars; at most 1,500 bars a call | live. Periods without a trade have no candle: a window without any within the day is looked past, up to three in a row |
| Yahoo | `period1` and `period2` (end), seconds | 1D, 1W, 1M: back to the first trade. 1h: 730 days. 2m to 30m: 60 days. 1m: 30 days | one window as long as the bars asked for take; 1m at most 8 days a request, so TradeCraft asks a week at a time, week after week, until it has them or reaches the 30 days | live: Yahoo answers "The requested range must be within the last 30 days" (60, 730) past each depth, "Only 8 days worth of 1m granularity data" past 8 days, and a 400 "Data doesn't exist" for a window before the first trade (taken as the start of the history). An end past the depth isn't asked for, and a window that reaches it has run out: both are what there is, with `reached` |
| Alpaca (the user's key) | `end`, RFC 3339, a second before the end | US stocks and ETFs from 2016, every interval | 10,000 bars | documentation |
| OANDA (the user's token) | `to`, RFC 3339, a second before the end | forex and CFDs from 2005 | 5,000 bars | documentation |
| Deriv (forex pairs) | `end`, seconds, a second before the end; bars at or after it dropped | a year at every interval (frxEURUSD from 22 Dec 2025 on 21 Dec 2026); an end before that is answered with the newest bars, so TradeCraft doesn't ask: a chart on New York's sessions (daily, weekly, monthly, 2h, 4h and the other whole hours from 17:00) ends there, and a 1m to 1h chart goes on from Yahoo | min(count, 2,000) × the interval of wall-clock time back from the end: 1,389 hourly bars (83 days) for a count of 2,000 or 5,000, since the weekends are in it. A window that starts on a Saturday or Sunday is moved back to Friday from 5m up, not at 1m. 25 Dec and 1 Jan are closed, so a page can be empty inside the year: up to 4 days without bars are stepped over, and only a page that reaches the year's start ends the history | live, 21 Dec 2026 |
| Upstox (the user's login) | the last day asked for, and the bars after the end dropped | daily from January 2000, minutes and hours from January 2022 | 27 days of 1m to 15m bars, 88 days of 30m and 1h (Upstox allows a month and a quarter, and the shortest of each are 28 and 90 days), ten years of 1D | documentation |
| Angel One (the user's login) | `todate` | not documented: it has run out after two empty windows | 30 days of 1m up to 1,900 of 1D | its own Python client |
| FRED (the user's key) | not asked: a series comes whole | each series' first figure | the whole series | documentation |
| CSV imports | | every bar in the file: they are sliced at the end | | |
| Polygon (Massive, the user's key) | not asked | | | The free plan allows 5 requests a minute, which a few pages of replay use up; the data design keeps Massive out of interactive loads |
| Kraken, BloFin, Nasdaq, Deriv's synthetic indices, a Polygon future's front contract | not asked | what one load brings | | Kraken sends its last 720 bars; the others page differently or not at all |

Forex pairs come from Deriv before Yahoo (`declare_deriv.go`), because Yahoo's forex is wrong, measured against tradingview.com's FX: feed on 21 Dec 2026. Yahoo's daily bars close where they open on every pair (EURUSD, GBPUSD, USDJPY, AUDUSD, USDCHF, USDCAD, NZDUSD, EURGBP, EURJPY) and in every year back to 2016: EURUSD=X has a median of 0.0001 between a day's open and close, tradingview.com 0.0025, and Yahoo's highs and lows aren't the day's either. Its prices within the day are a four-decimal quote of the other way round, turned over: EURUSD=X moves in steps of about 0.000114, GBPUSD=X 0.000016, AUDUSD=X 0.000042, NZDUSD=X 0.000029, and its 15-minute EURUSD bars were 3 to 5 pips from tradingview.com's. Deriv's 15-minute EURUSD bars were within 0.00003 of tradingview.com's. tradingview.com's forex day runs from 17:00 New York time to 17:00, dated by the day it ends on (Monday's bar opens at 22:00 UTC on Sunday, 21:00 in the summer), and its 2h and 4h bars count from that 17:00; Deriv's own daily bars are UTC days. So a pair's daily, weekly, monthly and whole-hour bars from 2h are made from Deriv's hourly bars on New York's days (`fxsession.go`). Over 259 days EURUSD's were within a pip of tradingview.com's at the median on open, high, low and close; Monday's open is about 6 pips off at the median and Friday's close a few, because Deriv trades from 00:00 UTC on Monday to 20:55 UTC on Friday and tradingview.com's forex from 22:00 on Sunday to 22:00 on Friday. A year of hours is five or six of Deriv's pages, and Deriv refuses a run of them ("You have reached the rate limit for ticks_history_expensive"), so each pair's year of hours is kept six hours: a reload asks only the hours since the last kept one, and a page of older days is made from what's kept without asking. A load whose window starts more than 60 days back (an open weekly chart's poll, 10 weeks of hours) is in the expensive bucket whatever its length, so once the kept year has run out it asks the whole year again and keeps it, rather than an expensive request every minute. Deriv counts those a minute at a time: a request asked every 3 seconds beside a run of 23 pairs was refused for up to 35 seconds, and answered again from the same second of each minute. A chart's load that Deriv refuses is asked again after 2, 4, 8, 16 and 30 seconds, a minute in all, before it goes on to Yahoo with a note; the minute is one budget for the whole load, however many pages it asks. Quotes, polls, the paper account's rates and the alert checker don't wait: a refusal sends them on at once, so the watchlist isn't held; with that, a run of 12 pairs on 8 intervals each beside that probe loaded every chart from Deriv. Deriv keeps a year of history. A daily, weekly or monthly chart ends at its start rather than go on with Yahoo's wrong days, and so do 2h, 4h and the other whole hours of New York's sessions, whose Yahoo bars are on UTC's hours (an OANDA token goes back further); older 1m to 1h bars still come from Yahoo, and Deriv isn't asked for a page before its year. When a source before the last fails on an older page (OANDA, then Deriv), the page is a 502 that is asked again later, not an empty page that says the first bar was reached: the failed source's history goes further back. CADJPY, CHFJPY, CADCHF and NZDCHF aren't in Deriv's `active_symbols` but `ticks_history` answers them, and their 15m and 1h bars were within a pip of tradingview.com's at the median on 21 Dec 2026; NZDCAD is "Invalid symbol" and comes from Yahoo. Where Yahoo serves a pair's days, weeks or months (NZDCAD, or a pair while Deriv refuses), the chart has a note that Yahoo's forex days aren't the day's real prices. Deriv's week opens at 00:00 UTC on Monday, two hours after the market's Sunday opening, so a weekly chart has a note that its opens can differ from TradingView's by a few pips. Stooq's daily files are behind a browser check and FXCM's public candle files stop in 2021, so no keyless source has a longer correct history yet; an OANDA token has it from 2005.

Yahoo stamps its daily, weekly and monthly bars at local midnight for futures, forex and every symbol's weekly and monthly bars, and at the open for stocks, with `gmtoffset` being the exchange's offset on the day of the request. Checked on 15 Dec 2026 for NQ=F, EURUSD=X, AAPL, VOD.L, BHP.AX, 7203.T, RELIANCE.NS, SAP.DE and ^GSPC: a bar of the other half of the year was a day early with that offset, so TradeCraft dates each bar by the offset of its own day in `exchangeTimezoneName` (a zone Go or Node doesn't know keeps `gmtoffset`). Its weekly and monthly answers end with the period's bar, which has the trades up to the day before, and a second bar stamped with the time of the last trade (`regularMarketTime`), which has that day's: AAPL, NQ=F, EURUSD=X and RELIANCE.NS on 15 Dec 2026, where the monthly bar of AAPL stopped at Friday 11 Dec and left Monday out. TradeCraft joins the two into one bar at the period's stamp (the period bar's open, the highest high, the lowest low, the last trade's close, the volumes added); a last trade alone in its period takes the Monday's or the first of the month's stamp, and a futures week that opens on Sunday evening is the week of the Monday after. Daily bars come one to a day and are not joined.

After the close Yahoo ends a chart of bars within the day with a row stamped at the regular session's end that is the closing price as its open, high, low and close, with no volume (AAPL on 16 Dec 2026: 5-minute bars to 15:55 New York, then 16:00 with 327.68 four times and 0). TradeCraft makes it the close of the bar before it, and that bar's high or low when it is outside them: on the hour's grid it used to take the last hour's place, and on five minutes it was a bar after the session. A chart with extended trading hours goes on after the close and is left as it comes. When the session's last bar had no trade (an illiquid symbol, with no row or a row without a price for it), the closing price is that bar instead, so the bar before keeps its own close. The row is found by its time of day in the exchange's zone, each date at its own offset, so a row of the other half of the year is neither folded nor missed across a change of the clocks. Forex and crypto, whose regular period Yahoo names as nearly a whole day (00:00 to 23:59, as remembered; no recorded answer for them is in the repository), have no closing row: their last row is the forming bar, which is flat and has no volume in its first seconds. Futures' 23-hour session keeps the check.

While the market is open the same kind of row ends the chart: the last price as open, high, low and close, with no volume, stamped with the last trade's time, after the forming bar's own row (AAPL on 16 Dec 2026 at 15:17 UTC: the hour's bar of 14:30 came out as 325.55 four times with no volume, while that hour had opened at 326.575 and gone to 327.315 and 323.20 on 8 million shares). On the bars' grid it took the forming bar's place, on every interval within the day, and on a daily chart the day's bar (the row is on the same date). TradeCraft makes it that bar's close, and its high or low when it is outside them; in a bar's first seconds, when no other row has come for the bar, it is the bar. A last row with volume is the forming bar itself and stays.

Yahoo answers `interval=1wk` with `range=max` with a bar a month, not a week (16 Dec 2026, for ^NSEI, RELIANCE.NS, EURUSD=X and ES=F: bars of 1 Jun, 1 Jul, 1 Aug, 232 of them for ^NSEI's 19 years). Asked with `period1` and `period2` the same symbols come seven days apart, 1,005 bars for ^NSEI, with tradingview.com's weeks. A weekly chart is therefore asked with a window from 1900 to an hour from now; daily and monthly charts keep `range`.

Yahoo's volume of India's indices (^NSEI, ^NSEBANK, ^BSESN) is in thousands of shares: 267900 for ^NSEI's 15 Dec 2026 where tradingview.com has 267.88 M, on each day of 2 to 15 Dec and on the weeks and months. TradeCraft multiplies it by 1,000 on the way out; the bar store keeps Yahoo's own number. Bars within the day have no volume for these indices on Yahoo. Indian stocks' volume is in shares.

Nasdaq's history table gets a day's row after the close. Until then a US stock's daily chart ends with a bar made from Nasdaq's chart of the day, which is one price a minute: its first, highest and lowest prices aren't the day's open, high and low (AAPL on 16 Dec 2026 at 15:15 UTC: 325.0852, 327.06, 323.48, where tradingview.com and Yahoo's day had 326.58, 327.31, 323.20). That bar now takes its open from Yahoo's daily bar of the day (`interval=1d&range=5d`, once a minute a symbol), its high and low are the higher and lower of Yahoo's and the minutes' (the minutes are regular-session trades, and Yahoo's day may be a minute or two older than they are), and it keeps Nasdaq's last price and volume. Yahoo is asked with its form of the ticker, a hyphen for a class share's dot or slash (BRK-B for BRK.B), as Tiingo and FMP are; the Yahoo link of a US stock's chart and its dividends use the same form. The request never holds a chart up for long: it waits 2 seconds at most, a failure or a silence is kept a minute like an answer, and alerts, the screener and background loads don't ask it, nor does anything while Yahoo rests. Without it the bar is the minutes' alone, which costs its open (the first minute's price, not the opening trade) and can cost a little of its high and low (the highest and lowest minute prices, not the day's extremes between them). During the day Yahoo's open can still differ from tradingview.com's free feed, which is Cboe One's (MSFT on 16 Dec: 422.92 against 423.40).

Older bars come only from the symbol's own sources, never from a stand-in for another instrument, whose
prices and volume differ: with Binance down, a Binance chart's older page is an error, not Coinbase's
BTC-USD. A symbol whose sources are all stand-ins keeps the first, which serves its charts: spot gold and
silver from Yahoo's futures (without an OANDA token), a CME future from Yahoo's continuous series, about 10
minutes delayed. Each page says its source (`series.Chart.Provider`), so a caller can refuse one that differs
from its chart's. A spread asks both symbols with the same end and keeps the times both have.

An end of 0 or after now is now. An end inside a gap (a weekend for a stock) gives the bars before the gap.
An end before a symbol's first bar is an empty answer that says it reached the first bar
(`series.Chart.Reached`), never an error, from every source: an empty answer from the symbol's last own
source, Coinbase after more empty windows than a quiet spell has, Yahoo's "Data doesn't exist". So is a page
that ran out before the number asked for. A source with another of the symbol's own sources after it doesn't
end the history: Alpaca has nothing before 2016 (and isn't asked for it), so with an Alpaca key a US stock's
older pages go on from Yahoo, as do those of a ticker Alpaca doesn't carry; a forex pair goes on from Yahoo
before OANDA's 2005. Those pages say `provider: "Yahoo"`. An `OANDA:` symbol, which has no other source,
stops at 2005.

These pages aren't kept in the in-memory cache: callers that ask for the same page at the same time share
one fetch, so a replay doesn't push the charts' loads out of the cache. The bar store keeps them on disk.

### Nasdaq's ten years and the days before them

Nasdaq's history table answers from ten years before today, whatever `fromdate` asks for (17 Dec 2026: AAPL's rows from 19 Dec 2016, 2,512 of them; a `fromdate` of 10 Dec 2016 to 10 Jan 2017 had none). tradingview.com's AAPL 1D goes back to 12 Dec 1980. A US stock's daily, weekly or monthly chart from Nasdaq that asks for more bars than those make gets the days before Nasdaq's first from Yahoo's chart API (`nasdaq_older.go`): a window before the fifth of Nasdaq's days, as long as the bars wanted take, so that Nasdaq's first five days are in Yahoo's answer too. Those are compared with Nasdaq's: both sources are split-adjusted and not adjusted for dividends, and on 17 Dec 2026 AAPL's 19 to 23 Dec 2016 had the same open, high, low and close at both (volumes differ by under 0.1 %: 111,027,040 at Nasdaq, 111,117,600 at Yahoo, 111,117,692 on tradingview.com). At least one day has to be in both, and none more than half a percent apart. Kept days that differ are checked against Yahoo asked afresh, past the store: when those join, a split came since the days were kept, and Yahoo's daily bars of the symbol are forgotten (that interval only) to be kept again. When the fresh days differ too, or Yahoo says it hasn't them (a 404, "No data found", or a 400 that says there is no data), the chart is Nasdaq's ten years with `limited: true` and a note, the kept days stay, and the symbol isn't asked again for six hours. The days join without a repeat or a gap, Nasdaq's from its first, Yahoo's before it, and a weekly or monthly chart is built from the joined days, so the week of the join is whole. Today's bar is Nasdaq's, as before.

Yahoo's days go through the bar store under `yahoo`, so a symbol's are asked for once and read from the disk after that. They aren't kept in the request cache: callers that ask at once share one fetch. A fresh answer with no day before Nasdaq's first has nothing to join, and isn't limited; when Yahoo's window reached the first trade, the chart says it has the first bar. When Yahoo fails otherwise (a 401, 403 or 429 refuses the whole service, not the symbol) or rests, the chart is Nasdaq's ten years with `short: true` and a note, and isn't kept in the request cache. The window and the page ask for the history again a minute later, then after 2, 4, 8 minutes and so on up to an hour while it stays short, without unmarking a range tab (but All, whose view no longer has all of the bars). A new symbol or interval starts the waits again. ADJ's ratios worked out from short days make the chart short too, and are kept a minute, so that the pages of a replay or a compare meanwhile don't ask for the days again. A strategy that ran on a short or limited chart says under its figures that it ran on less. A window of Yahoo's days that ends in the past keeps its last day when its answer's last trade (`regularMarketTime`) is on a later day, and a window whose end is within a day keeps that day when the day's bar came. A chart within the ten years asks nothing more, and the screener's and the fill's loads (`PriorityScreener` and later) keep to the ten years. In the desktop app and the page a daily, weekly or monthly chart loads more bars when it is scrolled back to its first bar (twice as many, at least 2,000 more, up to 50,000), and a strategy on one loads the whole history first. Charts within the day keep to what a load brings. ADJ works its ratios out from up to 50,000 of the symbol's days, so that the oldest bars of a long history (KO's and IBM's from 1962) are adjusted for every dividend after them.

AAPL on 17 Dec 2026: 11,596 bars against tradingview.com's 11,590, the same first day, and prices equal to TradingView's six decimals but for 9 closes from 1987 to 1997 under 0.41. Yahoo has seven days in 1981 to 1990 that TradingView hasn't, and TradingView has 27 Sep 1985 (measurements 49.3).

## The bar store

`internal/barstore` keeps closed bars in `data/cache/bars/<source>/<symbol>/<interval>/`, a file a month,
and daily bars a file a decade (the format is in `month.go`). `internal/providers/store.go` puts it behind
the chains: a link whose source is kept reads it first, and its source is asked only for what it lacks.

| Source | Kept as | Intervals | What its answer tells the store |
|---|---|---|---|
| Binance | `binance`, or `binance-us` for what Binance.US answered | 1s, 1m, 1h, 1D, and longer ones built from them (Binance's own 3m to 12h, 3D, 1W and 1M stay its own) | The newest bars before an end: older ones there unless the last page came short, which is where the symbol begins |
| Binance futures | `binance-futures` | as Binance, from 1m | as Binance |
| Bybit | `bybit` | 1m, 1h, 1D | as Binance |
| Coinbase | `coinbase` | 1m, 1h, 1D | Its windows hold all bars there are in them, from the first it sent on; it never says where a symbol begins |
| OANDA | `oanda` | 1m, 1h, 1D | The newest `count` before `to`; candles without `mid` stay unknown; fewer than `count` is the first bar, unless it is at OANDA's 2005 |
| Yahoo | `yahoo` | 1D only | `range=` has older days than it sent; a window has all its days. Rows without an open, close, high or low stay unknown. It begins at `firstTradeDate` |
| Binance Vision | `binance-vision` | 1m, 1h, 1D | Whole months that are over |
| Tiingo, Massive (background) | `tiingo`, `massive` | 1D | The fill's answers: Tiingo all days from its start, Massive two years |

Bars within the day from Yahoo aren't kept: Yahoo has them for 7 to 730 days, and a chart from the store
would reach further back than one without it. Kraken, BloFin, Nasdaq, Deriv, Alpaca, Polygon, Upstox and
Angel One aren't kept yet.

A chart from the store is the series its source would have sent: the store's bars cut to as many as the
source asks for (Binance's limit and one bar, OANDA's 5,000, Coinbase's windows until it has enough,
Yahoo's 20 years or its window) and built to the chart's interval by the same `finishTf`. The newest bars
are asked from five kept bars back; one of those that differs from the kept one by more than half a
percent (a split, also one applied a day late) deletes the symbol's bars at that source and asks for the
chart again. `TestTheStoreChangesNoChart` loads 22 symbols on 43 intervals, stand-ins, a resting Yahoo and a switch between Binance's hosts among them, with the
store and without, first and second loads and pages before a time, and compares them.

The fill (`barstore.Filler`) asks Tiingo and Massive, at backfill priority, for the holes in the last 30
years of the daily bars of the US stocks charted or backtested, a chart's first. A page of a Binance
symbol's history that the store can't answer asks Binance Vision for up to four monthly files that are
over, one at a time with a second between them; Binance's link reads those where it has none of its own.
Removing a key deletes `data/cache/bars/<id>`; what Windows wouldn't let go is deleted at the next start.

## Trading days in indicators

VWAP, TWAP, pivots, the previous day's high and low and session profiles begin anew with the exchange's trading
day, from `internal/sessions`, on the chart, in alerts, backtests, the CLI, MCP and custom indicators.
`internal/ta/days.go` decides which day a bar is in:

| Bars | Their day |
|---|---|
| Crypto, an imported file, a custom feed, an index without hours | UTC's |
| Stocks | The exchange's date. Pre-market bars are in the day they come before, post-market bars in the day they follow, also past midnight UTC |
| Futures, forex | From 17:00 the evening before, Chicago and New York time |
| Daily and longer bars | The date they have |
| A bar that opens with the market shut and runs past the next opening (NSE's 4h bar of 00:00 UTC) | The day that opens in it |
| A stock's bar at a time the tables say is shut (a special session they don't have) | The date on the exchange's clock |
| A future's or forex bar from after the week's last close | The last trade date |

Pivots are of regular-session prices. A day no table covers (`Unknown`) goes by the regular week. For a future
that leaves a difference on US holidays with a short session: TradingView joins that session with the next day's, and
TradeCraft begins a new day until CME's table is filled in.

A stock's daily, weekly or monthly value counts from the exchange's final price in its last session, and only when
every day in question is known; otherwise from midnight UTC. Where a closing auction follows continuous trading, that
is a few minutes after the close. VWAP and pivots keep the close itself.

| Exchange | Final price, local time | Half day | Where it was read |
|---|---|---|---|
| US | 16:00 | 13:00 | NYSE's hours page, Nasdaq's alert 2026-69 |
| NSE | 15:30; 15:35 from 2026-08-03; 15:40 from 2026-12-07 | | SEBI's circular of 2026-01-16; the last step from NSE's FAQ through a search index |
| BSE | as NSE | | The same circular; the last step is unconfirmed |
| London | 16:36 | 12:36, unconfirmed | The exchange's guide MIT201, with the length of the random end from a search index |
| Xetra | 17:36 | 14:06 | Deutsche Börse's trading parameters and notice; the minute for the random end is unconfirmed |
| Tokyo | 15:30 | | JPX's releases through a search index, unconfirmed |
| Sydney | 16:11 | 14:11 | ASX's hours page and its Christmas schedule |

The addresses and the day of reading are beside each table in `internal/sessions/holidays.go`. The charts ask for the
daily bar a minute after that time plus the source's delay (20 minutes where it doesn't say), and once more half an
hour later, in case the first answer was too early. A source that fails is asked again after 1, 2, 4 and 8 minutes,
then every 15. A refresh that fails while live bars come keeps the bars there were, so the close is still asked for. Futures and forex also wait for midnight UTC, as the sources cut
their daily bars at other hours than the exchange does.

The classic page has no table of its own. The server sends it the days with the bars (`days=1` in [api.md](api.md)),
and the two calculations are compared on every exchange by `TestParityWithJS`. The original app in `quant-terminal/`
has a Node server that knows no hours, so its days are UTC's.

## Every panel's data

`internal/marketinfo.Local` serves the panels (`market.Source`): each feature asks its chain through
`providers.ChainFor` and stops at the first answer. Nasdaq declares news, fundamentals (after every keyed
source) and the calendars; Alpaca news after Finnhub's; Finnhub forex and futures news; Yahoo, Nasdaq and
Tiingo `actions` (dividends and splits, in that order); Massive the US screener after Nasdaq; Upstox, Angel One
and Yahoo the India screener.

| Panel | US | India | Crypto | Forex, futures |
|---|---|---|---|---|
| Details | the chart's price; Finnhub's profile and figures (key), else Nasdaq's summary | the chart's price; no key stats | the chart's price; CoinGecko's figures | the chart's price |
| News | Finnhub (key), Alpaca (key), Nasdaq | missing | the publishers' feeds | Finnhub's market news (key) |
| Calendars | economic: Forex Factory's week, with FRED's release dates and actual figures (key); earnings: Finnhub with estimates (key), else Nasdaq; dividends: Nasdaq; IPOs: Finnhub (key) | missing | | |
| Fundamentals | SEC EDGAR (contact), Finnhub (key), FMP (key), Nasdaq; figures on the chart from SEC EDGAR only, the one source with each report's filing date | missing | CoinGecko | |
| Screener | Nasdaq's screeners, else Massive's grouped daily bars (key); Alpaca's snapshots over the prices (key) | the Nifty 500 from Upstox (key), else Angel One (key), else the Nifty 100 from Yahoo | Binance's 24-hour tickers, else Kraken's | |
| Heatmap | the 500 largest by market cap, by sector | the screener's, sized by traded value | CoinGecko's 100 largest, coloured by Binance's change | |

SEC EDGAR has every filing's figures, so one period is in many filings. A period's figure is the latest
filing's (a restated year takes its restatement), its date and its fiscal label those of its own report, the
filing whose latest period it is; a period whose own report isn't there (the year before a first 10-K) is
labelled by counting back from the filing that has it. A quarter is 80 to 120 days, so a 16-week first quarter
counts. A line
filed under two concepts (revenue's `Revenues` and `RevenueFromContractWithCustomerExcludingAssessedTax`) is
one figure a period, the first concept's when one filing has both. Six- and nine-month figures aren't
quarters, and a fourth quarter that isn't filed on its own is the year as first reported less its first three
quarters as first reported (so a year recast later isn't set against quarters that weren't), marked `derived`.

FRED's actual figure fills a Forex Factory row only where it is the same figure: the unemployment rate,
weekly claims and GDP growth. It counts only when the release day is one of the series' vintage dates
(`/fred/series/vintagedates`): before FRED has the day's release, that day's vintage is the previous one, whose
newest figure is last month's, and the observation can't say so, as FRED clips its `realtime_start` to the
window asked. A figure is kept a
day, a day without one yet five minutes. CPI, PPI, retail sales, industrial production and PCE are an index or a level on
FRED, not the change Forex Factory's rows have, so their rows keep no actual.

Not confirmed: whether Alpaca's free plan has its news endpoint (`/v1beta1/news`). Its documentation doesn't
say, and no key was tried; a refusal passes to Nasdaq's headlines. The technical rating follows TradingView's
help ("Technical Ratings", read 2026-12-16) for the 15 averages and filters, Ichimoku's rule among them on the spans worked out from today's bars, and nine
of its eleven oscillators: Stochastic RSI and Bull Bear Power need a trend the help doesn't define, and the
rating's column says they are left out. On Alpaca's free IEX feed the screener takes only the price of a trade
of today from its snapshots, and only in the regular session; the volume and the previous close stay Nasdaq's.

The panels' requests wait behind the charts on screen: at the screener's priority unless the caller set one,
the chart's events and dividends at the alerts'. A screen has at most three custom conditions, each with
`/api/scan`'s limits, and one with a custom condition waits for room as a scan does. The technical columns read a
`providers.DailyStore`, which nothing sets until the bar store's filler is wired, so until then the
screener offers no technical columns.

Answers are kept in `data/cache/ref/panels/<provider>/` for the data design's lifetimes (news 5 minutes,
calendars an hour, fundamentals a day); removing a key deletes its provider's folder.

### The Nifty 500: how to update it

`internal/providers/nifty500.go` is NSE's list of the index, copied on the day `nifty500Date` says from
https://archives.nseindia.com/content/indices/ind_nifty500list.csv (a plain download; it was not read through
a browser). NSE reviews the index in March and September. After a review a maintainer downloads the file again,
writes each row as `SYMBOL|ISIN|Industry|Company name`, and changes `nifty500Date`.

## Holidays: how to update them each year

`internal/sessions` holds each exchange's hours and holidays as data in code (`holidays.go`). Nothing is
fetched at run time. Each table sits beside a comment with the address it was read from and the day it was read.

Once a year, when an exchange publishes the next year's list (NYSE and NSE in the autumn and in December, the
London Stock Exchange and Xetra a year or more ahead), a maintainer opens the address in the comment, adds
the dates to the exchange's `lines(...)` block (weekdays only: a holiday on a Saturday or Sunday is left out),
adds half days and special sessions (a Budget Sunday, Muhurat) to `special`, adds the year to `Calendar.Years`
only when the whole year is there, and changes `Read` to the day of the reading. A table is never filled in
from memory or from a broker's page. A day no table covers answers `Unknown` (`Status.Known` false), and the
regular week's answer for it is `RegularStatusAt`.

What is covered, as of 2026-12-16: US 2025 to 2028, NSE 2025 and 2026, BSE 2026 (NSE's list, which BSE was seen
to publish through a search index: BSE's own pages were not read, and its Muhurat hours on 2026-11-08 are
unconfirmed), London 2025 to 2028, Xetra 2025 to 2027 (the hours of 2027-12-30 are not confirmed), Tokyo 2025 to
2027 (the Cabinet Office's national holidays, https://www8.cao.go.jp/chosei/shukujitsu/syukujitsu.csv and
.../gaiyou.html, with JPX's rule and its release of 2024-11-05 seen through a search index), ASX 2025 to 2027,
crypto always, forex by its weekly rule. Not covered: NSE and BSE 2027 (not published yet), BSE 2025, and all of CME.

**CME.** CME has no table, and is `Unknown` on its likely holidays (the days within one of a NYSE holiday or
early close, 24 December to 2 January, and every day of a year the NYSE table does not cover). To fill it in, a
person opens https://www.cmegroup.com/trading-hours in a browser (not a broker's page) and, for each holiday of
the year, copies the equity-index products' halt and reopening times in Central Time: for example "Thursday
26 November: halts 12:00, reopens 17:00; Friday 27 November: closes 12:15". Each date goes into `newCME` in
`holidays.go` as a `special` day, with the segments the market is open (`{0, hm(12, 0), Open}, {hm(17, 0),
hm(24, 0), Open}` for the Thursday), its name in `names`, and the year goes into `Calendar.Years` with the
address and the day read. Then `knownFn` in `newCME` should say "known" for that year except where the page
is silent. CME fixes its hours about two weeks before each holiday, so the year fills in as they come.
The US overnight session (Nasdaq and NYSE Arca, 21:00 to 04:00 New York since 2026-12-06) is not in the
tables, as the comment on `newUS` says.

`TestTablesReachNextYear` logs a reminder when a table ends this year; it never fails.

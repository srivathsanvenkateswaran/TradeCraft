# Data sources

Where TradeCraft's bars come from is in `internal/providers` (its package comment lists the chains, `loadCandles` builds them) and the README's
data sources section. This file keeps what was checked against the sources themselves.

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
| CSV imports | | every bar in the file: they are sliced at the end | | |
| Polygon (Massive, the user's key) | not asked | | | The free plan allows 5 requests a minute, which a few pages of replay use up; the data design keeps Massive out of interactive loads |
| Kraken, BloFin, Nasdaq, Deriv, a Polygon future's front contract | not asked | what one load brings | | Kraken sends its last 720 bars; the others page differently or not at all |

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
one fetch, and a page is fetched again when it is asked for again, so a replay doesn't push the charts'
loads out of the cache. Keeping them on disk is the data design's bar store, later.

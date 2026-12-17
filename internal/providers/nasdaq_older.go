package providers

import (
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// Nasdaq's history table goes back ten years from today, where a US stock's daily chart on tradingview.com
// goes back to the first trade (AAPL's 12 Dec 1980). A daily, weekly or monthly chart that asks for more bars
// than Nasdaq's ten years have gets the days before them from Yahoo, whose chart API has them back to the
// first trade (docs/data-sources.md, "Nasdaq's ten years and the days before them").
//
// Both are split-adjusted and not adjusted for dividends: AAPL's 19 to 23 Dec 2016, Nasdaq's first days on 17
// Dec 2026, are the same opens, highs, lows and closes at both (29.16, 29.2375, 29.265, 29.0725, 29.13), so
// the days join as they are and ADJ adjusts them alike. Yahoo is asked for its days up to a few of Nasdaq's
// first (nasdaqOlderOverlap), and those are compared: a split since Yahoo's days were kept shows there, and
// they are fetched again; days that still differ aren't joined.
//
// Yahoo's days go through the bar store (store.go), so a symbol's are asked for once and read from the disk
// after that, and a chart that wants no more than Nasdaq's ten years asks nothing more. The screener's and the
// fill's loads don't ask for them.

// nasdaqOlderOverlap is how many of Nasdaq's first days Yahoo's answer has too, to check that both are
// adjusted alike.
const nasdaqOlderOverlap = 5

// nasdaqOlderKeep is how long the days before Nasdaq's are kept in memory, besides the bar store: they are
// more than ten years old, and a split since is seen at the join each time they are used.
const nasdaqOlderKeep = time.Hour

// olderDays is the days before Nasdaq's first, as one request for them found them.
type olderDays struct {
	bars    []series.Candle // Yahoo's days up to and including the overlap with Nasdaq's
	reached bool            // the first of them is the symbol's first trading day
}

// nasdaqOlderNeed is how many days before daily's first a chart of limit bars on tf (daily or longer) needs,
// 0 when daily's make enough.
func nasdaqOlderNeed(daily []series.Candle, tf string, limit int) int {
	if tf == "1D" {
		return max(0, min(limit, series.MaxBars)-len(daily))
	}
	have := len(series.Resample(daily, series.MustParseTf(tf)))
	if have >= limit {
		return 0
	}
	// A period of tf in calendar days is more than its trading days, so this asks for a few more than enough.
	return min((limit-have+1)*ratioFor(tf, "1D"), series.MaxBars)
}

// nasdaqOlder is up to n of Yahoo's daily bars of a's US stock before daily's first, the oldest first, and
// whether the first of them is the stock's first trading day. It is nil when Yahoo has none that join daily's
// (its days at the join have other prices than Nasdaq's), when it can't be asked, and for the screener's and
// the fill's loads.
func nasdaqOlder(a barsAsk, daily []series.Candle, n int) ([]series.Candle, bool) {
	if n <= 0 || len(daily) == 0 || PriorityOf(a.ctx) >= PriorityScreener {
		return nil, false
	}
	k := min(nasdaqOlderOverlap, len(daily))
	// Yahoo's days before end have Nasdaq's first k: its day is stamped at the open, 13:30 or 14:30 UTC, and
	// the bar store knows the day it keeps for 22 hours from its midnight (barstore's apart), so that a page
	// that ends within those is read from the disk.
	end := daily[k-1].Time + 20*3600
	symbol := yahooUS(a.s.Ticker)
	key := "nasdaq-older:" + symbol + ":" + strconv.FormatInt(end, 10) + ":" + strconv.Itoa(n)
	for try := 0; try < 2; try++ {
		got, err := cached(key, nasdaqOlderKeep, func() (olderDays, error) {
			return yahooOlderDays(a, symbol, end, n+k)
		})
		if err != nil {
			if !isCancel(err) {
				log.Printf("%s: the days before Nasdaq's ten years didn't load from Yahoo: %v", a.s.ID, err)
			}
			return nil, false
		}
		i, _ := slices.BinarySearchFunc(got.bars, daily[0].Time, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
		before, overlap := got.bars[:i], got.bars[i:]
		if len(before) == 0 {
			return nil, false
		}
		if len(overlap) > 0 && !changed(daily[:k], overlap) {
			return last(before, n), got.reached && len(before) <= n
		}
		// No day to compare, or a split since Yahoo's days were kept: they are asked for again, once.
		httpx.Shared.Forget(key)
		if try == 0 && len(overlap) > 0 {
			forgetStored("yahoo", symbol)
			continue
		}
		break
	}
	log.Printf("%s: Yahoo's days at the join with Nasdaq's ten years aren't Nasdaq's, so the chart starts with Nasdaq's", a.s.ID)
	return nil, false
}

// yahooOlderDays asks Yahoo, through the bar store, for want daily bars of symbol before end.
func yahooOlderDays(a barsAsk, symbol string, end int64, want int) (olderDays, error) {
	ctx, d := trackDepth(context.WithValue(a.ctx, extKey{}, false))
	ya := barsAsk{ctx: ctx, s: a.s, class: USStock, tf: "1D", limit: want, end: end}
	links := yahooBars(ya)
	if len(links) == 0 || links[0].store == nil || links[0].store.symbol != symbol {
		return olderDays{}, errors.New("no Yahoo link for " + symbol)
	}
	l := links[0]
	l.source = "yahoo"
	bars, err := throughStore(ya, l, 0, yahooBars).fn()
	if err != nil {
		return olderDays{}, err
	}
	bars = slices.DeleteFunc(slices.Clone(bars), func(c series.Candle) bool { return c.Time >= end })
	return olderDays{bars: bars, reached: d.ranOut}, nil
}

// forgetStored deletes what the bar store keeps of symbol's daily bars at source, as a chart that sees them
// changed does (storeRead.fetch).
func forgetStored(source, symbol string) {
	k := storeNow.Load()
	if k == nil {
		return
	}
	log.Printf("%s's daily bars of %s changed since they were kept, so they are fetched again", source, symbol)
	if k.held {
		k.markChanged(barstore.Key{Source: source, Symbol: symbol, Interval: "1D"})
	} else if err := k.s.ForgetSymbol(source, symbol); err != nil && !quiet(err) {
		log.Printf("couldn't forget %s's bars of %s: %v", source, symbol, err)
	}
}

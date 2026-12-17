package providers

import (
	"bytes"
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"sync"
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
// they are fetched again; days that still differ aren't joined, nor asked for again in the process.
//
// Yahoo's days go through the bar store (store.go), so a symbol's are asked for once and read from the disk
// after that, and a chart that wants no more than Nasdaq's ten years asks nothing more. The screener's and the
// fill's loads don't ask for them.

// nasdaqOlderOverlap is how many of Nasdaq's first days Yahoo's answer has too, to check that both are
// adjusted alike.
const nasdaqOlderOverlap = 5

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

// olderMismatch is the US stocks whose Yahoo days didn't join Nasdaq's, as fetched afresh, or that Yahoo
// refused with a 4xx other than a 429 ("No data found"), and when that was: they aren't asked for again for
// olderMismatchFor, so a chart of one asks Yahoo nothing more meanwhile. Its chart says that it is limited
// (series.Chart.Limited).
var olderMismatch sync.Map // Yahoo's symbol -> time.Time

// olderMismatchFor is how long a symbol in olderMismatch isn't asked again.
const olderMismatchFor = 6 * time.Hour

// notJoined remembers symbol in olderMismatch, and notes on ctx's chart that it is limited.
func notJoined(ctx context.Context, symbol string) ([]series.Candle, bool) {
	olderMismatch.Store(symbol, time.Now())
	markLimited(ctx)
	return nil, false
}

// nasdaqOlder is up to n of Yahoo's daily bars of a's US stock before daily's first, the oldest first, and
// whether the first of them is the stock's first trading day. It is nil when Yahoo has none that join daily's
// (its days at the join have other prices than Nasdaq's), when it can't be asked, and for the screener's and
// the fill's loads. When the days were wanted but couldn't be had now (Yahoo failed or rests), the chart is
// marked short (depth.short), so that a caller may ask again later.
func nasdaqOlder(a barsAsk, daily []series.Candle, n int) ([]series.Candle, bool) {
	if n <= 0 || len(daily) == 0 || PriorityOf(a.ctx) >= PriorityScreener {
		return nil, false
	}
	symbol := yahooUS(a.s.Ticker)
	if at, bad := olderMismatch.Load(symbol); bad {
		if time.Since(at.(time.Time)) < olderMismatchFor {
			markLimited(a.ctx)
			return nil, false
		}
		olderMismatch.CompareAndDelete(symbol, at) // not one that another chart stored since
	}
	k := min(nasdaqOlderOverlap, len(daily))
	// Yahoo's days before end have Nasdaq's first k: its day is stamped at the open, 13:30 or 14:30 UTC, and
	// the bar store knows the day it keeps for 22 hours from its midnight (barstore's apart), so that a page
	// that ends within those is read from the disk.
	end := daily[k-1].Time + 20*3600
	// Callers that ask at once share one fetch, which isn't kept: the bar store keeps the days, and a cache
	// entry of up to 50,000 bars an asked count would hold their memory for nothing.
	key := "nasdaq-older:" + symbol + ":" + strconv.FormatInt(end, 10) + ":" + strconv.Itoa(n)
	failed := func(err error) ([]series.Candle, bool) {
		if isCancel(err) {
			return nil, false
		}
		log.Printf("%s: the days before Nasdaq's ten years didn't load from Yahoo: %v", a.s.ID, err)
		if yahooHasnt(err) {
			return notJoined(a.ctx, symbol) // asking again in a minute won't bring them
		}
		markShort(a.ctx) // a refusal of the whole service (401, 403, 429) or a fault: they may come later
		return nil, false
	}
	got, err := httpx.Joined(httpx.Shared, key, func() (olderDays, error) {
		return yahooOlderDays(a, symbol, end, n+k, true)
	})
	if err != nil {
		return failed(err)
	}
	if before, ok := joinsAt(got, daily[:k]); ok {
		return last(before, n), got.reached && len(before) <= n
	}
	// The kept days differ from Nasdaq's at the join, or there was none to compare. Yahoo is asked afresh,
	// past the store: days that join now mean a split since the kept ones were kept, and those go (this
	// symbol's daily bars at Yahoo, no other interval) to be kept again by the next chart. Days that still
	// don't join aren't asked for again in this process.
	fresh, err := httpx.Joined(httpx.Shared, key+":fresh", func() (olderDays, error) {
		return yahooOlderDays(a, symbol, end, n+k, false)
	})
	if err != nil {
		return failed(err)
	}
	if i, _ := slices.BinarySearchFunc(fresh.bars, daily[0].Time, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) }); i == 0 {
		// No day before Nasdaq's first: there is nothing more to join, and when Yahoo's window reached the first
		// trade, Nasdaq's first day is the symbol's.
		if fresh.reached {
			ranOut(a.ctx)
		}
		return nil, false
	}
	before, ok := joinsAt(fresh, daily[:k])
	if !ok {
		log.Printf("%s: Yahoo's days at the join with Nasdaq's ten years aren't Nasdaq's, so the chart starts with Nasdaq's", a.s.ID)
		return notJoined(a.ctx, symbol)
	}
	if len(got.bars) > 0 {
		forgetStoredDaily("yahoo", symbol)
	}
	return last(before, n), fresh.reached && len(before) <= n
}

// joinsAt is got's days before first's, when got has at least one of first's days and each that it has is
// first's but for rounding.
func joinsAt(got olderDays, first []series.Candle) ([]series.Candle, bool) {
	i, _ := slices.BinarySearchFunc(got.bars, first[0].Time, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
	before, overlap := got.bars[:i], got.bars[i:]
	matched := 0
	for _, c := range overlap {
		if _, ok := slices.BinarySearchFunc(first, c.Time, func(o series.Candle, t int64) int { return cmpInt(o.Time, t) }); ok {
			matched++
		}
	}
	if len(before) == 0 || matched == 0 || changed(first, overlap) {
		return nil, false
	}
	return slices.Clip(before), true
}

// yahooOlderDays asks Yahoo for want daily bars of symbol before end: through the bar store when stored, else
// Yahoo itself, whose answer isn't kept.
func yahooOlderDays(a barsAsk, symbol string, end int64, want int, stored bool) (olderDays, error) {
	ctx, d := trackDepth(context.WithValue(a.ctx, extKey{}, false))
	ya := barsAsk{ctx: ctx, s: a.s, class: USStock, tf: "1D", limit: want, end: end}
	links := yahooBars(ya)
	if len(links) == 0 || links[0].store == nil || links[0].store.symbol != symbol {
		return olderDays{}, errors.New("no Yahoo link for " + symbol)
	}
	l := links[0]
	l.source = "yahoo"
	if stored {
		l = throughStore(ya, l, 0, yahooBars)
	}
	bars, err := l.fn()
	if err != nil {
		return olderDays{}, err
	}
	bars = slices.DeleteFunc(slices.Clone(bars), func(c series.Candle) bool { return c.Time >= end })
	return olderDays{bars: bars, reached: d.ranOut}, nil
}

// forgetStoredDaily deletes what the bar store keeps of symbol's daily bars at source, and nothing of its other
// intervals.
func forgetStoredDaily(source, symbol string) {
	k := storeNow.Load()
	if k == nil {
		return
	}
	log.Printf("%s's daily bars of %s changed since they were kept, so they are fetched again", source, symbol)
	key := barstore.Key{Source: source, Symbol: symbol, Interval: "1D"}
	if k.held {
		k.markIntervalChanged(key)
	} else if err := k.s.ForgetInterval(key); err != nil && !quiet(err) {
		log.Printf("couldn't forget %s's daily bars of %s: %v", source, symbol, err)
	}
}

// yahooHasnt is whether err is Yahoo saying that it hasn't the symbol's days: a 404 ("No data found, symbol
// may be delisted"), or a 400 whose body says there is no data. Other refusals (401, 403, 429) are of the
// service, not of the symbol.
func yahooHasnt(err error) bool {
	var e *httpx.Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Status == 404 || e.Status == 400 && (bytes.Contains(e.Body, []byte("No data")) || bytes.Contains(e.Body, []byte("Data doesn't exist")))
}

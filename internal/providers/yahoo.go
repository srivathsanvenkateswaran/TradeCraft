package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
)

// ---------- Yahoo ----------

var yahooDownUntil atomic.Int64 // unix ms

var yahooNative = map[string][2]string{
	"1m":  {"1m", "7d"},
	"2m":  {"2m", "60d"},
	"5m":  {"5m", "60d"},
	"15m": {"15m", "60d"},
	"30m": {"30m", "60d"},
	"1h":  {"60m", "730d"},
	"1D":  {"1d", "20y"},
	"1W":  {"1wk", "max"},
	"1M":  {"1mo", "max"},
}
var yahooOrder = []string{"1m", "2m", "5m", "15m", "30m", "1h", "1D", "1W", "1M"}

// yahooDepth is how far back Yahoo keeps bars of a native interval within the day, in seconds; it answers
// "The requested range must be within the last 30 days" past it. Daily, weekly and monthly bars go back to
// the first trade. Checked on 9 Dec 2026 (docs/data-sources.md).
var yahooDepth = map[string]int64{
	"1m": 30 * 86400, "2m": 60 * 86400, "5m": 60 * 86400, "15m": 60 * 86400, "30m": 60 * 86400, "1h": 730 * 86400,
}

// yahooMinuteWindow is what one request for 1m bars spans: Yahoo answers "Only 8 days worth of 1m granularity
// data are allowed to be fetched per request" past 8 days, so a request for bars before a time asks a week at
// a time.
const yahooMinuteWindow = 7 * 86400

// yahooEarliest is the earliest period1 asked for, 1 Jan 1900, as other Yahoo clients ask for the whole
// history.
const yahooEarliest = -2208988800

// YahooAvailable reports false while Yahoo is rate limiting this connection.
func YahooAvailable() bool { return time.Now().UnixMilli() > yahooDownUntil.Load() }

// yahooFailed rests Yahoo for ten minutes after a 429.
func yahooFailed(err error) {
	if errStatus(err) == 429 {
		// Ten minutes, or longer when Yahoo's Retry-After (read by the limiter as the answer came) said so.
		until := time.Now().Add(10 * time.Minute)
		if yahooDownUntil.Load() < until.UnixMilli() {
			restFor("yahoo", "", until, "Yahoo is rate limiting this address", 429)
		}
	}
}

// optNum is a Yahoo quote cell: a number or null.
type optNum struct {
	v  float64
	ok bool
}

func (n *optNum) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*n = optNum{}
		return nil
	}
	*n = optNum{jsValueNumber(b), true}
	return nil
}

func cell(v []optNum, i int) optNum {
	if i < len(v) {
		return v[i]
	}
	return optNum{}
}

type yahooChart struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Gmtoffset            float64  `json:"gmtoffset"`
				ExchangeTimezoneName string   `json:"exchangeTimezoneName"`
				FirstTradeDate       *float64 `json:"firstTradeDate"`
				RegularMarketTime    *float64 `json:"regularMarketTime"`
				CurrentTradingPeriod struct {
					Regular struct {
						Start *float64 `json:"start"`
						End   *float64 `json:"end"`
					} `json:"regular"`
				} `json:"currentTradingPeriod"`
			} `json:"meta"`
			Timestamp  []float64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []optNum `json:"open"`
					High   []optNum `json:"high"`
					Low    []optNum `json:"low"`
					Close  []optNum `json:"close"`
					Volume []optNum `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

// yahooCandles is up to limit bars of symbol on tf; with end (UTC seconds, 0 for none), the bars that opened
// before it (yahooBefore).
func yahooCandles(ctx context.Context, symbol, tf string, limit int, fresh bool, end int64) ([]series.Candle, error) {
	if !YahooAvailable() {
		return nil, errors.New("Yahoo is rate limiting this connection (retrying in a few minutes)")
	}
	base := yahooBase(ctx, tf, limit, end)
	if base == "" {
		return nil, errors.New("Yahoo can't build a " + tf + " chart")
	}
	if end > 0 {
		return yahooBefore(ctx, symbol, base, tf, limit, end)
	}
	out, err := yahooRange(ctx, symbol, base, tf, limit, fresh)
	if err != nil || base != "30m" || len(out) >= limit || len(out) < 2 {
		return out, err
	}
	// Extended-hours bars of 2h or more made of 30m bars (yahooBase) go back only as far as Yahoo keeps those,
	// 60 days: the rest of the limit is made of hours, before the second of them. The first may hold only the
	// end of its interval, the oldest 30m bar being inside it, so the hours have it whole.
	older, err := yahooBefore(ctx, symbol, series.NativeBase(tf, yahooOrder), tf, limit-len(out)+1, out[1].Time)
	if err != nil {
		return out, nil // the newest bars stand; scrolling back asks again
	}
	return append(older, out[1:]...), nil
}

// yahooRange is yahooCandles' newest bars, in one request for Yahoo's range of base.
func yahooRange(ctx context.Context, symbol, base, tf string, limit int, fresh bool) ([]series.Candle, error) {
	iv := yahooNative[base]
	span := "&range=" + iv[1]
	if base == "1W" {
		// Yahoo answers interval=1wk with range=max with a bar a month (seen on 16 Dec 2026 for ^NSEI,
		// RELIANCE.NS, EURUSD=X and ES=F: bars of 1 Jun, 1 Jul, 1 Aug). A window from before any first trade to
		// an hour from now, for a clock that is behind, has the weeks, as the bars before a time have.
		span = "&period1=" + strconv.FormatInt(yahooEarliest, 10) + "&period2=" + strconv.FormatInt(time.Now().Unix()+3600, 10)
	}
	var j yahooChart
	err := getJSON(ctx, "https://query1.finance.yahoo.com/v8/finance/chart/"+encodeURIComponent(symbol)+
		"?interval="+iv[0]+span+"&includePrePost="+prePost(ctx), yahooHeaders, &j)
	if err != nil {
		yahooFailed(err)
		mark("yahoo", false, err)
		return nil, err
	}
	out, missing, partial, err := parseYahooRows(&j, base, extended(ctx))
	if err != nil {
		return nil, err
	}
	mark("yahoo", true, nil)
	if base == "1D" {
		x := yahooKept(&j, base, out, missing, partial)
		x.noStart, x.cutOld, x.noEnd = true, true, true // range=: older bars than it sent are there
		tapAnswer(ctx, x)
	}
	// On US Thanksgiving 2026 Yahoo's GC=F bars stopped at 04:58 UTC while its last trade kept
	// moving, so gold sat 9 hours behind. A closed market has its last trade inside its last bar.
	r := j.Chart.Result[0]
	if fresh && series.IsIntraday(tf) && r.Meta.RegularMarketTime != nil && *r.Meta.RegularMarketTime != 0 &&
		len(r.Timestamp) > 0 && r.Timestamp[len(r.Timestamp)-1] != 0 &&
		*r.Meta.RegularMarketTime-r.Timestamp[len(r.Timestamp)-1] > 3600 {
		return nil, errors.New("Yahoo's chart stopped updating while the price kept moving")
	}
	if yahooRanOut(base, out, time.Now()) {
		ranOut(ctx)
	}
	return finishFor(ctx, out, base, tf, limit), nil
}

// yahooBase is the native interval Yahoo's bars of tf are made of. With extended hours on, Yahoo's hours open
// at 04:00, ..., 08:00, 09:00 (half an hour long), 09:30, 10:30 New York, so a bar of 2h or more counted from
// 04:00 (gridFor) would hold the 09:30 hour's prices in the bar before 10:00: such bars are made of Yahoo's 30m
// bars, which split at 09:30 and 16:00, as far back as Yahoo keeps them (60 days). A page before a time that
// reaches further back is made of hours, as it was, and so is the older part of a first load longer than the 60
// days (yahooCandles).
func yahooBase(ctx context.Context, tf string, limit int, end int64) string {
	base := series.NativeBase(tf, yahooOrder)
	if t := series.MustParseTf(tf); base != "1h" || !extended(ctx) || t.Seconds <= 3600 || t.Seconds%1800 != 0 {
		return base
	}
	if end > 0 {
		want := limit*ratioFor(tf, "30m") + ratioFor(tf, "30m")
		if end-int64(spanDays("30m", want))*86400 < time.Now().Unix()-yahooDepth["30m"]+3600 {
			return base
		}
	}
	return "30m"
}

// yahooBefore is yahooCandles' bars of the native interval base before end, in windows from period1 to
// period2 = end. A window reaches as far back as want bars of a market open 6.5 hours a day go; 1m comes a
// week at a time (yahooMinuteWindow), window after window, until there are want bars. Yahoo keeps bars within
// the day only so far back (yahooDepth): a window that reaches it, or an end past it, has run out, and so has
// one that starts before the first trade.
func yahooBefore(ctx context.Context, symbol, base, tf string, limit int, end int64) ([]series.Candle, error) {
	ratio := ratioFor(tf, base)
	want := limit*ratio + ratio
	oldest := int64(yahooEarliest)
	if depth := yahooDepth[base]; depth > 0 {
		oldest = time.Now().Unix() - depth + 3600 // an hour inside it, for the time the requests take
		if end <= oldest {
			ranOut(ctx)
			return nil, nil
		}
	}
	window := int64(spanDays(base, want)) * 86400
	if base == "1m" {
		window = yahooMinuteWindow
	}
	var pages [][]series.Candle
	for got, period2 := 0, end; got < want; {
		period1 := max(period2-window, oldest)
		var j yahooChart
		err := getJSON(ctx, "https://query1.finance.yahoo.com/v8/finance/chart/"+encodeURIComponent(symbol)+
			"?interval="+yahooNative[base][0]+"&period1="+strconv.FormatInt(period1, 10)+"&period2="+
			strconv.FormatInt(period2, 10)+"&includePrePost="+prePost(ctx), yahooHeaders, &j)
		if err != nil && yahooNoData(err) && !series.IsIntraday(base) {
			// "Data doesn't exist for startDate = …, endDate = …": the window is before the first trade.
			mark("yahoo", true, nil)
			ranOut(ctx)
			break
		}
		if err != nil {
			yahooFailed(err)
			mark("yahoo", false, err)
			return nil, err
		}
		bars, missing, partial, err := parseYahooRows(&j, base, extended(ctx))
		if err != nil {
			return nil, err
		}
		mark("yahoo", true, nil)
		if base == "1D" {
			// All of the window's days, which are inside the depth Yahoo keeps them for.
			x := yahooKept(&j, base, bars, missing, partial)
			// A day's bar opens at its midnight, UTC: a period2 within the day says nothing of that day, unless
			// the day's bar came (Yahoo stamps a stock's day at its open, before period2).
			x.from, x.to = period1, floorDiv(period2, 86400)*86400
			if n := len(x.bars); n > 0 && x.bars[n-1].Time == x.to {
				x.to += 86400
			}
			// The day of the last trade, when it is after the window's last bar, is a bar Yahoo has: the
			// window's last day is over, and the store can keep it (a page that ends in the past, such as the
			// days before Nasdaq's ten years, would otherwise be asked for its last day each time).
			if m := j.Chart.Result[0].Meta; m.RegularMarketTime != nil && len(x.bars) > 0 {
				if d := yahooDay(m.Gmtoffset, m.ExchangeTimezoneName, int64(*m.RegularMarketTime)); d > x.bars[len(x.bars)-1].Time {
					x.newest = d
				}
			}
			tapAnswer(ctx, x)
		}
		pages = append(pages, bars)
		got += len(bars)
		// The window starts before the first trade, which is then among the bars.
		if f := j.Chart.Result[0].Meta.FirstTradeDate; f != nil && !series.IsIntraday(base) && int64(*f) > period1 {
			ranOut(ctx)
			break
		}
		if period1 == oldest {
			ranOut(ctx)
			break
		}
		if base != "1m" {
			break // one window, as long as want bars take
		}
		period2 = period1
	}
	// A day's bar is stamped at its date in the exchange's time, which east of UTC is the end's own date for
	// a bar Yahoo sent before period2: left out before the last limit are taken.
	out := slices.DeleteFunc(dedupe(joinPages(pages)), func(c series.Candle) bool { return c.Time >= end })
	return finishFor(ctx, out, base, tf, limit), nil
}

// yahooAnswer is Yahoo's answer for the store: the bars with a price, the times of those without, and the
// symbol's first trading day when Yahoo says it and it is among the bars.
// A day of two rows keeps its priced one: the store takes a bar that was sent over a time without a price.
func yahooKept(j *yahooChart, base string, bars []series.Candle, missing, partial []int64) rawAnswer {
	x := rawAnswer{base: base, bars: bars, noPrice: append(slices.Clone(missing), partial...)}
	if len(partial) > 0 {
		x.bars = slices.DeleteFunc(slices.Clone(bars), func(c series.Candle) bool { return slices.Contains(partial, c.Time) })
	}
	r := &j.Chart.Result[0]
	if f := r.Meta.FirstTradeDate; f != nil && len(x.bars) > 0 {
		first := yahooDay(r.Meta.Gmtoffset, r.Meta.ExchangeTimezoneName, int64(*f))
		if x.bars[0].Time == first {
			x.begins, x.hasBegin = first, true
		}
	}
	return x
}

// yahooDay is the trading date of Yahoo's stamp t as parseYahooChart dates a day: midnight, UTC, of the date
// in the exchange's zone on that day.
func yahooDay(gmtoffset float64, zoneName string, t int64) int64 {
	o := int64(gmtoffset)
	if zone, err := time.LoadLocation(zoneName); zoneName != "" && err == nil {
		_, zo := time.Unix(t, 0).In(zone).Zone()
		o = int64(zo)
	}
	return int64(math.Floor(float64(t+o)/86400)) * 86400
}

// yahooStore is how Yahoo's daily bars of symbol are kept; its bars within the day aren't, as Yahoo keeps
// those only for weeks and a chart from the store would reach further back than one from Yahoo.
func yahooStore(symbol string) *storeLink {
	return &storeLink{source: "yahoo", symbol: symbol, natives: yahooOrder, bases: []string{"1D"}, ranged: true,
		want: func(base, tf string, limit int) int { r := ratioFor(tf, base); return limit*r + r },
		since: func(base string, end int64, want int, now time.Time) int64 {
			if end > 0 {
				return end - int64(spanDays(base, want))*86400
			}
			return now.AddDate(-20, 0, 0).Unix()
		}}
}

// yahooNoData is whether err is Yahoo's 400 "Data doesn't exist for startDate = …, endDate = …", which it
// answers for a window before the first trade; any other 400 (a symbol it doesn't know) isn't.
func yahooNoData(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Status == 400 && bytes.Contains(e.Body, []byte("Data doesn't exist"))
}

// yahooRanOut is whether bars of the native interval base, as Yahoo sent them at now, start with the
// symbol's first bar: weekly and monthly bars are asked for with range=max, and daily ones with 20 years,
// which a first bar well inside them hasn't filled. Bars within the day are as deep as Yahoo goes, which
// says nothing of the symbol.
func yahooRanOut(base string, bars []series.Candle, now time.Time) bool {
	if len(bars) == 0 {
		return false
	}
	switch base {
	case "1W", "1M":
		return true
	case "1D":
		return bars[0].Time > now.AddDate(-20, 0, 60).Unix()
	}
	return false
}

// parseYahoo reads a Yahoo chart reply into bars at tf.
func parseYahoo(raw []byte, tf string) ([]series.Candle, error) {
	var j yahooChart
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, err
	}
	return parseYahooChart(&j, tf)
}

func parseYahooChart(j *yahooChart, tf string) ([]series.Candle, error) {
	bars, _, _, err := parseYahooRows(j, tf, false)
	return bars, err
}

// parseYahooRows is parseYahooChart, and the times of the rows that came without a price: missing, those it
// leaves out, without an open or a close, and partial, those it keeps without a high or a low.
func parseYahooRows(j *yahooChart, tf string, ext bool) (bars []series.Candle, missing, partial []int64, err error) {
	if len(j.Chart.Result) == 0 {
		if j.Chart.Error != nil && j.Chart.Error.Description != "" {
			return nil, nil, nil, errors.New(j.Chart.Error.Description)
		}
		return nil, nil, nil, errors.New("Yahoo returned no data for that symbol")
	}
	r := &j.Chart.Result[0]
	var q struct{ Open, High, Low, Close, Volume []optNum }
	if len(r.Indicators.Quote) > 0 {
		x := r.Indicators.Quote[0]
		q.Open, q.High, q.Low, q.Close, q.Volume = x.Open, x.High, x.Low, x.Close, x.Volume
	}
	off := int64(r.Meta.Gmtoffset)
	// A daily bar's date is the exchange's own at the bar's stamp. gmtoffset is the zone's offset on the day
	// of the request, so with it alone a bar of the other half of the year, stamped at local midnight, fell
	// on the day before. A zone Go doesn't know keeps that offset.
	var zone *time.Location
	if n := r.Meta.ExchangeTimezoneName; n != "" {
		zone, _ = time.LoadLocation(n)
	}
	daily := !series.IsIntraday(tf)
	// Yahoo stamps the forming intraday bar with the latest trade time; snap it to its bar's open,
	// on the grid of the session start (US hourly bars open at :30).
	secs := series.MustParseTf(tf).Seconds
	var anchor int64
	if s := r.Meta.CurrentTradingPeriod.Regular.Start; s != nil {
		anchor = int64(*s)
	}
	var sessionEnd int64
	if e := r.Meta.CurrentTradingPeriod.Regular.End; e != nil && anchor != 0 && int64(*e)-anchor < 23*3600+1800 {
		// A period of about a whole day (forex and crypto: 00:00 to 23:59) has no close and no closing row:
		// its last row is the forming bar. Futures' 23 hours have a close.
		sessionEnd = int64(*e)
	}
	// local is a Unix time moved by its own date's offset in the exchange's zone, so that times of day
	// compare across a change of the clocks.
	local := func(u int64) int64 {
		o := off
		if zone != nil {
			_, zo := time.Unix(u, 0).In(zone).Zone()
			o = int64(zo)
		}
		return u + o
	}
	out := make([]series.Candle, 0, len(r.Timestamp))
	var lastStamp float64
	for i, ts := range r.Timestamp {
		c, o := cell(q.Close, i), cell(q.Open, i)
		t := int64(ts)
		if !daily && !ext && i == len(r.Timestamp)-1 && c.ok && o.ok && sessionEnd != 0 &&
			yahooClosingRow(local(t)-local(sessionEnd), o.v, cell(q.High, i), cell(q.Low, i), c.v, cell(q.Volume, i)) {
			// The session's closing price, stamped at its end (yahooClosingRow). It is the close of the session's
			// last bar when that bar is the last one here.
			after := ((local(t)-local(sessionEnd))%86400 + 86400) % 86400
			n := len(out)
			if n == 0 || out[n-1].Time+secs >= t-after {
				if n > 0 {
					b := &out[n-1]
					b.Close, b.High, b.Low = c.v, math.Max(b.High, c.v), math.Min(b.Low, c.v)
				}
				lastStamp = ts
				continue
			}
			// The session's last bar had no trade (no row, or one without a price): the closing price is that
			// bar, stamped a second before the end, and the bar before it keeps its own close.
			t -= after + 1
		}
		var at int64
		if daily {
			o := off
			if zone != nil {
				_, zo := time.Unix(t, 0).In(zone).Zone()
				o = int64(zo)
			}
			at = int64(math.Floor(float64(t+o)/86400)) * 86400
		} else {
			grid := anchor
			if ext && !inUsSession(t) {
				// Before the open and after the close Yahoo's bars are on the hour, where the regular session's
				// are on its start's grid: one grid for both put the bar of 16:00 on the one of 15:30.
				grid = 0
			}
			at = t - (((t-grid)%secs)+secs)%secs
		}
		switch {
		case !c.ok || !o.ok:
			missing = append(missing, at)
		case !cell(q.High, i).ok || !cell(q.Low, i).ok:
			partial = append(partial, at)
		}
		if !c.ok || !o.ok {
			continue
		}
		vol := cell(q.Volume, i).v
		if math.IsNaN(vol) {
			vol = 0
		}
		lastStamp = ts
		if n := len(out); i == len(r.Timestamp)-1 && n > 0 && out[n-1].Time == at && yahooLastPriceRow(o.v, cell(q.High, i), cell(q.Low, i), c.v, vol) {
			// The last price as a row of its own (yahooLastPriceRow), after the forming bar's row: that bar's
			// close. On the bars' grid, or on the same date for daily bars, it would take the bar's place.
			b := &out[n-1]
			b.Close, b.High, b.Low = c.v, math.Max(b.High, c.v), math.Min(b.Low, c.v)
			continue
		}
		out = append(out, series.Candle{Time: at, Open: o.v, High: cell(q.High, i).v, Low: cell(q.Low, i).v, Close: c.v, Volume: vol})
	}
	out = dedupe(out)
	if tf == "1W" || tf == "1M" {
		if m := r.Meta.RegularMarketTime; m != nil && math.Abs(*m-lastStamp) <= 60 {
			out = joinLiveBar(out, tf)
		}
	}
	return out, missing, partial, nil
}

// yahooClosingRow is whether a chart's last row, of bars within the day, is the closing price and no bar:
// after the close Yahoo ends such a chart with a row stamped at the regular session's end (or a second
// after it) that has the closing price as its open, high, low and close, and no volume. sinceEnd is the
// row's stamp less the end of the trading period the reply names, both in the exchange's local time, each at
// its own date's offset: that period is the next day's once that day has come, and of the request's half of
// the year, so only the time of day counts. A row within the session isn't one, however flat: an index has no
// volume in any bar. Nor is any row of a chart with extended trading hours, which goes on after the close:
// there a flat row at 16:00 without volume is the post-market's first bar. Nor of a market that trades around
// the clock, whose period has no end to stamp a row at (the caller leaves those out).
func yahooClosingRow(sinceEnd int64, open float64, high, low optNum, close float64, volume optNum) bool {
	if open != close || high.ok && high.v != close || low.ok && low.v != close {
		return false
	}
	if volume.ok && !math.IsNaN(volume.v) && volume.v != 0 {
		return false
	}
	return (sinceEnd%86400+86400)%86400 < 60
}

// yahooLastPriceRow is whether a chart's last row, of any interval, is the last price and no bar:
// while a market is open Yahoo ends such a chart with a row stamped at the last trade's time that has the
// last price as its open, high, low and close, and no volume, after the forming bar's own row (AAPL on 16 Dec
// 2026 at 15:17 UTC: the hour's bar of 14:30 came out as 325.55 four times without volume). The caller joins
// it to the bar before it when both are the same bar. A bar's first seconds have only this row, which is then
// the bar; and a last row with trades in it is the forming bar itself.
func yahooLastPriceRow(open float64, high, low optNum, close, volume float64) bool {
	return open == close && (!high.ok || high.v == close) && (!low.ok || low.v == close) && volume == 0
}

// joinLiveBar makes the one bar of a period of the two Yahoo sends for the weekly or monthly bars of its
// last one: the period's bar, which has the trades up to the day before, and a bar stamped with the time of
// the last trade, which has that day's. The period's bar's open, the highest high, the lowest low, the last
// trade's close and the two volumes (they are different days' trades, as Yahoo's daily bars of 15 Dec 2026
// show) make the bar at the period's stamp. A last trade that is the only bar of its period takes the
// period's stamp alone. A futures week that opens on Sunday evening is the week stamped Monday.
func joinLiveBar(bars []series.Candle, tf string) []series.Candle {
	n := len(bars)
	if n == 0 {
		return bars
	}
	live := bars[n-1]
	start := periodStart(live.Time, tf)
	if n >= 2 && periodStart(bars[n-2].Time, tf) == periodStart(live.Time, tf) {
		p := &bars[n-2]
		p.High = math.Max(p.High, live.High)
		p.Low = math.Min(p.Low, live.Low)
		p.Close = live.Close
		p.Volume += live.Volume
		return bars[:n-1]
	}
	bars[n-1].Time = start
	return bars
}

// periodStart is the stamp of the week or month that holds the day at UTC second t: Yahoo's Monday and first
// of the month, and for a Sunday the Monday after.
func periodStart(t int64, tf string) int64 {
	if tf == "1W" && time.Unix(t, 0).UTC().Weekday() == time.Sunday {
		t += 86400
	}
	return series.BucketStart(t, series.MustParseTf(tf))
}

// ---------- India: NSE large caps (Nifty 100) through Yahoo ----------
// Yahoo's spark endpoint answers without a login cookie and takes 20 symbols per request.
// The list is the Nifty 50 and Nifty Next 50 (both Tata Motors halves after the demerger), checked
// against Yahoo on 25 Nov 2026.

var nseSectors = [][2]string{
	{"Energy", "RELIANCE ONGC COALINDIA IOC BPCL GAIL"},
	{"Technology", "TCS INFY HCLTECH WIPRO TECHM LTM NAUKRI"},
	{"Financials", "HDFCBANK ICICIBANK SBIN BAJFINANCE KOTAKBANK AXISBANK BAJAJFINSV INDUSINDBK SBILIFE HDFCLIFE SHRIRAMFIN JIOFIN LICI PFC RECLTD BANKBARODA PNB CANBK CHOLAFIN BAJAJHLDNG ICICIGI ICICIPRULI IRFC"},
	{"Telecom", "BHARTIARTL"},
	{"Consumer", "ITC HINDUNILVR TITAN NESTLEIND BRITANNIA TATACONSUM TRENT ETERNAL DMART GODREJCP DABUR MARICO COLPAL UNITDSPR VBL INDHOTEL"},
	{"Industrials", "LT ADANIENT ADANIPORTS BEL HAL SIEMENS ABB INDIGO IRCTC HAVELLS CGPOWER"},
	{"Autos", "MARUTI M&M TMPV TMCV EICHERMOT BAJAJ-AUTO HEROMOTOCO TVSMOTOR BOSCHLTD MOTHERSON HYUNDAI"},
	{"Healthcare", "SUNPHARMA CIPLA DRREDDY APOLLOHOSP DIVISLAB TORNTPHARM ZYDUSLIFE LUPIN"},
	{"Materials", "ULTRACEMCO ASIANPAINT JSWSTEEL TATASTEEL GRASIM HINDALCO VEDL PIDILITIND AMBUJACEM SHREECEM JINDALSTEL"},
	{"Utilities", "NTPC POWERGRID ADANIPOWER ADANIGREEN TATAPOWER"},
	{"Real estate", "DLF LODHA"},
}

// NSETicker is one stock in the India screener's list.
type NSETicker struct{ Ticker, Sector string }

// NSETickers is the India screener's list, in sector order.
var NSETickers = func() []NSETicker {
	var out []NSETicker
	for _, s := range nseSectors {
		for _, t := range strings.Split(s[1], " ") {
			out = append(out, NSETicker{t, s[0]})
		}
	}
	return out
}()

// sparkRow is one quote from Yahoo's spark endpoint.
type sparkRow struct {
	Yahoo     string  `json:"yahoo"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	ChangePct float64 `json:"changePct"`
	Volume    float64 `json:"volume"`
}

func parseSpark(raw []byte) []sparkRow {
	var j struct {
		Spark struct {
			Result []struct {
				Symbol   string `json:"symbol"`
				Response []struct {
					Meta *struct {
						RegularMarketPrice         *float64 `json:"regularMarketPrice"`
						RegularMarketChangePercent *float64 `json:"regularMarketChangePercent"`
						RegularMarketVolume        float64  `json:"regularMarketVolume"`
						LongName                   string   `json:"longName"`
						ShortName                  string   `json:"shortName"`
					} `json:"meta"`
				} `json:"response"`
			} `json:"result"`
		} `json:"spark"`
	}
	if json.Unmarshal(raw, &j) != nil {
		return nil
	}
	var out []sparkRow
	for _, r := range j.Spark.Result {
		if len(r.Response) == 0 || r.Response[0].Meta == nil {
			continue
		}
		m := r.Response[0].Meta
		if m.RegularMarketPrice == nil || *m.RegularMarketPrice == 0 || math.IsNaN(*m.RegularMarketPrice) {
			continue
		}
		name := m.LongName
		if name == "" {
			name = m.ShortName
		}
		chg := 0.0
		if m.RegularMarketChangePercent != nil {
			chg = *m.RegularMarketChangePercent
		}
		out = append(out, sparkRow{r.Symbol, name, *m.RegularMarketPrice, chg, m.RegularMarketVolume})
	}
	return out
}

// IndiaRow is one row of the India screener.
type IndiaRow struct {
	Ticker    string  `json:"ticker"`
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	Price     jsonx.F `json:"price"`
	ChangePct jsonx.F `json:"changePct"`
	Volume    jsonx.F `json:"volume"`
	Sector    string  `json:"sector"`
	Live      bool    `json:"live"`
}

// IndiaScreener is the Nifty 100 with live prices from Yahoo.
func IndiaScreener(ctx context.Context) ([]IndiaRow, error) {
	ctx = orPriority(detach(ctx), PriorityScreener)
	if !YahooAvailable() {
		return nil, errors.New("Yahoo is rate limiting this connection, so Indian stocks are back in a few minutes")
	}
	return cached("screener:india", time.Minute, func() ([]IndiaRow, error) {
		sector := make(map[string]string, len(NSETickers))
		syms := make([]string, 0, len(NSETickers))
		for _, r := range NSETickers {
			k := r.Ticker + ".NS"
			if _, dup := sector[k]; !dup {
				syms = append(syms, k)
			}
			sector[k] = r.Sector
		}
		var chunks [][]string
		for i := 0; i < len(syms); i += 20 {
			chunks = append(chunks, syms[i:min(i+20, len(syms))])
		}
		parts := make([][]byte, len(chunks))
		errs := make([]error, len(chunks))
		var wg sync.WaitGroup
		for i, c := range chunks {
			wg.Go(func() {
				enc := make([]string, len(c))
				for k, s := range c {
					enc[k] = encodeURIComponent(s)
				}
				parts[i], errs[i] = getRaw(ctx, "https://query1.finance.yahoo.com/v7/finance/spark?symbols="+
					strings.Join(enc, ",")+"&range=1d&interval=1d", yahooHeaders)
			})
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				yahooFailed(err)
				mark("yahoo", false, err)
				return nil, err
			}
		}
		mark("yahoo", true, nil)
		out := []IndiaRow{}
		for _, p := range parts {
			for _, r := range parseSpark(p) {
				out = append(out, IndiaRow{
					Ticker:    strings.TrimSuffix(r.Yahoo, ".NS"),
					Symbol:    "YAHOO:" + r.Yahoo,
					Name:      r.Name,
					Price:     jsonx.F(r.Price),
					ChangePct: jsonx.F(r.ChangePct),
					Volume:    jsonx.F(r.Volume),
					Sector:    sector[r.Yahoo],
					Live:      true,
				})
			}
		}
		return out, nil
	})
}

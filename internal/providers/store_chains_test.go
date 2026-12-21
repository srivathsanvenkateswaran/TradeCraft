package providers

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/series"
)

// A market for every source the store keeps: each answers as its recorded replies do (history_test.go's
// fakes), with a bar every interval from a symbol's first one up to the forming one, and prices that move
// with the time, so that a bar in the wrong place shows.

// youngAge is how many intervals ago YOUNG was first traded (a test moves it to try each weekday).
var youngAge int64 = 700

// marketBorn is when each fake symbol was first traded: most long ago, YOUNG lately.
func marketBorn(symbol string, step int64) int64 {
	now := time.Now().Unix()
	if strings.Contains(symbol, "YOUNG") {
		return (now - youngAge*step) / step * step
	}
	return (now - 30*365*day) / day * day
}

// stockBorn is a stock's first trading day as Yahoo's firstTradeDate gives it: its first bar, never a
// weekend, on which the fake market sends no day.
func stockBorn(symbol string, step int64) int64 {
	born := marketBorn(symbol, step)
	for step == day && !weekday(born) {
		born += day
	}
	return born
}

func marketPrice(at int64) (o, h, l, c float64) {
	base := 100 + float64(at/60%9973)/10
	return base, base + 2, base - 1, base + 0.5
}

// weekday is whether the day at t is one a stock market trades on.
func weekday(t int64) bool {
	d := time.Unix(t, 0).UTC().Weekday()
	return d != time.Saturday && d != time.Sunday
}

// marketBars is the fake symbol's bars of step in [from, to], oldest first; stocks' days skip weekends.
// marketRows counts the bars the fake market sent.
var marketRows atomic.Int64

func marketBars(symbol string, step, from, to int64, stock bool) (out []int64) {
	if step == 0 {
		panic("an interval the fake market doesn't know")
	}
	defer func() { marketRows.Add(int64(len(out))) }()
	now := time.Now().Unix()
	to = min(to, now)
	born := marketBorn(symbol, step)
	for at := max(from, born) / step * step; at <= to; at += step {
		if at < born || at < from || stock && step == day && !weekday(at) {
			continue
		}
		out = append(out, at)
	}
	return out
}

var stepOf = map[string]int64{"1s": 1, "1m": 60, "1": 60, "M1": 60, "3m": 180, "3": 180, "5m": 300, "5": 300, "M5": 300,
	"15m": 900, "15": 900, "M15": 900, "30m": 1800, "30": 1800, "M30": 1800, "1h": hour, "60": hour, "60m": hour, "H1": hour,
	"2h": 2 * hour, "120": 2 * hour, "4h": 4 * hour, "240": 4 * hour, "H4": 4 * hour, "6h": 6 * hour, "360": 6 * hour,
	"8h": 8 * hour, "12h": 12 * hour, "720": 12 * hour, "1d": day, "D": day, "1D": day, "3d": 3 * day,
	"1w": 7 * day, "1wk": 7 * day, "W": 7 * day, "1M": 30 * day, "1mo": 30 * day}

func price4(at int64) []string {
	o, h, l, c := marketPrice(at)
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	return []string{f(o), f(h), f(l), f(c)}
}

func fakeMarket(r *http.Request) (*http.Response, error) {
	q := r.URL.Query()
	now := time.Now().Unix()
	switch {
	case strings.HasSuffix(r.URL.Path, "/klines"): // Binance, its mirror, Binance.US and Binance futures
		step := stepOf[q.Get("interval")]
		n, _ := strconv.Atoi(q.Get("limit"))
		end := now
		if e := q.Get("endTime"); e != "" {
			ms, _ := strconv.ParseInt(e, 10, 64)
			end = floorDiv(ms, 1000)
		}
		ts := marketBars(q.Get("symbol"), step, end-int64(n)*step, end, false)
		ts = ts[max(0, len(ts)-n):]
		rows := [][]any{}
		for _, at := range ts {
			p := price4(at)
			rows = append(rows, []any{at * 1000, p[0], p[1], p[2], p[3], "10"})
		}
		return jsonResp(r, 200, rows), nil
	case r.URL.Host == "api.bybit.com":
		step := stepOf[q.Get("interval")]
		n, _ := strconv.Atoi(q.Get("limit"))
		end := now
		if e := q.Get("end"); e != "" {
			ms, _ := strconv.ParseInt(e, 10, 64)
			end = floorDiv(ms, 1000)
		}
		ts := marketBars(q.Get("symbol"), step, end-int64(n)*step, end, false)
		ts = ts[max(0, len(ts)-n):]
		list := [][]string{}
		for i := len(ts) - 1; i >= 0; i-- {
			p := price4(ts[i])
			list = append(list, append(append([]string{strconv.FormatInt(ts[i]*1000, 10)}, p...), "10", "15"))
		}
		return jsonResp(r, 200, map[string]any{"retCode": 0, "retMsg": "OK", "result": map[string]any{"list": list}}), nil
	case r.URL.Host == "api.exchange.coinbase.com":
		g, _ := strconv.ParseInt(q.Get("granularity"), 10, 64)
		end, _ := time.Parse(time.RFC3339, q.Get("end"))
		start, _ := time.Parse(time.RFC3339, q.Get("start"))
		product := strings.Split(strings.TrimPrefix(r.URL.Path, "/products/"), "/")[0]
		ts := marketBars(product, g, start.Unix(), end.Unix(), false)
		rows := [][6]float64{}
		for i := len(ts) - 1; i >= 0; i-- {
			o, h, l, c := marketPrice(ts[i])
			rows = append(rows, [6]float64{float64(ts[i]), l, h, o, c, 10})
		}
		return jsonResp(r, 200, rows), nil
	case r.URL.Host == "api-fxpractice.oanda.com":
		step := stepOf[q.Get("granularity")]
		n, _ := strconv.Atoi(q.Get("count"))
		end := now
		if q.Get("to") != "" {
			to, _ := time.Parse(time.RFC3339, q.Get("to"))
			end = to.Unix()
		}
		instrument := strings.Split(strings.TrimPrefix(r.URL.Path, "/v3/instruments/"), "/")[0]
		ts := marketBars(instrument, step, end-int64(n+n/2+5)*step, end, false)
		ts = ts[max(0, len(ts)-n):]
		var rows []map[string]any
		for _, at := range ts {
			p := price4(at)
			rows = append(rows, map[string]any{"time": time.Unix(at, 0).UTC().Format(time.RFC3339Nano), "volume": 5, "complete": at+step <= now,
				"mid": map[string]string{"o": p[0], "h": p[1], "l": p[2], "c": p[3]}})
		}
		return jsonResp(r, 200, map[string]any{"candles": rows}), nil
	case strings.HasPrefix(r.URL.Path, "/v8/finance/chart/"):
		symbol := strings.TrimPrefix(r.URL.Path, "/v8/finance/chart/")
		step := stepOf[q.Get("interval")]
		p1, _ := strconv.ParseInt(q.Get("period1"), 10, 64)
		p2, _ := strconv.ParseInt(q.Get("period2"), 10, 64)
		if rg := q.Get("range"); strings.HasSuffix(rg, "y") {
			years, _ := strconv.Atoi(strings.TrimSuffix(rg, "y"))
			p1, p2 = time.Now().AddDate(-years, 0, 0).Unix(), now+1
		} else if strings.HasSuffix(rg, "d") {
			days, _ := strconv.Atoi(strings.TrimSuffix(rg, "d"))
			p1, p2 = now-int64(days)*day, now+1
		}
		born := stockBorn(symbol, step)
		if p2 < born {
			return jsonResp(r, 400, map[string]any{"chart": map[string]any{"result": nil, "error": map[string]any{
				"code": "Bad Request", "description": "Data doesn't exist for startDate = 1, endDate = 2"}}}), nil
		}
		ts := marketBars(symbol, step, p1, p2-1, true)
		var o, h, l, c, v []any
		for _, at := range ts {
			a, b, d, e := marketPrice(at)
			o, h, l, c, v = append(o, a), append(h, b), append(l, d), append(c, e), append(v, 10)
		}
		quote := map[string]any{"open": o, "high": h, "low": l, "close": c, "volume": v}
		res := map[string]any{"meta": map[string]any{"gmtoffset": 0, "firstTradeDate": born}, "timestamp": ts,
			"indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
	}
	return status(r, 404, "not mocked"), nil
}

// TestTheStoreChangesNoChart loads each chain's charts and pages before a time with the store and without:
// the first load, which fills the store, the second, which reads it, and pages older than what is stored
// and within it. Each is the same series, with the same Reached.
func TestTheStoreChangesNoChart(t *testing.T) {
	allowLonger(t, 5*time.Minute) // about a minute under -race on a laptop
	freshBinance(t)
	st := withBarStore(t, nil)
	cases := []struct {
		keys    []string
		symbol  string
		tfs     []string
		limit   int
		storeAs string // a source the store should have bars of afterwards
		// market, when set, is the fake market for the case: a source down, resting or switching hosts.
		market func(h func(*http.Request) (*http.Response, error)) func(*http.Request) (*http.Response, error)
		noSave bool // the second load needn't ask for less (a stand-in's, a switch between hosts)
	}{
		{nil, "BINANCE:BTCUSDT", []string{"1h", "2h", "1D", "3D", "4h"}, 1500, "binance", nil, false},
		{nil, "BINANCE:YOUNGUSDT", []string{"1h", "1D"}, 1000, "binance", nil, false},
		{nil, "BINANCE:BTCUSDT.P", []string{"1h", "1D"}, 1500, "binance-futures", nil, false},
		{nil, "BYBIT:BTCUSDT.P", []string{"1h", "1D"}, 1500, "bybit", nil, false},
		{nil, "BYBIT:YOUNGUSDT.P", []string{"1h"}, 1000, "bybit", nil, false},
		{nil, "COINBASE:BTC-USD", []string{"1h", "2h", "1D"}, 1000, "coinbase", nil, false},
		{nil, "COINBASE:YOUNG-USD", []string{"1h"}, 1000, "coinbase", nil, false},
		{[]string{"oanda"}, "OANDA:EUR_USD", []string{"1h", "1D", "2h"}, 1500, "oanda", nil, false},
		{[]string{"oanda"}, "FX:GBPUSD", []string{"1D"}, 1000, "oanda", nil, false},
		{nil, "FX:EURUSD", []string{"1D", "1h"}, 1000, "yahoo", nil, false},
		{nil, "US:AAPL", []string{"1D", "2D", "1W"}, 1500, "yahoo", nil, false},
		{nil, "YAHOO:^GSPC", []string{"1D"}, 3000, "yahoo", nil, false},
		{nil, "YAHOO:YOUNG", []string{"1D"}, 1500, "yahoo", nil, false},
		// Within the minute and the second.
		{nil, "BINANCE:ETHUSDT", []string{"1m", "1s", "5m"}, 1500, "binance", nil, false},
		{nil, "COINBASE:ETH-USD", []string{"1m"}, 1000, "coinbase", nil, false},
		{nil, "BYBIT:ETHUSDT.P", []string{"1m"}, 1000, "bybit", nil, false},
		// Stand-ins: Coinbase's BTC-USD while Binance is down, Yahoo's gold and CME futures.
		{nil, "BINANCE:BTCUSD", []string{"1h", "1D"}, 1000, "coinbase BTC-USD", binanceDown, true},
		{nil, "FX:XAUUSD", []string{"1D", "1h"}, 1000, "", nil, true},
		{nil, "CME:NQ1!", []string{"1D"}, 1000, "yahoo NQ=F", nil, false},
		{nil, "NSE:RELIANCE", []string{"1D"}, 1000, "yahoo RELIANCE.NS", nil, false},
		// Binance.US answers, then binance.com; Yahoo rests and the next source serves.
		{nil, "BINANCE:SOLUSDT", []string{"1h"}, 1000, "", hostSwitch(), true},
		{nil, "US:MSFT", []string{"1D"}, 1000, "", yahooResting, true},
	}
	var total [2]int // the second loads' requests, with the store and without
	defer func() { t.Logf("second loads: %d bars sent with the store, %d without", total[0], total[1]) }()
	for _, c := range cases {
		if c.keys != nil {
			feedKeysFile(t, c.keys...)
		} else {
			writeFeeds(t, nil)
		}
		for _, tf := range c.tfs {
			resetState()
			if c.market != nil {
				setHandler(c.market(fakeMarket))
			} else {
				setHandler(fakeMarket)
			}
			s, err := Resolve(t.Context(), c.symbol)
			if err != nil {
				t.Fatal(err)
			}
			step := series.MustParseTf(tf).Seconds
			name := c.symbol + " " + tf
			same := func(what string, end int64, limit int) (asked, without int) {
				t.Helper()
				for try := 0; ; try++ {
					SetStore(st)
					marketRows.Store(0)
					got, err1 := loadCandles(t.Context(), s, tf, limit, end)
					asked = int(marketRows.Load())
					FlushStore()
					SetStore(nil)
					marketRows.Store(0)
					want, err2 := loadCandles(t.Context(), s, tf, limit, end)
					without = int(marketRows.Load())
					SetStore(st)
					if (err1 == nil) != (err2 == nil) {
						t.Fatalf("%s, %s: %v, without the store %v", name, what, err1, err2)
					}
					if try == 0 && len(got.Candles) > 0 && len(want.Candles) > 0 && got.Candles[len(got.Candles)-1] != want.Candles[len(want.Candles)-1] {
						// A new bar opened between the two: the last bar is another, or, for an interval made of
						// shorter bars (2h from 1h), the same one with an hour more in it.
						continue
					}
					sameBars(t, name+", "+what, got.Candles, want.Candles)
					if got.Reached != want.Reached || got.Provider != want.Provider || got.Late != want.Late || fmt.Sprint(got.Freshness) != fmt.Sprint(want.Freshness) {
						t.Fatalf("%s, %s: Reached %v, %s, late %d, %+v; without the store %v, %s, %d, %+v", name, what,
							got.Reached, got.Provider, got.Late, got.Freshness, want.Reached, want.Provider, want.Late, want.Freshness)
					}
					return asked, without
				}
			}
			same("the first load", 0, c.limit)
			asked, without := same("the second load", 0, c.limit)
			// Binance's 2h and 4h bars are its own (its 3D ones are built from the kept days), Yahoo's weekly and
			// hourly ones aren't kept, and Coinbase never says where a symbol begins.
			kept := !slices.Contains([]string{"4h", "1W"}, tf) && !(c.symbol == "FX:EURUSD" && tf == "1h") &&
				!(strings.HasPrefix(c.symbol, "BINANCE:") && tf == "2h") && c.symbol != "COINBASE:YOUNG-USD"
			kept = kept && !c.noSave && !strings.HasSuffix(tf, "5m") && !(strings.HasPrefix(c.symbol, "FX:XAU") && tf == "1h")
			if c.noSave {
				// nothing to say of the requests
			} else if kept && asked >= without || !kept && asked != without {
				t.Errorf("%s: the second load had %d bars sent, without the store %d", name, asked, without)
			}
			total[0], total[1] = total[0]+asked, total[1]+without
			same("a smaller load", 0, c.limit/3)
			now := time.Now().Unix()
			same("a page within the stored bars", (now-int64(c.limit/2)*step)/step*step, 300)
			same("a page before them", (now-int64(c.limit*3)*step)/step*step, 500)
			same("that page again", (now-int64(c.limit*3)*step)/step*step, 500)
			same("a page that ends in the store", (now-int64(c.limit*3+200)*step)/step*step, 500)
			same("the load again", 0, c.limit)
		}
		if c.storeAs == "" {
			continue
		}
		if f := stored(t, st, dailyKey(c.storeAs, c.symbol, c.tfs[0])); len(f.Bars) == 0 {
			t.Errorf("%s: nothing stored under %s", c.symbol, c.storeAs)
		}
	}
}

// dailyKey is the store's 1D key of a symbol at source, as its links ask for it (store_chains_test's symbols).
func dailyKey(source, symbol, interval string) barstore.Key {
	if src, sym, ok := strings.Cut(source, " "); ok {
		return barstore.Key{Source: src, Symbol: sym, Interval: interval}
	}
	_, t, _ := strings.Cut(symbol, ":")
	switch source {
	case "binance-futures", "bybit":
		t = strings.TrimSuffix(t, ".P")
	case "oanda":
		if !strings.Contains(t, "_") {
			t = t[:3] + "_" + t[3:]
		}
	case "yahoo":
		if strings.HasPrefix(symbol, "FX:") {
			t += "=X"
		}
	}
	return barstore.Key{Source: source, Symbol: t, Interval: interval}
}

// binanceDown is a market where none of Binance's hosts answers.
func binanceDown(h func(*http.Request) (*http.Response, error)) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Host, "binance-") {
			return status(r, 500, "{}"), nil
		}
		return h(r)
	}
}

// hostSwitch is a market where only Binance.US answers Binance's first few requests, and binance.com after.
func hostSwitch() func(h func(*http.Request) (*http.Response, error)) func(*http.Request) (*http.Response, error) {
	var n atomic.Int32
	return func(h func(*http.Request) (*http.Response, error)) func(*http.Request) (*http.Response, error) {
		return func(r *http.Request) (*http.Response, error) {
			if !strings.HasPrefix(r.URL.Host, "binance-") {
				return h(r)
			}
			us := r.URL.Host == "binance-c.test"
			if early := n.Add(1) <= 12; early != us {
				return status(r, 451, "{}"), nil
			}
			return h(r)
		}
	}
}

// yahooResting is a market where Yahoo answers 429, so it rests and the next source serves.
func yahooResting(h func(*http.Request) (*http.Response, error)) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Path, "/v8/finance/chart/") {
			return status(r, 429, "{}"), nil
		}
		return h(r)
	}
}

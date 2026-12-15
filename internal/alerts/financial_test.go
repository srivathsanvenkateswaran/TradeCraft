package alerts_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/hub"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

func hubUpdate(b series.Candle) hub.Update { return hub.Update{Bars: []series.Candle{b}} }

// fakeMarket is a recorded source of company data.
type fakeMarket struct {
	listings map[string]alerts.Listing
	metrics  map[string][]alerts.MetricPoint // by symbol|metric|period
	earnings map[string][]alerts.Earnings
}

func (k *fakeMarket) Listing(_ context.Context, symbol string) (alerts.Listing, error) {
	l, ok := k.listings[symbol]
	if !ok {
		return alerts.Listing{}, errors.New("not found")
	}
	return l, nil
}

func (k *fakeMarket) MetricSeries(_ context.Context, symbol, metric, period string) ([]alerts.MetricPoint, error) {
	p, ok := k.metrics[symbol+"|"+metric+"|"+period]
	if !ok {
		return nil, fmt.Errorf("%s has no %s", symbol, metric)
	}
	return p, nil
}

func (k *fakeMarket) Earnings(_ context.Context, symbol string, from, to time.Time) ([]alerts.Earnings, error) {
	var out []alerts.Earnings
	for _, e := range k.earnings[symbol] {
		if !e.Time.Before(from) && !e.Time.After(to) {
			out = append(out, e)
		}
	}
	return out, nil
}

func newMarket() *fakeMarket {
	return &fakeMarket{
		listings: map[string]alerts.Listing{
			"US:AAPL": {Exchange: "NASDAQ", Type: "stock"}, "US:KO": {Exchange: "NYSE", Type: "stock"},
			"NSE:INFY": {Exchange: "NSE", Type: "stock"}, "BINANCE:BTCUSDT": {Exchange: "BINANCE", Type: "crypto"},
		},
		metrics: map[string][]alerts.MetricPoint{}, earnings: map[string][]alerts.Earnings{},
	}
}

func TestAValuationMetricOperand(t *testing.T) {
	m := setup(t)
	k := newMarket()
	m.UseMarket(k)
	bars := daily(150, 151, 152, 153, 154, 155)
	on(m, bars)
	// P/E is the close over the trailing EPS: 150/8 = 18.75 up to 154/8 = 19.25, then 155/7 = 22.1 at the report.
	k.metrics["US:AAPL|earnings_per_share_diluted|TTM"] = []alerts.MetricPoint{{Time: bars[0].Time - 86400, Value: 8}, {Time: bars[5].Time, Value: 7}}
	a := add(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"price_earnings","period":"TTM"},"op":"crossesAbove","right":20}`)
	evaluate(t, m)
	fired := firedFor(m, a)
	if len(fired) != 1 {
		t.Fatalf("fired %d times on the report that crossed; error %v", len(fired), get(m, "error"))
	}
	if v, _ := fired[0].Get("barTime"); v != float64(bars[5].Time) {
		t.Errorf("barTime %v", v)
	}
	// Before that report it was 19: no crossing.
	m2 := setup(t)
	m2.UseMarket(k)
	on(m2, bars[:5])
	b := add(t, m2, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"price_earnings","period":"TTM"},"op":"crossesAbove","right":20}`)
	evaluate(t, m2)
	if len(firedFor(m2, b)) != 0 {
		t.Error("fired before the report that crossed")
	}
	// A symbol without the metric is an error on the alert.
	k.metrics = map[string][]alerts.MetricPoint{}
	m3 := setup(t)
	m3.UseMarket(k)
	on(m3, bars)
	add(t, m3, `{"symbol":"US:KO","tf":"1D","left":{"financial":"price_earnings","period":"TTM"},"op":">","right":20}`)
	evaluate(t, m3)
	if e := backtest.String(get(m3, "error")); !strings.Contains(e, "price_earnings") {
		t.Errorf("error %q", e)
	}
}

func TestAFinancialOperandRefusesOtherMetrics(t *testing.T) {
	m := setup(t)
	m.UseMarket(newMarket())
	refused(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"total_revenue","period":"FQ"},"op":">","right":1}`, "valuation")
	refused(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"eps","period":"FQ"},"op":">","right":1}`, "valuation")
	refused(t, m, `{"symbol":"BINANCE:BTCUSDT","tf":"1D","left":{"financial":"market_cap","period":"FQ"},"op":">","right":1}`, "stocks")
	refused(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"market_cap","period":"weekly"},"op":">","right":1}`, "FQ, FY or TTM")
	add(t, m, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"market_cap","period":"FQ"},"op":">","right":1}`)
	// Without a source of company data, nothing can be checked.
	m2 := setup(t)
	refused(t, m2, `{"symbol":"US:AAPL","tf":"1D","left":{"financial":"market_cap","period":"FQ"},"op":">","right":1}`, "company data")
}

func f(v float64) *float64 { return &v }

func TestAnEarningsAlert(t *testing.T) {
	report := time.Date(2027, 1, 28, 21, 0, 0, 0, time.UTC)
	cases := []struct {
		figure, when string
		value        float64
		est, actual  float64
		fires        bool
	}{
		{"eps", "beats", 5, 1.00, 1.06, true},
		{"eps", "beats", 5, 1.00, 1.04, false},
		{"eps", "misses", 5, 1.00, 0.94, true},
		{"eps", "misses", 5, 1.00, 0.96, false},
		{"eps", "published", 0, 1.00, 1.00, true},
		{"eps", "greater", 1.5, 1.00, 1.6, true},
		{"eps", "greater", 1.5, 1.00, 1.4, false},
		{"eps", "less", 1.5, 1.00, 1.4, true},
		{"revenue", "beats", 5, 100e9, 106e9, true},
		{"revenue", "beats", 5, 100e9, 104e9, false},
		{"revenue", "misses", 5, 100e9, 94e9, true},
		{"revenue", "published", 0, 100e9, 50e9, true},
		{"revenue", "greater", 90e9, 100e9, 95e9, true},
		{"revenue", "less", 90e9, 100e9, 95e9, false},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s %s %v at %v", c.figure, c.when, c.value, c.actual), func(t *testing.T) {
			m := setup(t)
			k := newMarket()
			m.UseMarket(k)
			move := at(m, report.Add(-48*time.Hour))
			a := add(t, m, fmt.Sprintf(`{"symbol":"US:AAPL","conditions":[{"figure":%q,"when":%q,"value":%v}],"expires":"nextReport"}`, c.figure, c.when, c.value))
			evaluate(t, m)
			if len(firedFor(m, a)) != 0 {
				t.Fatal("fired before the report")
			}
			row := alerts.Earnings{Time: report}
			if c.figure == "eps" {
				row.EPSEstimate, row.EPSActual = f(c.est), f(c.actual)
			} else {
				row.RevenueEstimate, row.RevenueActual = f(c.est), f(c.actual)
			}
			k.earnings["US:AAPL"] = []alerts.Earnings{row}
			move(72 * time.Hour)
			evaluate(t, m)
			n := 0
			for _, e := range firedFor(m, a) {
				if e.Has("price") {
					n++
				}
			}
			if (n == 1) != c.fires || n > 1 {
				t.Errorf("fired %d times", n)
			}
			if get(m, "active") != false {
				t.Errorf("Next report: still on after the report (stopReason %v)", get(m, "stopReason"))
			}
		})
	}
	t.Run("open-ended stays on", func(t *testing.T) {
		m := setup(t)
		k := newMarket()
		m.UseMarket(k)
		at(m, report.Add(time.Hour))
		k.earnings["US:AAPL"] = []alerts.Earnings{{Time: report, EPSEstimate: f(1), EPSActual: f(2)}}
		os := `{"symbol":"US:AAPL","conditions":[{"figure":"eps","when":"published"}],"expires":null}`
		a := add(t, m, os)
		m.Now = func() time.Time { return report.Add(-time.Hour) }
		m.Update(id(a), obj(t, `{"createdAt":"2027-01-28T20:00:00.000Z"}`))
		m.Now = func() time.Time { return report.Add(time.Hour) }
		evaluate(t, m)
		evaluate(t, m)
		if n := len(firedFor(m, a)); n != 1 || get(m, "active") != true {
			t.Errorf("fired %d times, active %v", n, get(m, "active"))
		}
	})
	t.Run("refused", func(t *testing.T) {
		m := setup(t)
		m.UseMarket(newMarket())
		eps := `{"figure":"eps","when":"beats","value":5}`
		refused(t, m, `{"symbol":"US:AAPL","conditions":[`+eps+`,{"left":"close","op":">","right":1}]}`, "alone")
		refused(t, m, `{"watchlist":"L","conditions":[`+eps+`],"expires":"2027-03-01T00:00:00.000Z"}`, "watchlist")
		refused(t, m, `{"symbol":"NSE:INFY","conditions":[`+eps+`]}`, "NYSE, NASDAQ and AMEX")
		refused(t, m, `{"symbol":"US:AAPL","conditions":[`+eps+`],"expires":"2027-03-01T00:00:00.000Z"}`, "Next report")
		refused(t, m, `{"symbol":"US:AAPL","conditions":[{"figure":"eps","when":"often"}]}`, "when")
		add(t, m, `{"symbol":"US:KO","conditions":[`+eps+`]}`)
	})
}

func TestACompareSymbolOperand(t *testing.T) {
	m := setup(t)
	m.Candles = func(_ context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
		if symbol == "US:MSFT" {
			return daily(100, 100, 100), nil
		}
		return daily(98, 99, 101), nil
	}
	a := add(t, m, `{"symbol":"US:AAPL","tf":"1D","left":"close","op":"crossesAbove","right":{"symbol":"US:MSFT","field":"close"}}`)
	evaluate(t, m)
	if len(firedFor(m, a)) != 1 {
		t.Errorf("AAPL crossing MSFT's close: no fire; error %v", get(m, "error"))
	}
	// On the hub, the compare symbol is subscribed beside the alert's own.
	f, src := newFeed(), newBars(hourly(400, end, 90))
	src.set("US:MSFT", hourly(400, end, 100))
	ms := streamed(t, f, src, clock(end+60))
	b := add(t, ms, `{"symbol":"US:AAPL","tf":"1h","left":"close","op":"crossesAbove","right":{"symbol":"US:MSFT","field":"close"}}`)
	alerts.WaitOpen(ms)
	if got := strings.Join(f.live(), ","); got != "US:AAPL|1h,US:MSFT|1h" {
		t.Errorf("subscribed %s", got)
	}
	f.send("US:AAPL", "1h", hubUpdate(bar(end, 101)))
	if len(firedFor(ms, b)) != 1 {
		t.Errorf("on the hub: no fire; error %v", get(ms, "error"))
	}
}

func TestAnAlertOnADrawingFollowsIt(t *testing.T) {
	line := func(p float64) string {
		return fmt.Sprintf(`{"line":{"t1":1700000000,"p1":%v,"t2":1700086400,"p2":%v,"extend":"right"},"drawing":"d1"}`, p, p)
	}
	drawing := func(p float64) string {
		return fmt.Sprintf(`[{"id":"d1","type":"hline","points":[{"time":1700000000,"price":%v},{"time":1700086400,"price":%v}]}]`, p, p)
	}
	for _, where := range []string{"global", "layout", "chart"} {
		t.Run(where, func(t *testing.T) {
			m := setup(t)
			st, err := state.Open(store.DataDir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })
			m.UseState(st)
			put := func(p float64, draft bool) {
				t.Helper()
				var patch string
				switch where {
				case "global":
					patch = `{"drawings":{"X":` + drawing(p) + `}}`
				case "layout":
					l := `"drawings":{"X":` + drawing(p) + `}`
					if draft {
						l = `"drawings":{"X":` + drawing(1000) + `},"draft":{"drawings":{"X":` + drawing(p) + `}}`
					}
					patch = `{"layouts":{"A":{"name":"A","panes":[{"symbol":"X","tf":"1D"}],` + l + `}},"layoutId":"A"}`
				case "chart":
					l := `"panes":[{"symbol":"X","tf":"1D","drawings":` + drawing(p) + `}]`
					if draft {
						l = `"panes":[{"symbol":"X","tf":"1D","drawings":` + drawing(1000) + `}],"draft":{"panes":[{"symbol":"X","tf":"1D","drawings":` + drawing(p) + `}]}`
					}
					patch = `{"layouts":{"A":{"name":"A",` + l + `}},"layoutId":"A"}`
				}
				var parts map[string]json.RawMessage
				if err := json.Unmarshal([]byte(patch), &parts); err != nil {
					t.Fatal(err)
				}
				if err := st.Patch("http", parts); err != nil {
					t.Fatal(err)
				}
			}
			put(1000, false)
			on(m, daily(100, 101, 102))
			a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":`+line(1000)+`,"trigger":"oncePerMinute"}`)
			evaluate(t, m)
			if len(firedFor(m, a)) != 0 {
				t.Fatal("fired under the line")
			}
			if where != "global" {
				put(50, true) // moved in a draft that isn't saved: nothing changes
				evaluate(t, m)
				if len(firedFor(m, a)) != 0 {
					t.Error("an unsaved draft's move counted")
				}
			}
			put(50, false)
			evaluate(t, m)
			if len(firedFor(m, a)) != 1 {
				t.Errorf("the line moved under the price: no fire; error %v", get(m, "error"))
			}
			// Removed: the last line it had stays.
			st.Patch("http", map[string]json.RawMessage{"drawings": json.RawMessage(`{"X":[]}`), "layouts": json.RawMessage(`{"A":{"name":"A","panes":[{"symbol":"X","tf":"1D"}]}}`)})
			m.Now = func() time.Time { return time.Now().Add(2 * time.Minute) }
			evaluate(t, m)
			if len(firedFor(m, a)) != 2 {
				t.Errorf("a removed drawing: %d fires, error %v", len(firedFor(m, a)), get(m, "error"))
			}
		})
	}
}

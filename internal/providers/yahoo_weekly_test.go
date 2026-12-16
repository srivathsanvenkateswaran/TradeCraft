package providers

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// Yahoo answers interval=1wk with range=max with a bar a month, not a week: seen on 16 Dec 2026 for ^NSEI,
// RELIANCE.NS, EURUSD=X and ES=F, whose weekly charts were bars of 1 Jun, 1 Jul, 1 Aug and so on, 232 of them
// for ^NSEI's 19 years, while the same symbols asked with period1 and period2 came as 1,005 bars seven days
// apart, with tradingview.com's weeks (NIFTY from 30 Nov: 25,785.70, 26,150.55, 25,457.15, 25,698.90). A
// weekly chart asks with a window.
func TestYahooWeeklyChartAsksWithAWindow(t *testing.T) {
	resetState()
	born := int64(473385600) // 1 Jan 1985
	weeks := yahooChartAnswer(born, 7*day)
	months := yahooChartAnswer(born, 30*day)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if q := r.URL.Query(); q.Get("interval") == "1wk" && q.Get("range") == "max" {
			return months(r)
		}
		return weeks(r)
	})
	now := time.Now().Unix()
	ch, err := GetCandles(context.Background(), "YAHOO:^FTSE", "1W", 300)
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Candles) != 300 {
		t.Fatalf("%d bars, want 300", len(ch.Candles))
	}
	for i := 1; i < len(ch.Candles); i++ {
		if d := ch.Candles[i].Time - ch.Candles[i-1].Time; d != 7*day {
			t.Fatalf("bars %d and %d are %d days apart, want 7", i-1, i, d/day)
		}
	}
	if last := ch.Candles[len(ch.Candles)-1].Time; last < now-14*day {
		t.Errorf("the last bar is %d days old, want this week's or the one before", (now-last)/day)
	}
	urls := requestsTo("query1.finance.yahoo.com")
	if len(urls) != 1 || query(t, urls[0], "range") != "" || query(t, urls[0], "interval") != "1wk" ||
		query(t, urls[0], "period1") == "" || query(t, urls[0], "period2") == "" {
		t.Errorf("Yahoo requests %v, want one for interval=1wk with period1 and period2 and no range", urls)
	}
	// The other intervals keep their range.
	resetState()
	setHandler(yahooChartAnswer(born, day))
	if _, err := GetCandles(context.Background(), "YAHOO:^FTSE", "1D", 300); err != nil {
		t.Fatal(err)
	}
	if urls := requestsTo("query1.finance.yahoo.com"); len(urls) != 1 || query(t, urls[0], "range") != "20y" {
		t.Errorf("a daily chart's requests %v, want one with range=20y", urls)
	}
}

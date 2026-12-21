package providers

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/httpx"
)

// A chart goes before the desktop's live polls and the alert checker, whichever asked first.
func TestAChartGoesBeforeAlertsAndLive(t *testing.T) {
	registerLimited(t, "busy", Limit{Per: time.Second, N: 1})
	c := newFakeClock()
	l := newLimiter(nil, c)
	ctx := context.Background()
	if err := l.Wait(ctx, "busy", 1); err != nil {
		t.Fatal(err)
	}
	order := make(chan Priority, 3)
	for i, p := range []Priority{PriorityAlerts, PriorityLive, PriorityChart} {
		go func() {
			if err := l.Wait(WithPriority(ctx, p), "busy", 1); err != nil {
				t.Error(err)
			}
			order <- p
		}()
		eventually(t, "a waiter queueing", func() bool { return l.queued("busy") == i+1 })
	}
	var got []Priority
	for range 3 {
		c.Advance(time.Second)
		got = append(got, <-order)
	}
	if want := []Priority{PriorityChart, PriorityLive, PriorityAlerts}; !slices.Equal(got, want) {
		t.Fatalf("went %v, want %v", got, want)
	}
}

// A chart that joins a fetch an alert started, which the cache shares, raises the fetch to its own priority:
// it goes before a live poll that was waiting already.
func TestAJoinedChartRaisesTheFetch(t *testing.T) {
	resetState()
	c := newFakeClock()
	l := newLimiter(nil, c)
	old := ActiveLimiter()
	SetLimiter(l)
	defer SetLimiter(old)
	setHandler(baseHandler)
	ctx := context.Background()
	for range 8 { // Coinbase's second is spent
		if err := l.Wait(ctx, "coinbase", 1); err != nil {
			t.Fatal(err)
		}
	}
	alertDone := make(chan error, 1)
	go func() {
		_, err := GetCandles(WithPriority(ctx, PriorityAlerts), "COINBASE:BTC-USD", "1D", 10)
		alertDone <- err
	}()
	eventually(t, "the alert's fetch queueing", func() bool { return l.queued("coinbase") == 1 })
	liveDone := make(chan error, 1)
	go func() { liveDone <- l.Wait(WithPriority(ctx, PriorityLive), "coinbase", 1) }()
	eventually(t, "the live poll queueing", func() bool { return l.queued("coinbase") == 2 })
	chartDone := make(chan error, 1)
	go func() {
		_, err := GetCandles(ctx, "COINBASE:BTC-USD", "1D", 10)
		chartDone <- err
	}()
	// The chart has joined when the shared fetch's priority is the chart's.
	eventually(t, "the chart joining", func() bool {
		boxMu.Lock()
		defer boxMu.Unlock()
		for _, b := range boxes {
			if Priority(b.p.Load()) == PriorityChart {
				return true
			}
		}
		return false
	})
	c.Advance(125 * time.Millisecond) // one request's room
	if err := <-chartDone; err != nil {
		t.Fatalf("chart: %v", err)
	}
	if err := <-alertDone; err != nil {
		t.Fatalf("alert: %v", err)
	}
	select {
	case err := <-liveDone:
		t.Fatalf("the live poll went before the chart's fetch: %v", err)
	default:
	}
	c.Advance(125 * time.Millisecond)
	if err := <-liveDone; err != nil {
		t.Fatal(err)
	}
	setMode(map[string]any{})
}

// A raise counts from the moment it is made: a live poll whose turn comes before the raised waiter has run
// again still sees the raise and lets it go first (the gap TestAJoinedChartRaisesTheFetch once hung in).
func TestARaiseCountsBeforeTheRaisedWaiterRuns(t *testing.T) {
	registerLimited(t, "raised", Limit{Per: time.Second, N: 1})
	c := newFakeClock()
	l := newLimiter(nil, c)
	ctx := context.Background()
	if err := l.Wait(ctx, "raised", 1); err != nil {
		t.Fatal(err)
	}
	box := &priorityBox{}
	box.p.Store(int32(PriorityAlerts))
	alertDone := make(chan error, 1)
	go func() { alertDone <- l.Wait(context.WithValue(ctx, boxKey{}, box), "raised", 1) }()
	eventually(t, "the alert queueing", func() bool { return l.queued("raised") == 1 })
	liveDone := make(chan error, 1)
	go func() { liveDone <- l.Wait(WithPriority(ctx, PriorityLive), "raised", 1) }()
	eventually(t, "the live poll queueing", func() bool { return l.queued("raised") == 2 })
	box.p.Store(int32(PriorityChart)) // a chart joins; nobody is woken
	c.Advance(time.Second)
	select {
	case err := <-alertDone:
		if err != nil {
			t.Fatal(err)
		}
	case err := <-liveDone:
		t.Fatalf("the live poll went before the raised fetch: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("nobody went")
	}
	c.Advance(time.Second)
	select {
	case err := <-liveDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the live poll never went")
	}
}

// A Yahoo 429 that says to wait an hour rests it an hour, not ten minutes.
func TestYahooKeepsALongerRetryAfter(t *testing.T) {
	resetState()
	defer resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		res := status(r, 429, "Too Many Requests")
		res.Header.Set("Retry-After", "3600")
		return res, nil
	})
	if _, err := yahooCandles(context.Background(), "^FTSE", "1D", 10, false, 0); err == nil {
		t.Fatal("no error from a 429")
	}
	r, ok := restOfSource("yahoo")
	if !ok || r.Until.Before(time.Now().Add(59*time.Minute)) {
		t.Fatalf("resting %+v %v, want an hour", r, ok)
	}
}

func TestFuturesKlinesWeighByLimit(t *testing.T) {
	for _, c := range []struct {
		limit string
		want  int
	}{{"50", 1}, {"200", 2}, {"1000", 5}, {"1500", 10}} {
		u, _ := url.Parse("https://fapi.binance.com/fapi/v1/klines?symbol=BTCUSDT&interval=1d&limit=" + c.limit)
		if got := weightOf("binance-futures", &http.Request{URL: u}); got != c.want {
			t.Errorf("limit %s weighs %d, want %d", c.limit, got, c.want)
		}
	}
}

func TestABudgetNamesItsWindow(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		per  time.Duration
		want string
	}{
		{24 * time.Hour, "requests a day are used up; it counts again from 00:00 UTC on 16 December"},
		{30 * 24 * time.Hour, "requests a month are used up; it counts again from 00:00 UTC on 1 January"},
		{7 * 24 * time.Hour, "168h0m0s"},
	} {
		if err := budgetError("Tiingo", Limit{Per: c.per, N: 1000, Budget: true}, now); !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.per, err)
		}
	}
	_ = httpx.StatusOf
}

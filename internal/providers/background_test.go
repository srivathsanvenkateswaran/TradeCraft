package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/barstore"
)

// fakeTiingo answers Tiingo's daily prices with a weekday bar from startDate to today, and counts requests.
func fakeTiingo(t *testing.T, listed time.Time) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.tiingo.com" || !strings.HasPrefix(r.URL.Path, "/tiingo/daily/") {
			return status(r, 404, "not mocked"), nil
		}
		n.Add(1)
		from, err := time.Parse("2006-01-02", r.URL.Query().Get("startDate"))
		if err != nil {
			return status(r, 400, "no startDate"), nil
		}
		if from.Before(listed) {
			from = listed
		}
		var b strings.Builder
		b.WriteString("[")
		for d := from; d.Before(time.Now()); d = d.AddDate(0, 0, 1) {
			if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
				continue
			}
			if b.Len() > 1 {
				b.WriteString(",")
			}
			p := 100 + float64(d.Unix()/86400%500)
			fmt.Fprintf(&b, `{"date":"%sT00:00:00.000Z","open":%g,"high":%g,"low":%g,"close":%g,"volume":1000,"divCash":0,"splitFactor":1}`,
				d.Format("2006-01-02"), p, p+2, p-1, p+1)
		}
		b.WriteString("]")
		res := status(r, 200, b.String())
		res.Header.Set("Content-Type", "application/json")
		return res, nil
	})
	return &n
}

func TestBackgroundSourcesAreTheKeyedOnes(t *testing.T) {
	withKeys(t, testKeys{})
	if got := BackgroundSources(); len(got) != 0 {
		t.Fatalf("%d sources without keys", len(got))
	}
	withKeys(t, testKeys{"tiingo/token": madeUpKey})
	got := BackgroundSources()
	if len(got) != 1 || got[0].ID() != "tiingo" {
		t.Fatalf("sources %v", got)
	}
	writeFeeds(t, polygonOnly)
	if got := BackgroundSources(); len(got) != 2 || got[1].ID() != "massive" {
		t.Fatalf("with a Massive key too: %v", got)
	}
}

func TestWantedSymbolsAreFilled(t *testing.T) {
	withKeys(t, testKeys{"tiingo/token": madeUpKey})
	old := ActiveLimiter()
	SetLimiter(NewLimiter(nil))
	t.Cleanup(func() { SetLimiter(old) })
	listed := time.Date(1980, 12, 12, 0, 0, 0, 0, time.UTC)
	asked := fakeTiingo(t, listed)

	s, err := barstore.Open(t.TempDir(), barstore.DefaultCap, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	f := barstore.NewFiller(s, BackgroundSources())
	f.Start()
	defer f.Stop()
	f.Want("AAPL", "chart")

	k := barstore.Key{Source: "tiingo", Symbol: "AAPL", Interval: "1D"}
	now := time.Now()
	from := now.AddDate(-30, 0, 0).Unix()
	eventually5 := func(cond func() bool) bool {
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if cond() {
				return true
			}
		}
		return false
	}
	var found barstore.Found
	if !eventually5(func() bool {
		found, _ = s.Read(k, from, now.Unix())
		return len(found.Bars) > 7000
	}) {
		t.Fatalf("%d of AAPL's bars stored after %d requests", len(found.Bars), asked.Load())
	}
	// 30 years with no hole but the newest days, from one request.
	if n := len(found.Holes); n > 1 || n == 1 && found.Holes[0][0] < now.AddDate(0, 0, -5).Unix() {
		t.Fatalf("holes %v", found.Holes)
	}
	if asked.Load() != 1 {
		t.Fatalf("%d requests", asked.Load())
	}
	if c := found.Bars[0]; c.Time%86400 != 0 || c.Time < from {
		t.Fatalf("the first bar is at %d", c.Time)
	}
}

func TestFillStopsAtTheBudget(t *testing.T) {
	withKeys(t, testKeys{"tiingo/token": madeUpKey})
	old := ActiveLimiter()
	c := newFakeClock()
	SetLimiter(newLimiter(nil, c))
	t.Cleanup(func() { SetLimiter(old) })
	asked := fakeTiingo(t, time.Now().AddDate(0, -1, 0))
	src := BackgroundSources()[0]
	ctx := context.Background()
	from := time.Now().AddDate(0, 0, -10).Unix()
	// 50 an hour: a burst of 10 and 40 spread over the hour. Backfill never takes the last of the burst, so the
	// fill asks 9 at once and is then refused (ErrBusy) until the bucket has refilled, and the Filler tries later.
	n := 0
	for ; n < 60; n++ {
		if _, err := src.Daily(ctx, fmt.Sprintf("S%d", n), from, 0); err != nil {
			if !errors.Is(err, ErrBusy) {
				t.Fatalf("request %d: %v", n+1, err)
			}
			break
		}
	}
	if n != 9 || asked.Load() != 9 {
		t.Fatalf("%d asked, %d sent: want 9 at once", n, asked.Load())
	}
	// A chart may still take the last one.
	if err := ActiveLimiter().Wait(ctx, "tiingo", 1); err != nil {
		t.Fatalf("the chart: %v", err)
	}
	c.Advance(time.Hour)
	if _, err := src.Daily(ctx, "AFTER", from, 0); err != nil {
		t.Fatalf("an hour later: %v", err)
	}
}

// Tiingo keeps 200 of its month's 500 symbols for the charts' and watchlists' fills.
func TestTiingoKeepsRoomForCharts(t *testing.T) {
	defer SetLimiter(ActiveLimiter())
	u := memUsage()
	SetLimiter(NewLimiter(u))
	now := time.Now()
	for i := range 300 {
		u.addSymbol("tiingo", fmt.Sprintf("S%03d", i), now)
	}
	src := tiingoFill{}
	if src.Room("NEW", "screener") || src.Room("NEW", "backtest") {
		t.Fatal("the screener may spend the symbols kept for charts")
	}
	if !src.Room("NEW", "chart") || !src.Room("S001", "screener") {
		t.Fatal("a chart's symbol, or one already counted this month, has no room")
	}
}

// Tiingo's 404 is a symbol it doesn't have.
func TestTiingosNotFoundIsAnUnknownSymbol(t *testing.T) {
	resetState()
	withKeys(t, testKeys{"tiingo/token": madeUpKey})
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 404, `{"detail":"Not found."}`), nil })
	_, err := tiingoFill{}.Daily(t.Context(), "NOPE", 0, 0)
	if !errors.Is(err, barstore.ErrUnknownSymbol) {
		t.Fatalf("%v, want ErrUnknownSymbol", err)
	}
}

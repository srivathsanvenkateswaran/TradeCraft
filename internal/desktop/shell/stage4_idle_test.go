//go:build !js

package shell

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// stage4IdleMarket answers every panel at once, with a page of each.
type stage4IdleMarket struct{}

func (stage4IdleMarket) Details(context.Context, string) (market.Details, error) {
	return market.Details{}, nil
}
func (stage4IdleMarket) News(context.Context, market.NewsQuery) (market.NewsPage, error) {
	return market.NewsPage{Items: []market.NewsItem{{Title: "A headline", Source: "Wire", Time: testStart.Add(-time.Hour)}}}, nil
}
func (stage4IdleMarket) Calendar(context.Context, market.CalendarQuery) (market.CalendarPage, error) {
	return market.CalendarPage{Rows: []market.CalendarRow{{Time: testStart.Add(time.Hour), Symbol: "US:AAPL", Title: "Earnings"}}}, nil
}
func (stage4IdleMarket) Screen(context.Context, market.ScreenQuery) (market.ScreenPage, error) {
	return market.ScreenPage{Columns: []market.Column{{ID: "close", Title: "Price", Kind: "price"}},
		Rows: []market.ScreenRow{{Symbol: "US:AAPL", Values: map[string]float64{"close": 190}}}, Total: 1}, nil
}
func (stage4IdleMarket) Heatmap(context.Context, market.HeatmapQuery) (market.HeatmapPage, error) {
	return market.HeatmapPage{Tiles: []market.HeatTile{{Symbol: "US:AAPL", Size: 1, Change: 1}}}, nil
}
func (stage4IdleMarket) Metrics(context.Context, string) ([]market.Metric, error) { return nil, nil }
func (stage4IdleMarket) MetricSeries(context.Context, string, string, string) (market.MetricSeries, error) {
	return market.MetricSeries{}, nil
}
func (stage4IdleMarket) Financials(context.Context, string, string) (market.Financials, error) {
	return market.Financials{}, nil
}
func (stage4IdleMarket) Events(context.Context, string, int64, int64, []market.EventKind) ([]market.ChartEvent, error) {
	return nil, nil
}
func (stage4IdleMarket) Dividends(context.Context, string) ([]market.ChartEvent, error) {
	return nil, nil
}

// The desktop idle with each rail page open in turn (the side pages and the overlay's) and the bottom panel on
// the Trading tab, with alerts, a paper engine and every panel's data (overview, "Performance budgets": idle
// with every panel open, no frame but the clock's; PR 16's T71). Each page is let settle, and then ten idle
// minutes draw the clock's frames and no others: no panel polls the window, blinks or animates on its own.
func TestIdleWithEveryPanelAsksForNoFrames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, state.File), []byte(oneHourly), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := engine.NewWith(store, engine.Options{
		Feed: stillFeed{},
		Candles: func(context.Context, string, string, int) (series.Chart, error) {
			return series.Chart{Candles: []series.Candle{{Time: testStart.Unix() - 60, Open: 100, High: 100, Low: 100, Close: 100}}}, nil
		},
		Now: func() time.Time { return testStart },
	})
	t.Cleanup(func() { e.Stop(); store.Close() })
	ts := openShellOn(t, store, &memPrefs{}, image.Pt(1440, 900), 1, func(f *fakeData, c *Config) {
		f.bars = closedBars
		c.Trading = engineTrading{e}
		c.Alerts = &alertsFake{}
		c.Market = stage4IdleMarket{}
		c.Custom = &codeEdXFiles{files: map[string]string{"ribbon.js": codeEdXRibbon}}
	})
	waitForAll(t, ts)
	ts.settleTrading(t)
	ts.openBottom(tradingTab)
	ts.settle()
	if ts.bottomOpen() != tradingTab {
		t.Fatalf("the bottom panel is on %q", ts.bottomOpen())
	}
	var opened []string
	for _, r := range railPages.rows {
		p := r.v
		if p.Menu != nil || !p.shown(ts.Shell) {
			continue
		}
		ts.openRailPage(p.ID)
		// What the page asks for when it opens comes, and the frames it takes are drawn.
		deadline := time.Now().Add(5 * time.Second)
		for {
			ts.w.Frame()
			drained := true
			select {
			case <-ts.data.woke:
				drained = false
			case <-time.After(30 * time.Millisecond):
			}
			if drained || time.Now().After(deadline) {
				break
			}
		}
		ts.settle()
		frames, clock := ts.w.Frames(), clockFrames(ts.w, 10*time.Minute)
		ts.w.Advance(10 * time.Minute)
		if got := ts.w.Frames() - frames; got != clock {
			t.Errorf("%s open with the Trading panel: %d frames in ten idle minutes, want the clock's %d", p.ID, got, clock)
		}
		if len(ts.data.woke) > 0 {
			t.Errorf("%s open: the window was woken %d times while idle", p.ID, len(ts.data.woke))
			for len(ts.data.woke) > 0 {
				<-ts.data.woke
			}
		}
		opened = append(opened, p.ID)
	}
	if len(opened) < 6 { // the watchlist, Alerts, Object tree, Screeners, the editor and Calendars
		t.Errorf("only %v were opened", opened)
	}
	t.Logf("idle with %v open in turn, and the Trading panel", opened)
}

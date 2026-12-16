package shell

import (
	"errors"
	"image"
	"testing"
	"time"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// cmeDelayed is how current Yahoo's CME futures are, as the provider declares them.
var cmeDelayed = series.Freshness{Kind: series.Delayed, DelayMin: 10, Source: "Yahoo", Reason: "CME charges for live futures data", Fix: "massive"}

// freshShell is a shell on stateJSON whose bars are as current as by says for each symbol, with every chart
// loaded. A symbol by doesn't have says nothing.
func freshShell(t *testing.T, stateJSON string, by map[string]series.Freshness) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.freshBy, f.bars = by, closedBars
	})
	waitForAll(t, ts)
	return ts
}

// markOf is where sl's legend drew the extra with the id, in the window.
func (ts *testShell) markOf(t *testing.T, sl *slot, id string) image.Rectangle {
	t.Helper()
	r, ok := sl.chart.LegendExtra(id)
	if !ok {
		t.Fatalf("the legend has no %q", id)
	}
	return r.Add(sl.rect.Min)
}

// A delayed chart's legend has TradingView's data item after the symbol's title (measurements 32.1): 18 high,
// "10 min delayed" in #e65100 in the light theme, with our tooltip.
func TestTheBadgeInTheLegend(t *testing.T) {
	for _, c := range []struct {
		theme string
		col   string
	}{{"light", "#e65100"}, {"dark", "#ff9100"}} {
		ts := freshShell(t, `{"panes":[{"symbol":"CME:NQ1!","tf":"1h"}],"settings":{"theme":"`+c.theme+`"}}`,
			map[string]series.Freshness{"CME:NQ1!": cmeDelayed})
		r := ts.markOf(t, ts.slot, freshMark)
		if r.Dy() != 18 {
			t.Errorf("%s: the item is %d high, want 18", c.theme, r.Dy())
		}
		if row := ts.rect.Min.Y + 4; r.Min.Y < row || r.Max.Y > row+24 {
			t.Errorf("%s: the item at %v isn't in the legend's first row, from %d", c.theme, r, row)
		}
		marks := ts.badge.marks
		if len(marks) != 1 || marks[0].Text != "10 min delayed" || marks[0].Color != theme.Hex(c.col) || marks[0].Icon != nil {
			t.Fatalf("%s: the marks are %+v, want 10 min delayed in %s", c.theme, marks, c.col)
		}
		ts.w.Move(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
		ts.w.Advance(600 * time.Millisecond)
		want := "Delayed 10 minutes, from Yahoo: CME charges for live futures data. A key from Massive makes it live."
		if got := ts.chart.LegendTip(); got != "10 min delayed\n"+want {
			t.Errorf("%s: the tooltip is %q, want %q", c.theme, got, want)
		}
		if !shows(ts, want) || !shows(ts, "10 min delayed") {
			t.Errorf("%s: no tooltip with the item's word and the sentence is shown: %v", c.theme, ts.w.Texts())
		}
		ts.Close()
	}
}

// shows is whether the last frame's texts, put together, have the sentence: a tooltip breaks it into lines.
func shows(ts *testShell, sentence string) bool {
	for _, x := range ts.w.Texts() {
		if x.Text == sentence {
			return true
		}
	}
	return false
}

// A click on the data item opens Settings › Data at the provider whose key would make the data better.
func TestTheLinkOpensSettingsAtTheProvider(t *testing.T) {
	ts := freshShell(t, `{"panes":[{"symbol":"CME:NQ1!","tf":"1h"}]}`, map[string]series.Freshness{"CME:NQ1!": cmeDelayed})
	r := ts.markOf(t, ts.slot, freshMark)
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	ts.w.Frame()
	if ts.dataFocus != "massive" {
		t.Errorf("Settings › Data is to show %q, want massive", ts.dataFocus)
	}
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("the click didn't open Settings")
	}

	// With sources the dialog is on the Data section (datasettings.go), scrolled to the provider's row.
	ts = openTestShellWith(t, `{"panes":[{"symbol":"CME:NQ1!","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		f.fresh, f.bars = cmeDelayed, closedBars
		c.Sources = someSources()
	})
	waitForAll(t, ts)
	r = ts.markOf(t, ts.slot, freshMark)
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	ts.settleData(t)
	d := &ts.chartSettings
	if !d.dialog.IsOpen(&ts.host) || d.tabs.Labels[d.tabs.Selected] != "Data" {
		t.Fatalf("Settings is open: %v, on %q", d.dialog.IsOpen(&ts.host), d.tabs.Labels[d.tabs.Selected])
	}
	card := d.dialog.Rect()
	if row, ok := ts.sources.rowRect(ts.Shell, "massive"); !ok || row.Min.Y < card.Min.Y || row.Min.Y > card.Min.Y+200 {
		t.Errorf("Massive's row is at %v (%v) in the card %v", row, ok, card)
	}
}

// A live chart, one venue's live chart and a chart nobody said anything about have no data item.
func TestALiveChartHasNoBadge(t *testing.T) {
	for _, f := range []series.Freshness{{}, {Kind: series.Live, Source: "Binance"}, {Kind: series.LivePartial, Venue: "IEX", Source: "Alpaca"}} {
		ts := freshShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`, map[string]series.Freshness{"BINANCE:BTCUSDT": f})
		if r, ok := ts.chart.LegendExtra(freshMark); ok {
			t.Errorf("%q: the legend has a data item at %v", f.Kind, r)
		}
		if ts.fresh != f {
			t.Errorf("%q: the chart keeps %+v", f.Kind, ts.fresh)
		}
		ts.Close()
	}
}

// Each chart of a grid shows its own bars' freshness, and keeps it while its tab is hidden and after the
// bars are loaded again. A chart whose load fails, or whose next symbol is live, loses the item.
func TestEachChartHasItsOwnBadge(t *testing.T) {
	standIn := series.Freshness{Kind: series.StandIn, Source: "Coinbase", Reason: "Coinbase's BTC-USD stands in for BTCUSDT"}
	by := map[string]series.Freshness{"CME:NQ1!": cmeDelayed, "BINANCE:BTCUSDT": {Kind: series.Live, Source: "Binance"}, "BINANCE:ETHUSDT": standIn}
	ts := freshShell(t, `{"layout":"3v","panes":[{"symbol":"CME:NQ1!","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:ETHUSDT","tf":"1h"}]}`, by)
	if len(ts.slots) != 3 {
		t.Fatalf("%d charts", len(ts.slots))
	}
	words := func() [3]string {
		var out [3]string
		for i, sl := range ts.slots {
			if _, ok := sl.chart.LegendExtra(freshMark); ok {
				out[i] = sl.badge.marks[0].Text
			}
		}
		return out
	}
	if got := words(); got != [3]string{"10 min delayed", "", "Stand-in"} {
		t.Fatalf("the charts' data items are %q", got)
	}
	if tip := ts.slots[2].badge.marks[0].Tip; tip != "Stand-in\n"+pages.FreshTip(standIn) {
		t.Errorf("the stand-in's tooltip is %q", tip)
	}

	// Hidden and shown again, each chart loads its bars again under what it shows: the items stay.
	ts.SetHidden(true)
	ts.SetHidden(false)
	waitForAll(t, ts)
	if got := words(); got != [3]string{"10 min delayed", "", "Stand-in"} {
		t.Errorf("after the tab was hidden the items are %q", got)
	}

	// The source of the first chart's symbol becomes live (a key was added): the next load says so.
	ts.data.mu.Lock()
	ts.data.freshBy["CME:NQ1!"] = series.Freshness{Kind: series.Live, Source: "Massive"}
	ts.data.mu.Unlock()
	ts.within(ts.slots[0], func() { ts.load("CME:NQ1!", "1h", defaultBars) })
	waitForAll(t, ts)
	if got := words(); got != [3]string{"", "", "Stand-in"} {
		t.Errorf("after the first chart's live load the items are %q", got)
	}

	// A load that fails leaves a chart without bars, and without an item.
	quiet(t)
	ts.data.mu.Lock()
	ts.data.err = errors.New("no such symbol")
	ts.data.mu.Unlock()
	ts.within(ts.slots[2], func() { ts.load("BINANCE:NOPE", "1h", defaultBars) })
	for end := time.Now().Add(5 * time.Second); ts.slots[2].loadErr == nil; time.Sleep(time.Millisecond) {
		ts.w.Frame()
		if time.Now().After(end) {
			t.Fatal("the load didn't fail")
		}
	}
	ts.w.Frame()
	if got := words(); got != [3]string{"", "", ""} {
		t.Errorf("after the third chart's failed load the items are %q", got)
	}
}

// The watchlist's data-mode letter (measurements 6.1): after the symbol, 700 10px #ff9800 in both themes, with
// TradingView's tooltip for a delay and our sentence for the rest. A live row has none.
func TestTheLetterInTheWatchlist(t *testing.T) {
	standIn := series.Freshness{Kind: series.StandIn, Source: "Binance", Reason: "Binance's PAXGUSDT stands in for XAUUSD"}
	reply := func(syms []string) (map[string]Quote, error) {
		return map[string]Quote{
			"CME:NQ1!":        {Price: 21000, ChangePct: 0.5, Fresh: cmeDelayed},
			"FX:XAUUSD":       {Price: 2650, ChangePct: -0.2, Fresh: standIn},
			"BINANCE:BTCUSDT": {Price: 64000, ChangePct: 1, Fresh: series.Freshness{Kind: series.Live, Source: "Binance"}},
		}, nil
	}
	if wlLetterColour != theme.Hex("#ff9800") {
		t.Errorf("the letter's colour is %v, want #ff9800", wlLetterColour)
	}
	ts, _ := quoteShell(t, `{"watchlists":{"Main":["CME:NQ1!","FX:XAUUSD","BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`, reply)
	ts.awaitQuotes(t)
	ts.w.Frame()
	letter := func(ticker, want string) image.Rectangle {
		t.Helper()
		row := ts.rowOf(t, ticker)
		name, _ := findIn(ts.w, row, ticker)
		var found image.Rectangle
		for _, x := range ts.w.Texts() {
			if x.Bounds.In(row) && (x.Text == "D" || x.Text == "S" || x.Text == "I") {
				if x.Text != want {
					t.Errorf("%s has the letter %q, want %q", ticker, x.Text, want)
				}
				found = x.Bounds
			}
		}
		switch {
		case want == "" && !found.Empty():
			t.Errorf("%s has a letter at %v", ticker, found)
		case want != "" && found.Empty():
			t.Fatalf("%s has no letter: %q", ticker, ts.rowTexts(t, ticker))
		case want != "":
			if gap := found.Min.X - name.Max.X; gap < 2 || gap > 6 {
				t.Errorf("%s: the letter is %d after the symbol, which ends at %d", ticker, gap, name.Max.X)
			}
			if found.Dy() >= name.Dy() {
				t.Errorf("%s: the letter is %d high, the symbol %d: want the smaller text", ticker, found.Dy(), name.Dy())
			}
		}
		return found
	}
	d := letter("NQ1!", "D")
	s := letter("XAUUSD", "S")
	letter("BTCUSDT", "")
	if wlLetterStyle != kit.TenBold {
		t.Errorf("the letter's text is style %v, want the kit's 10 sp bold", wlLetterStyle)
	}

	ts.w.Move(float32(d.Min.X+d.Max.X)/2, float32(d.Min.Y+d.Max.Y)/2)
	ts.w.Advance(600 * time.Millisecond)
	if !shows(ts, "Quotes are delayed by 10 min") {
		t.Errorf("the delayed row's letter has no tooltip: %v", ts.w.Texts())
	}
	ts.w.Move(float32(s.Min.X+s.Max.X)/2, float32(s.Min.Y+s.Max.Y)/2)
	ts.w.Advance(600 * time.Millisecond)
	if want := pages.FreshTip(standIn); !shows(ts, want) {
		t.Errorf("the stand-in's letter doesn't say %q: %v", want, ts.w.Texts())
	}
}

// A quote that only changes in how current it is still reaches its row.
func TestAQuotesFreshnessAloneChangesTheRow(t *testing.T) {
	old := newWlQuote("CME:NQ1!", Quote{Price: 1, ChangePct: 1, Fresh: cmeDelayed}, nil)
	last := map[string]*wlQuote{"CME:NQ1!": old}
	syms := []string{"CME:NQ1!"}
	next, changed := makeQuotes(syms, syms, map[string]Quote{"CME:NQ1!": {Price: 1, ChangePct: 1, Fresh: cmeDelayed}}, last, nil)
	if changed || next["CME:NQ1!"] != old {
		t.Error("the same quote made a new row")
	}
	next, changed = makeQuotes(syms, syms, map[string]Quote{"CME:NQ1!": {Price: 1, ChangePct: 1, Fresh: series.Freshness{Kind: series.Live}}}, last, nil)
	if !changed || next["CME:NQ1!"].fresh.Kind != series.Live {
		t.Errorf("a quote that became live: changed %v, %+v", changed, next["CME:NQ1!"].fresh)
	}
}

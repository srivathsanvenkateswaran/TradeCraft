package shell

import (
	"encoding/json"
	"image"
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
)

// The exit check of Compare (PR 8): three compares added from the dialog, one on each scale, one hidden from
// the legend, one given another colour in its settings; a shell opened on the same store shows the same, and
// what the browser reads, the pane's compare, has the three symbols in the order added.
func TestExitCompare(t *testing.T) {
	m := map[string][]series.Candle{"BINANCE:ETHUSDT": openBars, "COINBASE:ETHUSD": openBars[100:], "NASDAQ:ETHA": openBars}
	ts := searchShellOn(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults})
	ts.data.mu.Lock()
	ts.data.answer, ts.data.history = bySymbol(m), m
	ts.data.mu.Unlock()

	// The dialog: a symbol on each scale.
	ts.openCompareTyped(t, "eth")
	for i, pill := range []string{"Same % scale", "New price scale", "New pane"} {
		row := ts.compareRowAt(i)
		ts.w.Move(float32(row.Min.X+100), float32(row.Min.Y+20))
		ts.w.Frame()
		r := button(t, ts.w, pill)
		ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
		ts.w.Frame()
	}
	ts.w.Press(key.NameEscape, 0)
	waitCompares(t, ts)
	p := ts.paneNow(0)
	want := []string{"BINANCE:ETHUSDT", "COINBASE:ETHUSD", "NASDAQ:ETHA"}
	if !slices.Equal(p.Compare, want) {
		t.Fatalf("compare is %v, want %v", p.Compare, want)
	}
	for i, sc := range []string{"", "price", "pane"} {
		o := optOf(t, p, want[i])
		if (sc == "" && o.Scale != nil) || (sc != "" && str(o.Scale) != sc) || o.Color == nil {
			t.Errorf("%s has %+v", want[i], o)
		}
	}
	if len(ts.chart.Compares()) != 3 || !ts.chart.SymbolLabels {
		t.Errorf("the chart has %d compares, labels %v", len(ts.chart.Compares()), ts.chart.SymbolLabels)
	}

	// Hide one from the legend, and give another a colour in its settings.
	ts.legendEvent(chart.LegendEvent{Act: chart.ActHide, Compare: want[1]})
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: want[2]})
	ts.w.Frame()
	pressCompareSettings(t, ts, "Colour")
	pressCompareSettings(t, ts, "#e91e63")
	ts.w.Press(key.NameEscape, 0)
	pressCompareSettings(t, ts, "Ok")
	ts.w.Frame()

	// The same store in a new shell: the same compares, hidden and coloured as left.
	raw := string(ts.store.Raw())
	again := openTestShellWith(t, raw, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer, f.history = bySymbol(m), m
	})
	waitCompares(t, again)
	got := again.chart.Compares()
	if len(got) != 3 {
		t.Fatalf("the new shell has %d compares", len(got))
	}
	for i, c := range got {
		o := ts.chart.Compares()[i]
		if c.Symbol != want[i] || c.Color != o.Color || c.Hidden != o.Hidden || c.Scale != o.Scale || len(c.Bars) == 0 {
			t.Errorf("compare %d is %+v, was %+v", i, c, o)
		}
	}
	if !got[1].Hidden || got[2].Color.R != 0xe9 {
		t.Errorf("hidden %v, colour %v", got[1].Hidden, got[2].Color)
	}

	// What the browser reads: compare lists the three symbols, and nothing of the desktop's is in its way.
	var doc struct {
		Panes []struct {
			Compare     []string                   `json:"compare"`
			CompareOpts map[string]json.RawMessage `json:"compareOpts"`
		} `json:"panes"`
	}
	var layout struct {
		Layouts map[string]struct {
			Panes []struct {
				Compare     []string                   `json:"compare"`
				CompareOpts map[string]json.RawMessage `json:"compareOpts"`
			} `json:"panes"`
		} `json:"layouts"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal([]byte(raw), &layout)
	found := len(doc.Panes) > 0 && slices.Equal(doc.Panes[0].Compare, want)
	for _, l := range layout.Layouts {
		for _, pane := range l.Panes {
			found = found || slices.Equal(pane.Compare, want)
		}
	}
	if !found {
		t.Errorf("the saved state has no pane with compare %v: %s", want, raw)
	}
}

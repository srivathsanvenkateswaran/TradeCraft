package drawings

import (
	"strings"
	"testing"
	"unicode"
)

func TestCatalogueIsTradingViews(t *testing.T) {
	// measurements 24.3 and 24.4: names, sections, rows and shortcuts.
	want := []Info{
		{ID: "trend", Name: "Trendline", Group: GroupTrend, Section: "Lines", Order: 0, Clicks: 2, Alt: true, Key: "T", Saved: true},
		{ID: "ray", Name: "Ray", Group: GroupTrend, Section: "Lines", Order: 1, Clicks: 2, Saved: true},
		{ID: "extended", Name: "Extended line", Group: GroupTrend, Section: "Lines", Order: 3, Clicks: 2, Saved: true},
		{ID: "hline", Name: "Horizontal line", Group: GroupTrend, Section: "Lines", Order: 5, Clicks: 1, Alt: true, Key: "H", Instant: true, Saved: true},
		{ID: "hray", Name: "Horizontal ray", Group: GroupTrend, Section: "Lines", Order: 6, Clicks: 1, Alt: true, Key: "J", Instant: true, Saved: true},
		{ID: "vline", Name: "Vertical line", Group: GroupTrend, Section: "Lines", Order: 7, Clicks: 1, Alt: true, Key: "V", Instant: true, Saved: true},
		{ID: "crossline", Name: "Crossline", Group: GroupTrend, Section: "Lines", Order: 8, Clicks: 1, Alt: true, Key: "C", Instant: true, Saved: true},
		{ID: "channel", Name: "Parallel channel", Group: GroupTrend, Section: "Channels", Order: 0, Clicks: 3, Saved: true},
		{ID: "fib", Name: "Fib retracement", Group: GroupFib, Section: "Fibonacci", Order: 0, Clicks: 2, Alt: true, Key: "F", Saved: true},
		{ID: "long", Name: "Long position", Group: GroupForecast, Section: "Forecasting", Order: 0, Clicks: 1, Saved: true},
		{ID: "short", Name: "Short position", Group: GroupForecast, Section: "Forecasting", Order: 1, Clicks: 1, Saved: true},
		{ID: "pricerange", Name: "Price range", Group: GroupForecast, Section: "Measurers", Order: 0, Clicks: 2, Saved: true},
		{ID: "daterange", Name: "Date range", Group: GroupForecast, Section: "Measurers", Order: 1, Clicks: 2, Saved: true},
		{ID: "measure", Name: "Date and price range", Group: GroupForecast, Section: "Measurers", Order: 2, Clicks: 2, Saved: true},
		{ID: "rect", Name: "Rectangle", Group: GroupShapes, Section: "Shapes", Order: 0, Clicks: 2, Alt: true, Shift: true, Key: "R", Saved: true},
		{ID: "text", Name: "Text", Group: GroupAnnotation, Section: "Text and notes", Order: 0, Clicks: 1, Saved: true},
		{ID: "note", Name: "Note", Group: GroupAnnotation, Section: "Text and notes", Order: 1, Clicks: 2, Saved: true},
		{ID: "tool:measure", Name: "Measure", Group: GroupNone, Order: 1, Clicks: 2, Shift: true, Hint: "+ Click on the chart"},
		{ID: "tool:zoomin", Name: "Zoom in", Group: GroupNone, Order: 2, Clicks: 2},
		{ID: "tool:zoomout", Name: "Zoom out", Group: GroupNone, Order: 3, Clicks: 0},
	}
	all := Catalogue()
	if len(all) != len(want) {
		t.Fatalf("the catalogue has %d tools, want %d", len(all), len(want))
	}
	for i, w := range want {
		got := all[i]
		got.Desc = "" // TestEveryToolHasADescription
		if got != w {
			t.Errorf("row %d:\n got %+v\nwant %+v", i, got, w)
		}
		info, ok := InfoOf(w.ID)
		if !ok || *info != all[i] {
			t.Errorf("InfoOf(%q) = %+v, %v; want the catalogue's row %d", w.ID, info, ok, i)
		}
	}
	if _, ok := InfoOf("pitchfork"); ok {
		t.Error("InfoOf(pitchfork) is ok")
	}
	if _, ok := InfoOf(""); ok {
		t.Error(`InfoOf("") is ok`)
	}
}

func TestEveryToolHasADescription(t *testing.T) {
	all := Catalogue()
	for _, info := range all {
		switch {
		case info.Desc == "":
			t.Errorf("%s has no description", info.ID)
		case len([]rune(info.Desc)) > 160:
			t.Errorf("%s's description is %d characters long", info.ID, len([]rune(info.Desc)))
		}
		// Another tool's name, in any case, as words of their own: Text's description mustn't say "note".
		desc := " " + strings.ToLower(strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return r
			}
			return ' '
		}, info.Desc)) + " "
		for _, other := range all {
			if other.ID != info.ID && strings.Contains(desc, " "+strings.ToLower(other.Name)+" ") {
				t.Errorf("%s's description names %s: %q", info.ID, other.Name, info.Desc)
			}
		}
	}
	// The one the brief words itself.
	if info, _ := InfoOf("measure"); info.Desc != "How far and how long a move was, in one box." {
		t.Errorf("Date and price range: %q", info.Desc)
	}
}

// What Catalogue gives is a copy: changing it changes no tool.
func TestCatalogueIsACopy(t *testing.T) {
	all := Catalogue()
	all[0].Name = "Changed"
	if info, _ := InfoOf(all[0].ID); info.Name != "Trendline" {
		t.Errorf("InfoOf(trend).Name = %q", info.Name)
	}
	if Catalogue()[0].Name != "Trendline" {
		t.Errorf("Catalogue()[0].Name = %q", Catalogue()[0].Name)
	}
}

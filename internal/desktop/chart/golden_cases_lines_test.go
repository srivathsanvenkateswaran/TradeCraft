package chart

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The golden images of the line tools (PR 4), on candles in both themes at 1× and 2×: linesGolden has
// their drawings.
func init() {
	for _, scene := range []string{"lines", "hline-selected", "crossline-selected", "ray-dotted", "vline-panes"} {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Lines = strings.Replace(gc.Name, Candles.ID(), "draw-"+scene, 1), scene
			if scene == "vline-panes" {
				gc.Engine = "ema-rsi" // an RSI pane under the price pane, with the crosshair in it
			}
			addGoldenCases(gc)
		}
	}
}

// linesGolden is the drawings of the line tools' golden image scene, over the last bars of bars, and the
// one that is selected, "" for none:
//
//   - lines: one of each of the seven tools in seven colours, none selected, so that the labels that stay
//     show: the prices of the Horizontal line, the Horizontal ray and the Crossline, and the bars of the
//     Vertical line and the Crossline;
//   - hline-selected: a Horizontal line, selected: its square handle at 90% and its blue label;
//   - crossline-selected: a Crossline, selected;
//   - ray-dotted: a dotted Ray 4 dp wide and a dashed Extended line 1 dp wide;
//   - vline-panes: a Vertical line, which goes on through the RSI's pane.
func linesGolden(scene string, bars []series.Candle) ([]drawings.Drawing, string) {
	n := len(bars)
	lo, hi := bars[n-1].Low, bars[n-1].High
	for _, b := range bars[n-150:] {
		lo, hi = min(lo, b.Low), max(hi, b.High)
	}
	at := func(i int) float64 { return float64(bars[n-1].Time + int64(i-(n-1))*3600) }
	price := func(k float64) float64 { return lo + k*(hi-lo) } // k of the way up the bars in view
	draw := func(typ, id string, col string, st *state.Style, pts ...[2]float64) drawings.Drawing {
		raw := state.Drawing{ID: &id, Type: &typ, Color: &col, Style: st}
		for _, p := range pts {
			raw.Points = append(raw.Points, state.Point{Time: new(p[0]), Price: new(p[1])})
		}
		d, ok := drawings.Decode(raw)
		if !ok {
			panic(id)
		}
		return d
	}
	pt := func(i int, k float64) [2]float64 { return [2]float64{at(i), price(k)} }
	switch scene {
	case "lines":
		return []drawings.Drawing{
			draw("trend", "t", "#2962ff", nil, pt(n-140, 0.15), pt(n-110, 0.45)),
			draw("ray", "r", "#f23645", nil, pt(n-100, 0.2), pt(n-80, 0.3)),
			draw("extended", "e", "#089981", nil, pt(n-60, 0.55), pt(n-40, 0.5)),
			draw("hline", "h", "#ff9800", nil, pt(n-120, 0.85)),
			draw("hray", "hr", "#9c27b0", nil, pt(n-90, 0.7)),
			draw("vline", "v", "#00bcd4", nil, pt(n-125, 0.5)),
			draw("crossline", "x", "#e91e63", nil, pt(n-20, 0.35)),
		}, ""
	case "hline-selected":
		return []drawings.Drawing{draw("hline", "h", "#2962ff", nil, pt(n-60, 0.6))}, "h"
	case "crossline-selected":
		return []drawings.Drawing{draw("crossline", "x", "#2962ff", nil, pt(n-60, 0.4))}, "x"
	case "ray-dotted":
		return []drawings.Drawing{
			draw("ray", "r", "#2962ff", &state.Style{Width: new(4.0), Dash: new("dotted")}, pt(n-130, 0.1), pt(n-100, 0.3)),
			draw("extended", "e", "#f23645", &state.Style{Width: new(1.0), Dash: new("dashed")}, pt(n-90, 0.8), pt(n-60, 0.7)),
		}, ""
	case "vline-panes":
		return []drawings.Drawing{draw("vline", "v", "#2962ff", nil, pt(n-70, 0.5))}, ""
	}
	panic("no line scene " + scene)
}

// lineTools is the line tools' types (PR 4).
var lineTools = []string{"trend", "ray", "extended", "hline", "hray", "vline", "crossline"}

// lineToolsInView is n drawings in view over the last 1,200 bars of bars, the seven line tools in turn, a
// third of them dashed: the op-build budget's mix (overview, "Performance budgets").
func lineToolsInView(tb testing.TB, bars []series.Candle, n int) []drawings.Drawing {
	tb.Helper()
	return toolsInView(tb, bars, n, lineTools)
}

// toolsInView is n drawings in view over the last 1,200 bars of bars, each of types in turn, a third of
// them dashed. A drawing of a three-click tool, the Parallel channel, has its third point on the first
// point's bar, as the app saves it; a position's box is 60 bars wide with its target at twice its risk.
func toolsInView(tb testing.TB, bars []series.Candle, n int, types []string) []drawings.Drawing {
	tb.Helper()
	last := len(bars) - 1
	ds := make([]drawings.Drawing, n)
	for i := range ds {
		k := last - (i*6)%1200
		id, typ := "d"+strconv.Itoa(i), types[i%len(types)]
		st := &state.Style{}
		if i%3 == 1 {
			st.Dash = new("dashed")
		}
		raw := state.Drawing{ID: &id, Type: &typ, Color: new(blue()), Style: st, Points: []state.Point{
			{Time: new(float64(bars[k-60].Time)), Price: new(bars[k-60].Low)}, {Time: new(float64(bars[k].Time)), Price: new(bars[k].High)},
		}}
		switch info, _ := drawings.InfoOf(typ); {
		case typ == "long" || typ == "short": // the entry on the left edge, the stop's price on the right, and a target at 2R
			dir, entry := 1.0, (bars[k-60].High+bars[k-60].Low)/2
			if typ == "short" {
				dir = -1
			}
			risk := math.Max(bars[k].High-bars[k].Low, entry*0.005)
			raw.Points[0].Price, raw.Points[1].Price = new(entry), new(entry-dir*risk)
			raw.Target, raw.RR = new(entry+2*dir*risk), new(2.0)
		case typ == "text": // the app's, with a text
			raw.Points, raw.Text, st.TextColor = raw.Points[1:], new("Retest the high"), new(blue())
		case typ == "note":
			raw.Text, st.Fill, st.TextColor = new("Earnings\nnext week"), new("#222222"), new("#dbdbdb")
		case info.Clicks == 1:
			raw.Points = raw.Points[1:]
		case info.Clicks == 3: // a channel's second line, through the second point's low at the first point's bar
			raw.Points = append(raw.Points, state.Point{Time: new(float64(bars[k-60].Time)), Price: new(bars[k-60].Low - (bars[k].High - bars[k].Low))})
		}
		var ok bool
		if ds[i], ok = drawings.Decode(raw); !ok {
			tb.Fatal(id)
		}
	}
	return ds
}

// A line tool's case added from this file's init is in the list the golden test walks.
func TestTheLineToolsGoldenCasesAreListed(t *testing.T) {
	var names []string
	for _, gc := range committedCases() {
		names = append(names, gc.Name)
	}
	for _, name := range []string{"draw-lines-dark-1x", "draw-hline-selected-light-2x", "draw-crossline-selected-dark-2x",
		"draw-ray-dotted-light-1x", "draw-vline-panes-dark-1x"} {
		if !slices.Contains(names, name) {
			t.Errorf("the golden list has no %s", name)
		}
	}
	for _, scene := range []string{"lines", "hline-selected", "crossline-selected", "ray-dotted", "vline-panes"} {
		bars := testBars(2000)
		ds, sel := linesGolden(scene, bars)
		if len(ds) == 0 || sel != "" && !slices.ContainsFunc(ds, func(d drawings.Drawing) bool { return d.ID() == sel }) {
			t.Errorf("%s: %d drawings, %q selected", scene, len(ds), sel)
		}
	}
}

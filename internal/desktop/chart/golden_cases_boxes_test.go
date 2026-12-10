package chart

import (
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The golden images of Rectangle, the ranges, Measure and Zoom in (PR 6), on candles in both themes at 1×
// and 2×: boxesGolden has their scenes.
func init() {
	for _, scene := range boxScenes {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Boxes = strings.Replace(gc.Name, Candles.ID(), "draw-"+scene, 1), scene
			addGoldenCases(gc)
		}
	}
}

// boxScenes is boxesGolden's scenes.
var boxScenes = []string{"rect-selected", "ranges", "range-down", "measure-up", "measure-down", "zoom-box"}

// boxTools is the saved box tools' types, which the op-build budget's mix has beside the line tools.
var boxTools = []string{"rect", "pricerange", "daterange", "measure"}

// boxesGolden is the drawings of a box tool's golden image scene over the last bars of bars, the one that is
// selected ("" for none), and Measure's or Zoom in's box (none when its set is 0):
//
//   - rect-selected: a Rectangle, selected: its eight handles and its marks on the axes;
//   - ranges: a Price range, a Date range and a Date and price range side by side, drawn upward;
//   - range-down: a Price range and a Date and price range drawn downward, their labels under the boxes;
//   - measure-up, measure-down: a frozen measure, blue upward and red downward, with its bands on the axes;
//   - zoom-box: Zoom in's box after its first press.
func boxesGolden(scene string, bars []series.Candle) ([]drawings.Drawing, string, transient) {
	n := len(bars)
	lo, hi := bars[n-1].Low, bars[n-1].High
	for _, b := range bars[n-150:] {
		lo, hi = min(lo, b.Low), max(hi, b.High)
	}
	at := func(i int) float64 { return float64(bars[n-1].Time + int64(i-(n-1))*3600) }
	price := func(k float64) float64 { return lo + k*(hi-lo) } // k of the way up the bars in view
	pt := func(i int, k float64) drawings.Point { return drawings.Point{Time: at(i), Price: price(k)} }
	draw := func(typ, id, col string, a, b drawings.Point) drawings.Drawing {
		raw := state.Drawing{ID: &id, Type: &typ, Color: &col, Points: []state.Point{
			{Time: new(a.Time), Price: new(a.Price)}, {Time: new(b.Time), Price: new(b.Price)},
		}}
		d, ok := drawings.Decode(raw)
		if !ok {
			panic(id)
		}
		return d
	}
	switch scene {
	case "rect-selected":
		return []drawings.Drawing{draw("rect", "r", "#9c27b0", pt(n-120, 0.3), pt(n-60, 0.7))}, "r", transient{}
	case "ranges":
		return []drawings.Drawing{
			draw("pricerange", "p", "#2962ff", pt(n-140, 0.2), pt(n-115, 0.55)),
			draw("daterange", "d", "#2962ff", pt(n-100, 0.25), pt(n-70, 0.5)),
			draw("measure", "m", "#2962ff", pt(n-55, 0.3), pt(n-20, 0.65)),
		}, "", transient{}
	case "range-down":
		return []drawings.Drawing{
			draw("pricerange", "p", "#2962ff", pt(n-130, 0.75), pt(n-100, 0.4)),
			draw("measure", "m", "#2962ff", pt(n-70, 0.7), pt(n-30, 0.35)),
		}, "", transient{}
	case "measure-up":
		return nil, "", transient{tool: measureTool, set: 2, a: pt(n-100, 0.3), b: pt(n-50, 0.6)}
	case "measure-down":
		return nil, "", transient{tool: measureTool, set: 2, a: pt(n-100, 0.7), b: pt(n-50, 0.35)}
	case "zoom-box":
		return nil, "", transient{tool: zoomInTool, set: 1, a: pt(n-90, 0.65), b: pt(n-40, 0.35)}
	}
	panic("no box scene " + scene)
}

// A box tool's case added from this file's init is in the list the golden test walks, and each scene is
// what it says.
func TestTheBoxToolsGoldenCasesAreListed(t *testing.T) {
	var names []string
	for _, gc := range committedCases() {
		names = append(names, gc.Name)
	}
	for _, scene := range boxScenes {
		for _, name := range []string{"draw-" + scene + "-dark-1x", "draw-" + scene + "-light-2x"} {
			if !slices.Contains(names, name) {
				t.Errorf("the golden list has no %s", name)
			}
		}
		bars := testBars(2000)
		ds, sel, tr := boxesGolden(scene, bars)
		if len(ds) == 0 && tr.set == 0 || sel != "" && !slices.ContainsFunc(ds, func(d drawings.Drawing) bool { return d.ID() == sel }) {
			t.Errorf("%s: %d drawings, %q selected, %+v", scene, len(ds), sel, tr)
		}
	}
}

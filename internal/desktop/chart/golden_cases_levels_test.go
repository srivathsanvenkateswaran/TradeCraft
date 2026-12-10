package chart

import (
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The golden images of the Parallel channel and the Fib retracement (PR 7), on candles in both themes at 1×
// and 2×: levelsGolden has their scenes.
func init() {
	for _, scene := range levelScenes {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Levels = strings.Replace(gc.Name, Candles.ID(), "draw-"+scene, 1), scene
			addGoldenCases(gc)
		}
	}
}

// levelScenes is levelsGolden's scenes.
var levelScenes = []string{"channel", "channel-selected", "fib", "fib-down-selected"}

// budgetMix is the types of the drawing budgets' n drawings, for toolsInView: every tenth a Fib retracement,
// the scene with the most parts (20 of 200, D48's brief), and the line tools, the box tools, the Parallel
// channel, the positions, Text and Note in turn between them.
func budgetMix(n int) []string {
	others := slices.Concat(lineTools, boxTools, []string{"channel"}, positionTools, textTools)
	out := make([]string, 0, n)
	for i := range n {
		if i%10 == 9 {
			out = append(out, "fib")
		} else {
			out = append(out, others[(i-i/10)%len(others)])
		}
	}
	return out
}

// levelsGolden is the drawings of a level tool's golden image scene over the last bars of bars, and the one
// that is selected ("" for none):
//
//   - channel: a Parallel channel rising, its second line under the first, as the app saves it: the third
//     point on the first point's bar;
//   - channel-selected: one falling with its second line above, selected: its four round and two square
//     handles, and its three prices and two bars on the axes;
//   - fib: a Fib retracement drawn upward (level 1 low, level 0 high), all eleven levels in view with their
//     bands, labels and the dashed diagonal;
//   - fib-down-selected: one drawn downward, selected: its two handles and its marks.
func levelsGolden(scene string, bars []series.Candle) ([]drawings.Drawing, string) {
	n := len(bars)
	lo, hi := bars[n-1].Low, bars[n-1].High
	for _, b := range bars[n-150:] {
		lo, hi = min(lo, b.Low), max(hi, b.High)
	}
	at := func(i int) float64 { return float64(bars[n-1].Time + int64(i-(n-1))*3600) }
	price := func(k float64) float64 { return lo + k*(hi-lo) } // k of the way up the bars in view
	pt := func(i int, k float64) [2]float64 { return [2]float64{at(i), price(k)} }
	draw := func(typ, id, col string, pts ...[2]float64) drawings.Drawing {
		raw := state.Drawing{ID: &id, Type: &typ, Color: &col}
		for _, p := range pts {
			raw.Points = append(raw.Points, state.Point{Time: new(p[0]), Price: new(p[1])})
		}
		d, ok := drawings.Decode(raw)
		if !ok {
			panic(id)
		}
		return d
	}
	switch scene {
	case "channel":
		return []drawings.Drawing{draw("channel", "c", "#2962ff", pt(n-130, 0.3), pt(n-60, 0.6), pt(n-130, 0.1))}, ""
	case "channel-selected":
		return []drawings.Drawing{draw("channel", "c", "#2962ff", pt(n-120, 0.6), pt(n-40, 0.4), pt(n-120, 0.85))}, "c"
	case "fib":
		return []drawings.Drawing{draw("fib", "f", "#808080", pt(n-110, 0.75), pt(n-50, 0.9))}, ""
	case "fib-down-selected":
		return []drawings.Drawing{draw("fib", "f", "#808080", pt(n-100, 0.3), pt(n-40, 0.15))}, "f"
	}
	panic("no level scene " + scene)
}

// A level tool's case added from this file's init is in the list the golden test walks, and each scene has
// its drawing and its selection; on a chart, the upward fib shows its ten bands.
func TestTheLevelToolsGoldenCasesAreListed(t *testing.T) {
	var names []string
	for _, gc := range committedCases() {
		names = append(names, gc.Name)
	}
	for _, scene := range levelScenes {
		for _, name := range []string{"draw-" + scene + "-dark-1x", "draw-" + scene + "-light-2x"} {
			if !slices.Contains(names, name) {
				t.Errorf("the golden list has no %s", name)
			}
		}
		c := testChart()
		ds, sel := levelsGolden(scene, c.data.Bars)
		if len(ds) != 1 || sel != "" && ds[0].ID() != sel {
			t.Errorf("%s: %d drawings, %q selected", scene, len(ds), sel)
			continue
		}
		c.SetDrawings(ds, 1)
		newMouse(c).frame()
		if len(c.draw.scenes) != 1 {
			t.Fatalf("%s: %d scenes on the chart", scene, len(c.draw.scenes))
		}
		if s := c.draw.scenes[0]; scene == "fib" && len(s.Fills) != 10 {
			t.Errorf("the fib shows %d bands", len(s.Fills))
		}
	}
}

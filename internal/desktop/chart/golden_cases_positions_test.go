package chart

import (
	"math"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The golden images of Long and Short position (PR 8), on candles in both themes at 1× and 2×:
// positionsGolden has their scenes.
func init() {
	for _, scene := range positionScenes {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Positions = strings.Replace(gc.Name, Candles.ID(), "draw-"+scene, 1), scene
			addGoldenCases(gc)
		}
	}
}

// positionScenes is positionsGolden's scenes.
var positionScenes = []string{"long", "long-selected", "short-selected-loss", "long-closed"}

// positionTools is Long and Short position, which the op-build budget's mix has beside the other tools.
var positionTools = []string{"long", "short"}

// positionsGolden is the drawings of a position's golden image scene over the last bars of bars, and the one
// that is selected ("" for none). Each box is 30 bars wide over bars the chart has, so each has its trace:
//
//   - long: a Long position not selected, its target and stop beyond the bars of its box, so it is open: the
//     two zones, the trace, and the entry's label on the price axis;
//   - long-selected: one selected, open at a gain: its four handles, its three labels with the middle one
//     green above the entry, the trace, and its three prices with the band and its two bars on the axes;
//   - short-selected-loss: a Short position selected whose bars went up, open at a loss: the middle label red
//     and above the entry, on the stop's side;
//   - long-closed: a Long position whose target a bar inside the box reached, not selected: the trace ends on
//     that bar at the target.
func positionsGolden(scene string, bars []series.Candle) ([]drawings.Drawing, string) {
	n := len(bars)
	at := func(i int) float64 { return float64(bars[n-1].Time + int64(i-(n-1))*3600) }
	span := func(i, j int) (lo, hi float64) { // the lowest low and the highest high of bars i to j
		lo, hi = math.Inf(1), math.Inf(-1)
		for _, b := range bars[i : j+1] {
			lo, hi = min(lo, b.Low), max(hi, b.High)
		}
		return lo, hi
	}
	pos := func(typ, id string, from, to int, entry, stop, target float64) drawings.Drawing {
		risk := math.Abs(entry - stop)
		raw := state.Drawing{ID: &id, Type: &typ, Color: new("#808080"), Target: &target, RR: new(math.Abs(target-entry) / risk),
			Points: []state.Point{{Time: new(at(from)), Price: new(entry)}, {Time: new(at(to)), Price: new(stop)}}}
		d, ok := drawings.Decode(raw)
		if !ok {
			panic(id)
		}
		return d
	}
	// open is a box from bar from, 30 bars wide, whose target and stop are just beyond the bars after its
	// entry's: the first such box from `from` on whose right edge's close is above the entry with up, below
	// without.
	open := func(typ, id string, from int, up bool) drawings.Drawing {
		for ; from <= n-31; from++ {
			entry, last := bars[from].Close, bars[from+30].Close
			if last > entry != up || math.Abs(last-entry) < entry*0.0005 {
				continue
			}
			lo, hi := span(from+1, from+30)
			below, above := lo-(hi-lo)*0.05, hi+(hi-lo)*0.05
			if typ == "short" {
				return pos(typ, id, from, from+30, entry, above, below)
			}
			return pos(typ, id, from, from+30, entry, below, above)
		}
		panic("no open box for " + id)
	}
	switch scene {
	case "long":
		return []drawings.Drawing{open("long", "p", n-100, true)}, ""
	case "long-selected":
		return []drawings.Drawing{open("long", "p", n-75, true)}, "p"
	case "short-selected-loss":
		return []drawings.Drawing{open("short", "p", n-75, true)}, "p"
	case "long-closed":
		// The first box whose target, a few percent above the entry, a bar at least five bars on reached
		// before any low reached the stop as far below.
		for _, rise := range []float64{0.03, 0.02, 0.01} {
			for from := n - 100; from <= n-31; from++ {
				entry := bars[from].Close
				target, stop := entry*(1+rise), entry*(1-rise)
				for k := from + 1; k <= from+30 && bars[k].Low > stop; k++ {
					if bars[k].High >= target {
						if k >= from+5 {
							return []drawings.Drawing{pos("long", "p", from, from+30, entry, stop, target)}, ""
						}
						break
					}
				}
			}
		}
		panic("no closed box")
	}
	panic("no position scene " + scene)
}

// A position's case added from this file's init is in the list the golden test walks, and each scene has its
// drawing, its selection and its trace; the closed long's trace ends inside its box, and the short's
// selected loss has its middle label red.
func TestThePositionsGoldenCasesAreListed(t *testing.T) {
	var names []string
	for _, gc := range committedCases() {
		names = append(names, gc.Name)
	}
	for _, scene := range positionScenes {
		for _, name := range []string{"draw-" + scene + "-dark-1x", "draw-" + scene + "-light-2x"} {
			if !slices.Contains(names, name) {
				t.Errorf("the golden list has no %s", name)
			}
		}
		c := testChart()
		ds, sel := positionsGolden(scene, c.data.Bars)
		if len(ds) != 1 || sel != "" && ds[0].ID() != sel {
			t.Errorf("%s: %d drawings, %q selected", scene, len(ds), sel)
			continue
		}
		c.SetDrawings(ds, 1)
		c.Select(sel)
		newMouse(c).frame()
		if len(c.draw.scenes) != 1 {
			t.Fatalf("%s: %d scenes on the chart", scene, len(c.draw.scenes))
		}
		s := c.draw.scenes[0]
		if len(s.Fills) != 3 || len(s.Lines) != 4 {
			t.Errorf("%s: %d fills and %d lines, want the zones and the trace: %+v; plot %v", scene, len(s.Fills), len(s.Lines), s.Lines, c.last.plot)
		}
		if want := map[bool]int{true: 3, false: 0}[sel != ""]; len(s.Labels) != want {
			t.Errorf("%s: %d labels", scene, len(s.Labels))
		}
		d := ds[0]
		lv := drawings.LevelsOf(&d)
		sp, _ := c.space(&c.last)
		look := drawings.Look{LastIndex: c.last.lineIdx}
		sums := drawings.SumsOf(sp, lv, drawings.AccountOf(&d), look)
		switch scene {
		case "long-closed":
			if !sums.Closed || !sums.Gain {
				t.Errorf("the closed long: %+v", sums)
			}
		case "short-selected-loss":
			if sums.Closed || sums.Gain || s.Labels[2].BoxFill.R != 242 {
				t.Errorf("the short's loss: %+v, the middle label %+v", sums, s.Labels[2])
			}
		default:
			if sums.Closed || !sums.Gain {
				t.Errorf("%s: %+v", scene, sums)
			}
		}
	}
}

package bench

import (
	"strconv"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// mix is stage 2's 17 tools with the number of points each takes, in the order a generated list goes through
// them.
var mix = []struct {
	typ    string
	points int
}{
	{"trend", 2}, {"ray", 2}, {"extended", 2}, {"hline", 1}, {"hray", 1}, {"vline", 1}, {"crossline", 1},
	{"channel", 3}, {"fib", 2}, {"long", 2}, {"short", 2}, {"pricerange", 2}, {"daterange", 2},
	{"measure", 2}, {"rect", 2}, {"text", 1}, {"note", 2},
}

// Drawings is n saved drawings, all 17 tools of stage 2 in turn, over the last bars of the chart: each is
// anchored in the last 1,200 bars, so that the ones in view on a 1,280-bar screen are most of them, and its
// prices are those of the bars there. The ids are "g0", "g1", and so on. It is the mix that the measured runs
// of stage 2 (docs/desktop-perf.md, "Stage 2: drawings") put on the chart.
func Drawings(bars []series.Candle, n int) []state.Drawing {
	out := make([]state.Drawing, 0, n)
	if len(bars) < 100 {
		return out
	}
	last := len(bars) - 1
	for i := range n {
		m := mix[i%len(mix)]
		at := last - 40 - (i*7)%1160
		pts := make([]state.Point, m.points)
		for k := range pts {
			b := bars[max(0, at+k*(9+i%11))]
			p := b.Close
			if k%2 == 1 {
				p = b.High
			}
			pts[k] = state.Point{Time: new(float64(b.Time)), Price: new(p * (1 + 0.002*float64(k)))}
		}
		d := state.Drawing{ID: new("g" + strconv.Itoa(i)), Type: new(m.typ), Color: new("#2962ff"), Points: pts}
		if m.typ == "long" || m.typ == "short" {
			dir := 1.0
			if m.typ == "short" {
				dir = -1
			}
			entry, stop := *pts[0].Price, *pts[0].Price*(1-dir*0.01)
			*pts[1].Price = stop
			d.Target = new(entry + dir*(entry-stop)*2)
			d.RR = new(2.0)
		}
		if m.typ == "text" || m.typ == "note" {
			d.Text = new("g" + strconv.Itoa(i))
		}
		out = append(out, d)
	}
	return out
}

package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// The window looks at its own keys before the chart does, and must leave the chart the ⌥ key, which
// tells it that ⌥L was let go.
func TestWindowLeavesTheChartItsKeys(t *testing.T) {
	u := newUI("TEST:X")
	u.chart.SetSeries(&chart.Data{Symbol: "TEST:X", Tf: "1h", Bars: []series.Candle{{Time: 1700000000, Open: 10, High: 11, Low: 9, Close: 10.5}}})
	var r input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		u.layout(layout.Context{Ops: &ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(1600, 1088)), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now()})
		r.Frame(&ops)
	}
	frame()
	for _, want := range []scale.Mode{scale.Log, scale.Normal, scale.Log} {
		for _, e := range []key.Event{
			{Name: key.NameAlt, State: key.Press},
			{Name: "L", Modifiers: key.ModAlt, State: key.Press},
			{Name: key.NameAlt, State: key.Release},
			{Name: "L", State: key.Release},
		} {
			r.Queue(e)
			frame()
		}
		if got := u.chart.Mode(); got != want {
			t.Fatalf("mode %d, want %d", got, want)
		}
	}
}

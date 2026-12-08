package main

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/series"
)

// Pinches are hit-tested against the chart's place in the window and applied at the
// chart-local x; pinches elsewhere in the window are dropped.
func TestPinchesHitTheChart(t *testing.T) {
	u := mustParse(t).newUI()
	bars := make([]series.Candle, 1000)
	for i := range bars {
		bars[i] = series.Candle{Time: int64(1700000000 + i*3600), Open: 10, High: 11, Low: 9, Close: 10.5}
	}
	u.chart.SetSeries(&chart.Data{Symbol: "TEST:X", Tf: "1h", Bars: bars})
	gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(1600, 1000)), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now()}
	u.chart.Layout(gtx)
	u.chartRect = image.Rect(100, 88, 1700, 1088) // the chart starts 100 px from the window's left

	before := u.chart.Spacing()
	u.pinches = []pinch.Event{{Factor: 2, X: 50, Y: 500}, {Factor: 2, X: 600, Y: 40}} // left of the chart, in the toolbar
	u.applyPinches()
	if u.chart.Spacing() != before {
		t.Fatal("a pinch outside the chart zoomed it")
	}
	at := u.chart.IndexAt(600) // window x 700 is chart x 600
	u.pinches = []pinch.Event{{Factor: 1.25, X: 700, Y: 500}}
	u.applyPinches()
	if want := before * (1 + math.Log(1.25)/10); math.Abs(u.chart.Spacing()-want) > 1e-9 {
		t.Fatalf("spacing %v, want %v", u.chart.Spacing(), want)
	}
	if got := u.chart.IndexAt(600); math.Abs(got-at) > 1e-5 {
		t.Fatalf("the bar under the pinch moved: %v -> %v", at, got)
	}
}

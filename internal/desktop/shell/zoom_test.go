package shell

import (
	"math"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/state"
)

// zoomBox arms Zoom in from the column and draws a box from x0, y0 to x1, y1 of the chart.
func (ts *testShell) zoomBox(x0, y0, x1, y1 float32) {
	ts.useTool("tool:zoomin")
	ts.w.Click(ts.inChart(x0, y0))
	ts.w.Click(ts.inChart(x1, y1))
	ts.settle()
}

// settle lays out two frames: the price axis' width, and so the plot's, follows the labels of the frame
// before.
func (ts *testShell) settle() {
	ts.w.Frame()
	ts.w.Frame()
}

// shownView is what a zoom changes and its undo puts back: the bar at the plot's right edge and the bars'
// spacing, and the prices. The bar at the left edge follows the plot's width, which the price axis' labels
// change and which keeps the larger of two widths for a while (frame.go, axisShrink).
type shownView struct {
	right, spacing float64
	auto           bool
	prices         scale.Range
}

func (ts *testShell) view() shownView {
	v := ts.chart.View()
	return shownView{v.To, ts.chart.Spacing(), v.Auto, v.Prices}
}

// Zoom in, then Zoom out: the button is there while there is a zoom to step back from, and its click puts
// the view back and goes.
func TestZoomInThenOut(t *testing.T) {
	ts, _ := drawShell(t)
	if ts.toolShown("tool:zoomout") || !ts.toolShown("tool:zoomin") {
		t.Fatal("Zoom out is shown before a zoom, or Zoom in isn't")
	}
	before := ts.view()
	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	zoomed := ts.view()
	if zoomed == before || zoomed.auto || ts.chart.Tool() != "" {
		t.Fatalf("the box didn't zoom: %+v", zoomed)
	}
	if !ts.toolShown("tool:zoomout") {
		t.Error("Zoom out isn't shown after a zoom")
	}
	ts.useTool("tool:zoomout")
	ts.settle()
	if got := ts.view(); got != before {
		t.Errorf("Zoom out put back %+v, want %+v", got, before)
	}
	if ts.toolShown("tool:zoomout") {
		t.Error("Zoom out is still shown")
	}
}

// Two zooms are two steps back.
func TestTwoZoomsTwoStepsBack(t *testing.T) {
	ts, _ := drawShell(t)
	first := ts.view()
	ts.zoomBox(0.2, 0.8, 0.8, 0.2)
	second := ts.view()
	ts.zoomBox(0.3, 0.7, 0.6, 0.3)
	ts.useTool("tool:zoomout")
	ts.settle()
	if got := ts.view(); got != second || !ts.toolShown("tool:zoomout") {
		t.Errorf("the first step back is %+v, want %+v", got, second)
	}
	ts.useTool("tool:zoomout")
	ts.settle()
	if got := ts.view(); got != first || ts.toolShown("tool:zoomout") {
		t.Errorf("the second step back is %+v, want %+v", got, first)
	}
}

// The Undo button reads "Undo zoom"; ⌘Z puts the view back and takes the step off Zoom out; ⌘Y zooms again.
// Zoom out is an undo step of its own (P).
func TestUndoZoom(t *testing.T) {
	ts, _ := drawShell(t)
	before := ts.view()
	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	zoomed := ts.view()
	if tip := ts.undoTip(true); tip.Name != "Undo zoom" {
		t.Errorf("the Undo button's tooltip is %q", tip.Name)
	}
	ts.undoKey()
	ts.settle()
	if got := ts.view(); got != before || ts.toolShown("tool:zoomout") {
		t.Errorf("after ⌘Z the view is %+v and Zoom out shown %v", got, ts.toolShown("tool:zoomout"))
	}
	ts.redoKey()
	ts.settle()
	if got := ts.view(); got != zoomed || !ts.toolShown("tool:zoomout") {
		t.Errorf("after ⌘Y the view is %+v and Zoom out shown %v", got, ts.toolShown("tool:zoomout"))
	}
	ts.useTool("tool:zoomout")
	ts.settle()
	if tip := ts.undoTip(true); tip.Name != "Undo zoom out" {
		t.Errorf("after Zoom out the Undo button's tooltip is %q", tip.Name)
	}
	ts.undoKey()
	ts.settle()
	if got := ts.view(); got != zoomed || !ts.toolShown("tool:zoomout") {
		t.Errorf("after ⌘Z of Zoom out the view is %+v", got)
	}
	ts.useTool("tool:zoomout")
	ts.settle()
	if got := ts.view(); got != before {
		t.Errorf("Zoom out after that put back %+v", got)
	}
}

// A zoom writes nothing.
func TestZoomWritesNothing(t *testing.T) {
	ts, writes := drawShell(t)
	all := 0
	cancel := ts.store.Subscribe(func(c state.Change) {
		if c.Origin == Origin {
			all++
		}
	})
	defer cancel()
	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	ts.useTool("tool:zoomout")
	ts.undoKey()
	ts.redoKey()
	if *writes != 0 || all != 0 {
		t.Errorf("%d writes of drawings, %d of anything", *writes, all)
	}
}

// Another symbol or interval forgets the zooms: Zoom out goes and so do their undo steps, which belong to
// other bars. A drawing's undo step stays.
func TestASymbolChangeForgetsTheZooms(t *testing.T) {
	ts, _ := drawShell(t)
	ts.place()
	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if ts.toolShown("tool:zoomout") {
		t.Error("Zoom out is shown on another symbol")
	}
	if tip := ts.undoTip(true); tip.Name != "Undo create trendline" {
		t.Errorf("the Undo button's tooltip is %q", tip.Name)
	}

	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if ts.toolShown("tool:zoomout") || ts.undoTip(true).Name == "Undo zoom" {
		t.Error("the zoom outlived the interval")
	}
}

// A log, percent or invert toggle after a zoom forgets the zooms, whose prices are in the other scale's
// units: Zoom out goes, and the zoom is no step of undo any more. The toggle is a step of its own (PR 10's
// scale undo): ⌘Z takes it back alone, with the chart still on the zoomed bars, and then neither another ⌘Z
// nor Zoom out moves the chart.
func TestAScaleToggleForgetsTheZooms(t *testing.T) {
	for _, k := range []string{"L", "P", "I"} {
		ts, _ := drawShell(t)
		ts.zoomBox(0.3, 0.6, 0.6, 0.3)
		mode, inverted := ts.chart.Mode(), ts.chart.Inverted()
		zoomed := ts.chart.View()
		ts.w.Press(key.Name(k), key.ModAlt)
		ts.settle()
		toggled := ts.chart.Mode() != mode || ts.chart.Inverted() != inverted
		if !toggled {
			t.Fatalf("⌥%s toggled nothing", k)
		}
		if tip := ts.undoTip(true).Name; ts.toolShown("tool:zoomout") || tip == "Undo zoom" || tip == "Undo create trendline" {
			t.Errorf("⌥%s: the zoom outlived the toggle, or the toggle is no undo step: %q", k, tip)
		}
		ts.undoKey()
		ts.settle()
		if ts.chart.Mode() != mode || ts.chart.Inverted() != inverted {
			t.Errorf("⌥%s: undo left the toggle", k)
		}
		same := func() bool {
			v := ts.chart.View()
			return v.From == zoomed.From && v.To == zoomed.To
		}
		if !same() {
			t.Errorf("⌥%s: undoing the toggle moved the chart off the zoomed bars", k)
		}
		if ts.toolShown("tool:zoomout") || ts.undoTip(true).Name == "Undo zoom" {
			t.Errorf("⌥%s: the zoom came back with the toggle's undo", k)
		}
		ts.useTool("tool:zoomout")
		ts.settle()
		if !same() || ts.chart.Mode() != mode || ts.chart.Inverted() != inverted {
			t.Errorf("⌥%s: Zoom out moved the chart after the zooms were forgotten", k)
		}
	}
}

// A zoom and then a change of the scale that keeps its mode are two steps of undo, taken back last first: the
// axis's fit first (PR 10's ScaleState), then the zoom (PR 6's ViewState).
func TestUndoOfAScaleChangeThenAZoom(t *testing.T) {
	ts, _ := drawShell(t)
	before := ts.chart.View()
	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	zoomed := ts.chart.View()
	if zoomed.Auto || zoomed.From == before.From {
		t.Fatalf("the zoom left the view %+v", zoomed)
	}
	pre := ts.chart.Scales()
	ts.chart.SetAutoScale(true) // as a double click on the price axis does
	ts.scalesEntry("scale price", pre)
	ts.settle()
	if !ts.toolShown("tool:zoomout") {
		t.Error("fitting the scale forgot the zoom")
	}
	ts.undoKey()
	ts.settle()
	if v := ts.chart.View(); v.Auto || v.From != zoomed.From || v.To != zoomed.To || v.Prices != zoomed.Prices {
		t.Errorf("after the first undo the view is %+v, want the zoomed %+v", v, zoomed)
	}
	ts.undoKey()
	ts.settle()
	// The left edge follows the plot's width, which the price axis's labels change by a bar.
	if v := ts.chart.View(); v.Auto != before.Auto || math.Abs(v.From-before.From) > 1.5 || v.To != before.To {
		t.Errorf("after the second undo the view is %+v, want %+v", v, before)
	}
	if ts.toolShown("tool:zoomout") {
		t.Error("Zoom out is shown with the zoom undone")
	}
}

// A switch to or from a chart type whose bars aren't the symbol's own, as Renko's bricks, forgets the zooms:
// their bars are others. One between two types on the symbol's bars keeps them.
func TestATypeChangeOffTheBarsForgetsTheZooms(t *testing.T) {
	ts, _ := drawShell(t)
	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	ts.setType(chart.Bars)
	ts.settle()
	if !ts.toolShown("tool:zoomout") {
		t.Error("candles to bars forgot the zoom")
	}
	ts.setType(chart.Renko)
	ts.settle()
	if ts.toolShown("tool:zoomout") || ts.undoTip(true).Name == "Undo zoom" {
		t.Error("the zoom outlived Renko")
	}
	ts.setType(chart.Candles)
	ts.settle()
	ts.zoomBox(0.3, 0.6, 0.6, 0.3)
	ts.setType(chart.Kagi)
	ts.settle()
	if ts.toolShown("tool:zoomout") {
		t.Error("the zoom outlived Kagi")
	}
}

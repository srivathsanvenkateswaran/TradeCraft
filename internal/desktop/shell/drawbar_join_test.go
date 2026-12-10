package shell

import (
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
)

// The drawing column (PR 3) with the tools of PR 4 and 6 to 9, none of them a test's stand-in.

// The column has a button for the cursors, one for each of TradingView's five groups the app has, and Measure
// and Zoom in; every one of the seventeen tools is a row of its group's flyout, and a click on the row arms it
// and puts it on the group's button.
func TestTheColumnArmsAllSeventeenTools(t *testing.T) {
	ts := barShell(t, nil)
	if got, want := ts.groupKeys(barTools), []string{"cursor", "group:trend", "group:fib", "group:forecast", "group:shapes", "group:annotation"}; !slices.Equal(got, want) {
		t.Fatalf("the first group is %v, want %v", got, want)
	}
	if got, want := ts.groupKeys(barSingles), []string{"tool:measure", "tool:zoomin"}; !slices.Equal(got, want) {
		t.Fatalf("the second group is %v, want %v", got, want)
	}
	n := 0
	for _, info := range drawings.Catalogue() {
		if !info.Saved {
			continue
		}
		n++
		if !drawings.Built(info.ID) {
			t.Errorf("%s isn't built", info.ID)
			continue
		}
		key := "group:" + groupNames[info.Group]
		r := ts.barItem(t, key).rect
		ts.w.Click(float32(r.Max.X-3), float32(r.Min.Y+r.Max.Y)/2) // the strip at its right edge
		ts.w.Frame()
		row, ok := ts.w.FindButtonIn(info.Name, ts.bar.menu.menu.Rect())
		if !ok {
			t.Errorf("%s's flyout has no row %q", key, info.Name)
			ts.w.Press(escKey, 0)
			continue
		}
		ts.w.Click(centre(row))
		ts.w.Frame()
		if ts.chart.Tool() != info.ID {
			t.Errorf("the row %q armed %q", info.Name, ts.chart.Tool())
		}
		if b := ts.barItem(t, key).b; !b.Active || b.Tip.Name != info.Name {
			t.Errorf("with %s armed its group's button shows %q, active %v", info.ID, b.Tip.Name, b.Active)
		}
		ts.w.Press(escKey, 0)
		ts.w.Frame()
		if ts.chart.Tool() != "" {
			t.Errorf("Esc left %q armed", ts.chart.Tool())
		}
	}
	if n != 17 {
		t.Errorf("the catalogue has %d saved tools", n)
	}
}

const escKey = key.NameEscape

// Measure from its button: two presses fix the box, the next takes it away, and the button is active while it
// is armed alone.
func TestMeasureFromTheColumn(t *testing.T) {
	ts := barShell(t, nil)
	ts.clickBar(t, "tool:measure")
	if !ts.chart.Measuring() || !ts.barItem(t, "tool:measure").b.Active {
		t.Fatalf("the button armed %q", ts.chart.Tool())
	}
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.5, 0.3))
	ts.w.Frame()
	if !ts.chart.MeasureShown() || ts.chart.Measuring() || ts.barItem(t, "tool:measure").b.Active || !ts.barItem(t, "cursor").b.Active {
		t.Errorf("after two presses: shown %v, armed %v", ts.chart.MeasureShown(), ts.chart.Measuring())
	}
	ts.w.Click(ts.inChart(0.2, 0.2))
	ts.w.Frame()
	if ts.chart.MeasureShown() {
		t.Error("the third press left the measure")
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("a measure is an undo step")
	}
}

// Zoom in from its button: two presses zoom, the Zoom out button shows under it, and a click on that puts the
// view back and takes the button away.
func TestZoomInAndOutFromTheColumn(t *testing.T) {
	ts := barShell(t, nil)
	ts.settle()
	before := ts.chart.View()
	ts.clickBar(t, "tool:zoomin")
	if ts.chart.Tool() != "tool:zoomin" {
		t.Fatalf("the button armed %q", ts.chart.Tool())
	}
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.settle()
	zoomed := ts.chart.View()
	if zoomed.To-zoomed.From >= before.To-before.From || zoomed.Auto || ts.chart.Tool() != "" {
		t.Fatalf("after the box the view is %+v, was %+v", zoomed, before)
	}
	if got, want := ts.groupKeys(barSingles), []string{"tool:measure", "tool:zoomin", "tool:zoomout"}; !slices.Equal(got, want) {
		t.Fatalf("after a zoom the second group is %v", got)
	}
	in, out := ts.barItem(t, "tool:zoomin").rect, ts.barItem(t, "tool:zoomout").rect
	if out.Min.Y != in.Max.Y {
		t.Errorf("Zoom out is at %v, Zoom in at %v", out, in)
	}
	ts.clickBar(t, "tool:zoomout")
	ts.settle()
	if v := ts.chart.View(); v.To != before.To || v.Auto != before.Auto {
		t.Errorf("after Zoom out the view is %+v, was %+v", v, before)
	}
	if _, ok := ts.barItemFor("tool:zoomout"); ok {
		t.Error("Zoom out is still there")
	}
	if tip := ts.undoTip(true); tip.Name != "Undo zoom out" {
		t.Errorf("the Undo button reads %q", tip.Name)
	}
}

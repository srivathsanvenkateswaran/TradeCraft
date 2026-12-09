package shell

import (
	"testing"

	"gioui.org/io/key"
)

// ⌥⇧R arms Rectangle (measurements 25.1), and two presses write one.
func TestAltShiftRArmsTheRectangle(t *testing.T) {
	ts, writes := drawShell(t)
	ts.w.Press("R", key.ModAlt|key.ModShift)
	if ts.chart.Tool() != "rect" {
		t.Fatalf("⌥⇧R armed %q", ts.chart.Tool())
	}
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	ds := ts.savedDrawings(btc)
	if *writes != 1 || len(ds) != 3 || *ds[2].Type != "rect" || *ds[2].Color != "#9c27b0" {
		t.Errorf("%d writes; the drawings are %v", *writes, drawingIDs(ds))
	}
	if !PageHasAltShift("R") || PageHasAltShift("T") {
		t.Error("a page doesn't take ⌥⇧R alone")
	}
}

// The column's ruler: useTool arms Measure, two presses show it and disarm, and nothing is written or put
// on the undo stack.
func TestUseToolArmsMeasure(t *testing.T) {
	ts, writes := drawShell(t)
	ts.useTool("tool:measure")
	if ts.chart.Tool() != "tool:measure" || !ts.chart.Measuring() {
		t.Fatalf("useTool armed %q", ts.chart.Tool())
	}
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	if ts.chart.Tool() != "" || ts.chart.Measuring() || !ts.chart.MeasureShown() {
		t.Errorf("after two presses: tool %q, measuring %v, shown %v", ts.chart.Tool(), ts.chart.Measuring(), ts.chart.MeasureShown())
	}
	if *writes != 0 || len(ts.savedDrawings(btc)) != 2 {
		t.Errorf("%d writes", *writes)
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("the measure is on the undo stack")
	}
	// The next click removes it, and writes nothing either.
	ts.w.Click(ts.inChart(0.5, 0.5))
	if ts.chart.MeasureShown() || *writes != 0 {
		t.Errorf("after the third click: shown %v, %d writes", ts.chart.MeasureShown(), *writes)
	}
}

// The column shows the ruler once Measure is built.
func TestMeasureIsShown(t *testing.T) {
	ts, _ := drawShell(t)
	if !ts.toolShown("tool:measure") {
		t.Error("Measure isn't shown")
	}
}

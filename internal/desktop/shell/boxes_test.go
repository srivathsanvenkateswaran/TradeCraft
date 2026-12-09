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

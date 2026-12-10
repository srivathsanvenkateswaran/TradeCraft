package shell

import (
	"testing"
	"time"
)

// The navigation buttons show over the chart's foot with the pointer near them, with their names as tooltips;
// Reset chart view's has ⌥ R.
func TestNavButtonTooltips(t *testing.T) {
	ts, _ := drawShell(t)
	r := ts.regions.chart
	ts.w.Move(float32(r.Min.X+r.Dx()/2-30), float32(r.Max.Y-120))
	ts.w.Advance(time.Second)
	if name, _, ok := ts.chart.NavTip(); ok {
		t.Fatalf("a tooltip %q before the pointer is on a button", name)
	}
	found := false
	for x := r.Min.X + r.Dx()/2 - 150; x < r.Min.X+r.Dx()/2+150 && !found; x += 4 {
		ts.w.Move(float32(x), float32(r.Max.Y-80))
		if name, _, ok := ts.chart.NavTip(); ok && name == "Zoom in" {
			found = true
		}
	}
	if !found {
		t.Fatal("no Zoom in button along the row")
	}
	ts.w.Advance(2 * time.Second)
	if _, ok := ts.w.Find("Zoom in"); !ok {
		t.Error("the tooltip doesn't show")
	}
}

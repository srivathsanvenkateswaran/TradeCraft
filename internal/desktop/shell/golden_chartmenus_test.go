//go:build golden

package shell

import (
	"testing"

	"gioui.org/io/key"
)

// onRow rests the pointer on the open menu's or submenu's row with that label.
func (ts *testShell) onRow(t *testing.T, label string) {
	t.Helper()
	r, ok := ts.w.FindButton(label)
	if !ok {
		t.Fatalf("no row %q", label)
	}
	ts.w.Move(float32(r.Min.X+r.Dx()/3), float32(r.Min.Y+r.Dy()/2))
	ts.w.Frame()
}

func init() {
	goldenPoses["chart-menu"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		r := ts.regions.chart
		ts.w.RightClick(float32(r.Min.X)+500*s, float32(r.Min.Y)+260*s)
		ts.w.Frame()
		ts.onRow(t, menuChartSettings)
	}}
	goldenPoses["scale-menu"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		ts.w.Press("L", key.ModAlt)
		r := ts.regions.chart
		x, y := float32(r.Max.X)-20*s, float32(r.Min.Y)+260*s
		ts.w.Drag(x, y, x, y+40*s, 4)
		ts.w.RightClick(x, y)
		ts.w.Frame()
		ts.onRow(t, menuIndexed)
	}}
	goldenPoses["time-menu"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		r := ts.regions.chart
		ts.w.RightClick(float32(r.Min.X)+400*s, float32(r.Max.Y)-10*s)
		ts.w.Frame()
		ts.onRow(t, menuTimeZone)
		ts.onRow(t, "UTC")
	}}
}

//go:build golden

package shell

import (
	"testing"
	"time"

	"tradecraft/internal/state"
)

func init() {
	// A Trendline over the last bars was just drawn: Undo is enabled, and the pointer has rested on it.
	goldenPoses["undo"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		bars, err := goldenBars()
		if err != nil {
			t.Fatal(err)
		}
		a, b := bars[len(bars)-80], bars[len(bars)-20]
		id, typ, col := "g1", "trend", "#2962ff"
		t0, t1 := float64(a.Time), float64(b.Time)
		ts.editDrawings("create trendline", func(list []state.Drawing) []state.Drawing {
			return append(list, state.Drawing{ID: &id, Type: &typ, Color: &col,
				Points: []state.Point{{Time: &t0, Price: &a.Low}, {Time: &t1, Price: &b.High}}})
		})
		ts.w.Frame()
		x, y := centre(button(t, ts.w, "Undo create trendline"))
		ts.w.Move(x, y)
		ts.w.Advance(time.Second)
	}}
	// A Text was just placed in the middle of the chart: its box is open, empty, with "Add text" at half the
	// text's opacity and the caret, which is on in the frame the box opens.
	goldenPoses["textbox"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		ts.armTool("text")
		r := ts.regions.chart
		ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
		ts.w.Frame()
		if !ts.text.open {
			t.Fatal("the text box isn't open")
		}
	}}
}

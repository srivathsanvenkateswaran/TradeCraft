//go:build golden

package shell

import (
	"testing"
	"time"

	"tradecraft/internal/state"
)

// oneSelectedTrendline draws a Trendline over the last bars and selects it.
func oneSelectedTrendline(t *testing.T, ts *testShell) {
	t.Helper()
	bars, err := goldenBars()
	if err != nil {
		t.Fatal(err)
	}
	a, b := bars[len(bars)-90], bars[len(bars)-40]
	id, typ, col := "g1", "trend", "#2962ff"
	t0, t1 := float64(a.Time), float64(b.Time)
	ts.editDrawings("create trendline", func(list []state.Drawing) []state.Drawing {
		return append(list, state.Drawing{ID: &id, Type: &typ, Color: &col,
			Points: []state.Point{{Time: &t0, Price: &a.Low}, {Time: &t1, Price: &b.High}}})
	})
	ts.w.Frame()
	ts.chart.Select("g1")
	ts.w.Frame()
	if !ts.tbar.shown {
		t.Fatal("the toolbar doesn't show")
	}
}

// awayFrom rests the pointer on the chart far from the line and the popups.
func awayFrom(ts *testShell, s float32) {
	ts.w.Move(200*s, 700*s)
	ts.w.Frame()
}

func init() {
	goldenPoses["draw-toolbar"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		oneSelectedTrendline(t, ts)
		for _, c := range ts.tbar.controls {
			if c.area.Label == "Line tool width" {
				ts.w.Move(float32(c.rect.Min.X+c.rect.Dx()/2), float32(c.rect.Min.Y+c.rect.Dy()/2))
			}
		}
		ts.w.Advance(time.Second)
	}}
	goldenPoses["draw-toolbar-colour"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		ts.prefs.change(func(p *Prefs) bool { p.Draw.Colors = []string{"#ff8800"}; return true })
		oneSelectedTrendline(t, ts)
		ts.clickToolbar(t, "Line tool colors")
		p := ts.tbar.palette.Rect()
		x, y := float32(p.Min.X)+(12+6+0.5*157)*s, float32(p.Min.Y)+(288+5)*s
		ts.w.Click(x, y)
		ts.w.Frame()
		ts.w.Move(float32(p.Max.X)+200*s, float32(p.Max.Y))
		ts.w.Frame()
	}}
	goldenPoses["draw-toolbar-width"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		oneSelectedTrendline(t, ts)
		ts.clickToolbar(t, "Line tool width")
		awayFrom(ts, s)
	}}
	goldenPoses["draw-toolbar-style"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		oneSelectedTrendline(t, ts)
		ts.clickToolbar(t, "Style")
		awayFrom(ts, s)
	}}
	goldenPoses["draw-toolbar-locked"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		oneSelectedTrendline(t, ts)
		ts.clickToolbar(t, "Lock")
		awayFrom(ts, s)
	}}
	settings := func(tab string) func(t *testing.T, ts *testShell, s float32) {
		return func(t *testing.T, ts *testShell, s float32) {
			oneSelectedTrendline(t, ts)
			ts.clickToolbar(t, "Settings")
			ts.w.Frame()
			if tab != "" {
				ts.clickButton(t, tab)
			}
			awayFrom(ts, s)
		}
	}
	goldenPoses["draw-settings-style"] = goldenScene{pose: settings("")}
	goldenPoses["draw-settings-text"] = goldenScene{pose: settings("Text")}
	goldenPoses["draw-settings-coordinates"] = goldenScene{pose: settings("Coordinates")}
	goldenPoses["draw-menu"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		oneSelectedTrendline(t, ts)
		x, y := ts.onDrawing(t, "g1")
		ts.w.RightClick(x, y)
		ts.w.Frame()
		r, ok := ts.w.FindButtonIn("Remove", ts.dmenu.menu.Rect())
		if !ok {
			t.Fatal("no Remove row")
		}
		ts.w.Move(float32(r.Min.X)+40*s, float32(r.Min.Y+r.Max.Y)/2)
		ts.w.Frame()
	}}
}

//go:build golden

package shell

import (
	"errors"
	"testing"

	"tradecraft/internal/state"
)

// toolsXDrawings draws three Trendlines over the last bars: g1, g2 hidden and g3 locked.
func toolsXDrawings(t *testing.T, ts *testShell) {
	t.Helper()
	bars, err := goldenBars()
	if err != nil {
		t.Fatal(err)
	}
	n := len(bars)
	typ, col := "trend", "#2962ff"
	line := func(id string, from, to int, hidden, locked bool) state.Drawing {
		a, b := bars[n-from], bars[n-to]
		t0, t1 := float64(a.Time), float64(b.Time)
		d := state.Drawing{ID: &id, Type: &typ, Color: &col, Points: []state.Point{{Time: &t0, Price: &a.Low}, {Time: &t1, Price: &b.High}}}
		if hidden {
			d.Hidden = new(true)
		}
		if locked {
			d.Locked = new(true)
		}
		return d
	}
	ts.editDrawings("create trendline", func(list []state.Drawing) []state.Drawing {
		return append(list, line("g1", 90, 40, false, false), line("g2", 120, 70, true, false), line("g3", 60, 20, false, true))
	})
	ts.w.Frame()
}

func init() {
	goldenPoses["objecttree"] = goldenScene{pane: studiesPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		toolsXDrawings(t, ts)
		ts.openObjectTree(0)
		ts.w.Frame()
		ts.w.Frame()
		_, r := ts.treeXRow(t, "drawing:g1")
		ts.w.Click(float32(r.Min.X)+100*s, float32(r.Min.Y+r.Dy()/2))
		ts.w.Frame()
		ts.w.Frame()
	}}
	goldenPoses["datawindow"] = goldenScene{pane: studiesPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		ts.openObjectTree(1)
		ts.w.Frame()
		ts.w.Move(ts.inChart(0.55, 0.3))
		ts.w.Frame()
		ts.w.Frame()
	}}
	files := &codeEdXFiles{files: map[string]string{"ribbon.js": codeEdXRibbon}}
	goldenPoses["editor"] = goldenScene{config: func(cfg *Config) { cfg.Custom = files }, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.openRailPage(editorID)
		ts.toolsXSettle(t)
		files.saveErr = errors.New(`Expected identifier but found "," (line 9, column 3)`)
		press(t, ts.w, "Save")
		ts.toolsXSettle(t)
		files.saveErr = nil
		ts.w.Move(200*s, 700*s)
		ts.w.Frame()
	}}
}

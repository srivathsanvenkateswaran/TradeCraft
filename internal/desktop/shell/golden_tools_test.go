//go:build golden

package shell

import (
	"errors"
	"image"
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
	goldenPoses["snapshot-menu"] = goldenScene{crop: image.Pt(1280, 220), config: func(cfg *Config) { cfg.Images, cfg.Files = &snapXImages{}, &fakeFiles{} },
		pose: func(t *testing.T, ts *testShell, s float32) {
			press(t, ts.w, snapshotName)
			ts.w.Frame()
			r, ok := ts.w.Find("Download image")
			if !ok {
				t.Fatal("no Download image row")
			}
			ts.w.Move(float32(r.Min.X)+20*s, float32(r.Min.Y)+6*s)
			ts.w.Frame()
		}}
	goldenPoses["export-data"] = goldenScene{pane: studiesPane, config: func(cfg *Config) { cfg.Files = &fakeFiles{} },
		pose: func(t *testing.T, ts *testShell, s float32) {
			waitForStudies(t, ts)
			ts.update(func(st *state.State) {
				writeCSVSettings(st, csvOptions{Time: "custom", Pattern: "DD/MM/YYYY HH:mm", UTC: true, Delimiter: ";", Header: true, Off: []string{"volume"}})
			})
			ts.menuXRow(t, MenuLayouts, "exportdata", "Export chart data…")
			ts.w.Frame()
		}}
	goldenPoses["ptq-tab"] = goldenScene{config: func(cfg *Config) { cfg.PTQ = &ptqTabXPTQ{connected: true} },
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.setBottomHeight(460)
			ts.menuXRow(t, MenuMain, "ptq", "PTQ")
			ts.toolsXSettle(t)
			ts.w.Move(200*s, 100*s)
			ts.w.Frame()
		}}
}

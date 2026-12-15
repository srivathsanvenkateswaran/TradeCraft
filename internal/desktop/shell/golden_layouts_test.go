//go:build golden

package shell

import (
	"image"
	"testing"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/state"
)

// dailyLayouts names the scene's layout Daily, and makes Weekly and Swing beside it, Daily
// opened again last.
func dailyLayouts(t *testing.T, ts *testShell) {
	t.Helper()
	ts.saveLayoutAs("Daily")
	daily := ts.layoutID
	ts.saveLayoutAs("Weekly")
	ts.newLayout("Swing")
	ts.openLayout(daily)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	// The scene's clock stands still, and the ids are drawn at random: the times are a minute apart, so that the
	// rows' order is the same in every picture.
	ts.store.Update("test", func(st *state.State) {
		for _, id := range st.Layouts.Keys() {
			l, _ := st.Layouts.Get(id)
			at := map[string]float64{"Daily": 3, "Weekly": 2, "Swing": 1}[*l.Name] * 60000
			u, o := *l.Updated-4*60000+at, *l.Opened-4*60000+at
			l.Updated, l.Opened = &u, &o
			st.Layouts.Set(id, l)
		}
	})
	ts.w.Frame()
}

func init() {
	goldenPoses["layouts-unsaved"] = goldenScene{crop: image.Pt(1280, 84), pose: func(t *testing.T, ts *testShell, _ float32) {
		ts.saveLayoutAs("Daily")
		ts.setAutosave(false)
		ts.setType(chart.Line)
		ts.w.Frame()
	}}
	goldenPoses["layouts-menu"] = goldenScene{crop: image.Pt(1280, 420), pose: func(t *testing.T, ts *testShell, _ float32) {
		dailyLayouts(t, ts)
		press(t, ts.w, "Manage layouts")
		ts.w.Frame()
	}}
	goldenPoses["layouts-save-dialog"] = goldenScene{pose: func(t *testing.T, ts *testShell, _ float32) {
		press(t, ts.w, "Unnamed")
		ts.w.Frame()
		ts.w.Type("Weekly")
		ts.w.Frame()
	}}
	goldenPoses["layouts-rename"] = goldenScene{pose: func(t *testing.T, ts *testShell, _ float32) {
		ts.saveLayoutAs("Daily")
		ts.askLayoutName(nameRenameLayout)
		ts.w.Frame()
		ts.w.Frame()
	}}
	goldenPoses["layouts-globe-menu"] = goldenScene{crop: image.Pt(420, 800), pose: func(t *testing.T, ts *testShell, _ float32) {
		ts.setDrawingsSync(syncLayout)
		ts.w.Frame()
		ts.openStrip(t, "sync")
	}}
	goldenPoses["layouts-load"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		dailyLayouts(t, ts)
		ts.openLoadDialog()
		ts.w.Frame()
		r, ok := ts.w.Find("Weekly")
		if !ok {
			t.Fatal("no Weekly in the dialog")
		}
		ts.w.Move(centre(r))
		ts.w.Frame()
	}}
}

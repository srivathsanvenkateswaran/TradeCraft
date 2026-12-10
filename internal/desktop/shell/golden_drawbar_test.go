//go:build golden

package shell

import (
	"testing"
	"time"

	"tradecraft/internal/state"
)

// restOn moves the pointer to dp (x, y) of the column's button key and waits for its tooltip.
func restOn(t *testing.T, ts *testShell, key string, x, y, s float32) {
	t.Helper()
	r := ts.barItem(t, key).rect
	ts.w.Move(float32(r.Min.X)+x*s, float32(r.Min.Y)+y*s)
	ts.w.Advance(time.Second)
}

// threeTrendlines draws three Trendlines over the last bars.
func threeTrendlines(t *testing.T, ts *testShell) {
	t.Helper()
	bars, err := goldenBars()
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range []int{120, 80, 40} {
		a, b := bars[len(bars)-k], bars[len(bars)-k+30]
		id, typ, col := "g"+string(rune('1'+i)), "trend", "#2962ff"
		t0, t1 := float64(a.Time), float64(b.Time)
		ts.editDrawings("create trendline", func(list []state.Drawing) []state.Drawing {
			return append(list, state.Drawing{ID: &id, Type: &typ, Color: &col,
				Points: []state.Point{{Time: &t0, Price: &a.Low}, {Time: &t1, Price: &b.High}}})
		})
	}
	ts.w.Frame()
}

func init() {
	// Every tool is built, so the groups and the flyouts are whole. Zoom out shows only after a zoom, which
	// drawbar-zoomed alone has.
	built := func(t *testing.T, ts *testShell) { ts.w.Frame() }
	goldenPoses["drawbar-zoomed"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		ts.clickBar(t, "tool:zoomin")
		ts.w.Click(ts.inChart(0.45, 0.7))
		ts.w.Click(ts.inChart(0.8, 0.2))
		ts.w.Frame()
		ts.w.Frame()
		restOn(t, ts, "tool:zoomout", 20, 19, s)
	}}
	goldenPoses["drawbar"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		built(t, ts)
		restOn(t, ts, "group:trend", 20, 19, s)
	}}
	goldenPoses["drawbar-armed"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		built(t, ts)
		ts.clickBar(t, "group:trend")
		restOn(t, ts, "group:trend", 46, 19, s)
	}}
	goldenPoses["drawbar-trend"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		built(t, ts)
		ts.openStrip(t, "group:trend")
		r, ok := ts.w.FindButtonIn("Horizontal line", ts.bar.menu.menu.Rect())
		if !ok {
			t.Fatal("no Horizontal line row")
		}
		ts.w.Move(float32(r.Min.X)+40*s, float32(r.Min.Y+r.Max.Y)/2)
		ts.w.Advance(time.Second)
	}}
	goldenPoses["drawbar-forecast"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		built(t, ts)
		ts.openStrip(t, "group:forecast")
		ts.w.Move(float32(ts.bar.menu.menu.Rect().Max.X)+200*s, 400*s)
		ts.w.Frame()
	}}
	goldenPoses["drawbar-cursors"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		built(t, ts)
		ts.pickRow(t, "cursor", "Dot")
		ts.openStrip(t, "cursor")
		ts.w.Move(float32(ts.bar.menu.menu.Rect().Max.X)+200*s, 400*s)
		ts.w.Frame()
	}}
	goldenPoses["drawbar-toggles"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		built(t, ts)
		ts.pickRow(t, "magnet", "Strong magnet")
		for _, key := range []string{"keep", "lock", "hide"} {
			ts.clickBar(t, key)
		}
		ts.w.Move(600*s, 400*s)
		ts.w.Frame()
	}}
	goldenPoses["drawbar-remove"] = goldenScene{pane: `,"indicators":[{"uid":"r1","id":"rsi","params":{}}]`,
		pose: func(t *testing.T, ts *testShell, s float32) {
			built(t, ts)
			threeTrendlines(t, ts)
			ts.pickRow(t, "remove", "Always remove locked drawings")
			r, _ := ts.w.FindButtonIn("Remove 3 drawings", ts.bar.menu.menu.Rect())
			ts.w.Move(float32(r.Min.X)+40*s, float32(r.Min.Y+r.Max.Y)/2)
			ts.w.Frame()
		}}
}

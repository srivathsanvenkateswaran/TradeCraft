package main

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/state"
)

// quietStdout keeps a measurement's report, which goes to standard output, out of the test's.
func quietStdout(t *testing.T) {
	t.Helper()
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = null
	t.Cleanup(func() { os.Stdout = stdout; null.Close() })
}

// -sync-click gives the measured grid time sync, and charts on the same stretch of time: each chart's bars end
// a fortieth of the limit before the one before it, so that the 16 charts have 1,875 hours in common and a
// click's moment is on every chart. The window then clicks the last chart in every other frame, and each click
// moves the other 15 (docs/desktop-perf.md, "Stage 3: many charts").
func TestShellSyncClickFlag(t *testing.T) {
	noServer(t)
	quietStdout(t)
	o := mustParse(t, "-shell", "-fixture", fixtureFile, "-grid", "16c4", "-sync-click")
	if !o.syncClick {
		t.Fatal("-sync-click isn't set")
	}
	m, w := openTestMeasured(t, o)
	var timeSync bool
	var panes []string
	m.state.View(func(st *state.State) {
		if l, ok := st.Layouts.Get("perf"); ok && l.Sync != nil && l.Sync.Time != nil {
			timeSync = *l.Sync.Time
		}
		for _, p := range st.Panes {
			panes = append(panes, *p.Symbol)
		}
	})
	if !timeSync || len(panes) != 16 || panes[3] != fixture.Symbol+"~3/40" {
		t.Fatalf("time sync %v, panes %q", timeSync, panes)
	}
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	d := fixtureData{bars}
	a, _ := d.Candles(context.Background(), fixture.Symbol, fixture.Tf, 3000)
	b, _ := d.Candles(context.Background(), fixture.Symbol+"~3/40", fixture.Tf, 3000)
	if len(b.Candles) != 3000 || b.Candles[2999].Time != a.Candles[2999-225].Time {
		t.Error("the fourth chart's bars don't end 225 bars earlier")
	}

	// The clicks, as the window makes them, until the measurement ends.
	was := syncClickFor
	syncClickFor = 400 * time.Millisecond
	t.Cleanup(func() { syncClickFor = was })
	sc := m.syncClick
	if sc == nil {
		t.Fatal("no measurement")
	}
	for range 50 {
		sc.beforeFrame(m.shell)
		if w.Frame(); sc.frameDone(m.shell, time.Millisecond, 2*time.Millisecond) {
			break
		}
	}
	for range 400 {
		sc.beforeFrame(m.shell)
		w.Frame()
		if sc.frameDone(m.shell, time.Millisecond, 2*time.Millisecond) {
			if sc.clicks < 4 || sc.perClick < 0.9 || sc.perClick > 1.1 {
				t.Errorf("%d clicks, %.2f body builds per chart and click", sc.clicks, sc.perClick)
			}
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !sc.done {
		t.Fatal("the measurement didn't end")
	}

	// -sync-hover is the same run with the pointer alone: it moves the crosshair between the two places, the
	// synced crosshair follows on the others, and no chart builds its body.
	oh := mustParse(t, "-shell", "-fixture", fixtureFile, "-grid", "16c4", "-sync-click", "-sync-hover")
	mh, wh := openTestMeasured(t, oh)
	sh := mh.syncClick
	if sh == nil || !sh.hoverOnly {
		t.Fatal("-sync-hover isn't set")
	}
	for range 450 {
		sh.beforeFrame(mh.shell)
		wh.Frame()
		if sh.frameDone(mh.shell, time.Millisecond, 2*time.Millisecond) && sh.done {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !sh.done || sh.clicks < 4 || sh.perClick != 0 {
		t.Errorf("hover only: done %v, %d moves, %.2f body builds per chart and move", sh.done, sh.clicks, sh.perClick)
	}

	for _, args := range []string{"-fixture x -sync-click", "-shell -fixture x -sync-click", "-shell -fixture x -grid 4 -sync-hover", "-shell -fixture x -grid 4 -sync-click -bench 5s",
		"-shell -fixture x -grid 4 -sync-click -idle 10s", "-shell -fixture x -grid 4 -sync-click -replay 10"} {
		if _, err := parseFlags(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("%s was taken", args)
		}
	}
}

// -tabs opens that many tabs of four charts each in the measured window, each on a layout of its own and its
// own slices of the fixture. The window shows each in turn until its charts have their bars, as a user who
// clicks through the tabs would, and goes back to the first: the others are then hidden tabs, which have
// stopped their feeds and keep their charts (docs/desktop-perf.md, "Stage 3: an inactive tab").
func TestShellTabsFlag(t *testing.T) {
	noServer(t)
	quietStdout(t)
	o := mustParse(t, "-shell", "-fixture", fixtureFile, "-tabs", "3")
	if o.tabs != 3 || !o.diag.timing { // perf.sh waits for the first chart frame's line
		t.Fatalf("-tabs is %d, timing %v", o.tabs, o.diag.timing)
	}
	m, w := openTestMeasured(t, o)
	var ids []string
	symbols := map[string]bool{}
	m.state.View(func(st *state.State) {
		ids = st.Layouts.Keys()
		for _, id := range ids {
			l, _ := st.Layouts.Get(id)
			for _, p := range l.Panes {
				symbols[*p.Symbol] = true
			}
		}
	})
	if len(ids) != 3 || len(symbols) != 12 {
		t.Fatalf("layouts %q with %d symbols", ids, len(symbols))
	}
	tb := m.tabs
	if tb == nil || len(tb.shells) != 3 || m.shell.LayoutID() != "t1" {
		t.Fatalf("the tabs aren't open")
	}
	visited := map[string]bool{}
	for range 2000 {
		visited[m.shell.LayoutID()] = true
		if tb.beforeFrame(m) {
			break
		}
		w.Frame()
		time.Sleep(time.Millisecond)
	}
	if !tb.ready || len(visited) != 3 || m.shell.LayoutID() != "t1" {
		t.Fatalf("ready %v after showing %v, and the tab shown is %s", tb.ready, visited, m.shell.LayoutID())
	}
	for i, sh := range tb.shells {
		if sh == nil || sh.Hidden() != (i > 0) {
			t.Errorf("tab %d: hidden is wrong, or it has no shell", i+1)
		}
		if shown, n := sh.ChartsShown(); shown != 4 || n != 4 {
			t.Errorf("tab %d shows %d of %d charts", i+1, shown, n)
		}
	}

	for _, args := range []string{"-fixture x -tabs 3", "-shell -fixture x -tabs 0", "-shell -fixture x -tabs 3 -grid 4",
		"-shell -fixture x -tabs 3 -bench 5s", "-shell -fixture x -tabs 3 -replay 10"} {
		if _, err := parseFlags(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("%s was taken", args)
		}
	}
}

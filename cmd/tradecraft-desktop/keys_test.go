package main

import (
	"context"
	"errors"
	"image"
	"io"
	"log"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// testWindow is the app's window without one on screen: events go in through Gio's router. Its size is
// 1600 by 1088 device pixels at 2×.
type testWindow struct {
	t     *testing.T
	u     *ui
	r     input.Router
	ops   op.Ops
	woken chan struct{}
	// fetched is the loads that asked a provider, such as "5m/3000". They all fail.
	fetched chan string
}

// openWindow starts the app with args and lays out its first frame.
func openWindow(t *testing.T, args ...string) *testWindow {
	t.Helper()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	o := mustParse(t, args...)
	w := &testWindow{t: t, u: o.newUI(), woken: make(chan struct{}, 100), fetched: make(chan string, 100)}
	w.u.loads.wake = func() { w.woken <- struct{}{} }
	w.u.fetch = func(_ context.Context, _, tf string, limit int) (series.Chart, error) {
		w.fetched <- loadLabel(tf, limit)
		return series.Chart{}, errors.New("no network in tests")
	}
	w.u.open(o)
	w.frame()
	return w
}

func (w *testWindow) frame() {
	w.ops.Reset()
	w.u.applyLoad()
	w.u.layout(layout.Context{
		Ops: &w.ops, Source: w.r.Source(), Constraints: layout.Exact(image.Pt(1600, 1088)),
		Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(),
	})
	w.r.Frame(&w.ops)
}

// send lays out a frame after each event.
func (w *testWindow) send(events ...event.Event) {
	for _, e := range events {
		w.r.Queue(e)
		w.frame()
	}
}

func (w *testWindow) press(name key.Name, mods key.Modifiers) {
	w.send(key.Event{Name: name, Modifiers: mods, State: key.Press}, key.Event{Name: name, Modifiers: mods, State: key.Release})
}

// waitForLoad waits for a load to end and lays out a frame with it.
func (w *testWindow) waitForLoad() {
	w.t.Helper()
	select {
	case <-w.woken:
		w.frame()
	case <-time.After(10 * time.Second):
		w.t.Fatal("the load didn't end")
	}
}

// The window looks at its own keys before the chart does, and must leave the chart the ⌥ key, which
// tells it that ⌥L was let go.
func TestWindowLeavesTheChartItsKeys(t *testing.T) {
	w := openWindow(t, "-fixture", fixtureFile)
	w.waitForLoad()
	alt := func(name key.Name) {
		w.send(
			key.Event{Name: key.NameAlt, State: key.Press},
			key.Event{Name: name, Modifiers: key.ModAlt, State: key.Press},
			key.Event{Name: key.NameAlt, State: key.Release},
			key.Event{Name: name, State: key.Release},
		)
	}
	c := w.u.chart
	for _, want := range []scale.Mode{scale.Log, scale.Normal, scale.Log} {
		alt("L")
		if got := c.Mode(); got != want {
			t.Fatalf("mode %d, want %d", got, want)
		}
	}
	// On each type that T goes through, the others work, too.
	for range chart.Types {
		w.press("T", 0)
		c.SetMode(scale.Normal)
		alt("P")
		if c.Mode() != scale.Percent {
			t.Errorf("%s: ⌥P gives mode %d", c.Type().ID(), c.Mode())
		}
		for _, want := range []bool{true, false} {
			if alt("I"); c.Inverted() != want {
				t.Errorf("%s: after ⌥I inverted is %v", c.Type().ID(), c.Inverted())
			}
		}
		at := c.IndexAt(0)
		c.Pan(300)
		w.frame()
		if c.IndexAt(0) > at-20 {
			t.Fatalf("%s: the chart didn't pan", c.Type().ID())
		}
		// The price axis can keep another width, which is worth a bar.
		if alt("R"); math.Abs(c.IndexAt(0)-at) > 1.5 {
			t.Errorf("%s: after ⌥R the left edge is at bar %v, want %v", c.Type().ID(), c.IndexAt(0), at)
		}
	}
}

func TestDevKeys(t *testing.T) {
	w := openWindow(t, "-fixture", fixtureFile, "-small-text-weight", "medium")
	w.waitForLoad()
	c := w.u.chart
	n := len(chart.Types)
	for i := 1; i <= n; i++ {
		if w.press("T", 0); c.Type() != chart.Types[i%n] {
			t.Fatalf("T number %d gives %s, want %s", i, c.Type().ID(), chart.Types[i%n].ID())
		}
	}
	for i := n - 1; i >= 0; i-- {
		if w.press("T", key.ModShift); c.Type() != chart.Types[i] {
			t.Fatalf("Shift+T gives %s, want %s", c.Type().ID(), chart.Types[i].ID())
		}
	}
	dark := c.Theme
	for _, name := range []string{"light", "dark"} {
		if w.press("K", 0); c.Theme.Tokens.Name != name || w.u.theme != c.Theme {
			t.Errorf("after K the chart is %s and the window %s, want %s", c.Theme.Tokens.Name, w.u.theme.Tokens.Name, name)
		}
		if c.Theme.SmallWeight != dark.SmallWeight {
			t.Errorf("K changes the small weight to %v", c.Theme.SmallWeight)
		}
	}
	if c.Theme != dark {
		t.Error("K twice isn't the same theme again")
	}

	typ := c.Type()
	for _, mods := range []key.Modifiers{
		key.ModAlt, key.ModCommand, key.ModCtrl, key.ModSuper,
		key.ModAlt | key.ModShift, key.ModCommand | key.ModShift, key.ModCtrl | key.ModShift,
	} {
		w.press("T", mods)
		w.press("K", mods)
		if c.Type() != typ || c.Theme != dark {
			t.Fatalf("T or K works with %v held", mods)
		}
	}
	if w.press("K", key.ModShift); c.Theme != dark {
		t.Error("Shift+K changes the theme")
	}
}

// 1 to 8 are the buttons of the toolbar, with T and K pressed in between.
func TestNumberKeysPickTheTimeframe(t *testing.T) {
	w := openWindow(t)
	first := <-w.fetched
	if first != "1W/3000" {
		t.Errorf("it starts with %s", first)
	}
	w.waitForLoad()
	for i, want := range []string{"1m/3000", "5m/3000", "1h/3000", "4h/3000", "1D/3000", "1W/3000", "1h/50000", "1m/50000"} {
		w.press("T", 0)
		w.press("K", 0)
		w.press(key.Name(strconv.Itoa(i+1)), 0)
		w.waitForLoad()
		if got := <-w.fetched; got != want {
			t.Errorf("%d loads %s, want %s", i+1, got, want)
		}
	}
	if typ := w.u.chart.Type(); typ != chart.Types[8] {
		t.Errorf("after 8 times T it is %s", typ.ID())
	}
	if got := w.clickToolbar(); len(slices.Compact(got)) != 8 {
		t.Errorf("clicks across the toolbar load %v", got)
	}
}

// clickToolbar clicks along the whole toolbar and returns what that loaded from a provider.
func (w *testWindow) clickToolbar() []string {
	var got []string
	for x := float32(5); x < 1600; x += 10 {
		pos := f32.Pt(x, 44)
		pending := w.u.loads.gen
		w.send(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos},
		)
		if w.u.loads.gen != pending {
			w.waitForLoad()
			got = append(got, <-w.fetched)
		}
	}
	return got
}

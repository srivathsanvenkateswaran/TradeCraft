package main

import (
	"errors"
	"flag"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/font"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
)

// fixtureFile is the checked-in fixture, as -fixture would name it from here.
const fixtureFile = "../../internal/desktop/chart/fixture/" + fixture.FileName

func mustParse(t *testing.T, args ...string) *options {
	t.Helper()
	o, err := parseFlags(args, io.Discard)
	if err != nil {
		t.Fatalf("%q: %v", args, err)
	}
	return o
}

func TestFlagsBuildTheChart(t *testing.T) {
	type settings struct {
		typ              chart.Type
		theme            string
		mode             scale.Mode
		inverted, volume bool
		paths            bool
		weight           font.Weight
	}
	for _, tc := range []struct {
		args string
		want settings
	}{
		{"", settings{chart.Candles, "dark", scale.Normal, false, true, false, font.Normal}},
		{"-type renko -theme light -scale log -inverted", settings{chart.Renko, "light", scale.Log, true, true, false, font.Normal}},
		{"-type pnf -scale percent -volume=false -paths", settings{chart.PointFigure, "dark", scale.Percent, false, false, true, font.Normal}},
		{"-theme dark -scale indexed -small-text-weight medium", settings{chart.Candles, "dark", scale.Indexed, false, true, false, font.Medium}},
		{"-scale normal -small-text-weight semibold -theme light", settings{chart.Candles, "light", scale.Normal, false, true, false, font.SemiBold}},
		{"-small-text-weight regular", settings{chart.Candles, "dark", scale.Normal, false, true, false, font.Normal}},
	} {
		u := mustParse(t, strings.Fields(tc.args)...).newUI()
		c := u.chart
		got := settings{c.Type(), c.Theme.Tokens.Name, c.Mode(), c.Inverted(), c.ShowVolume, c.BatchPaths, c.Theme.SmallWeight}
		if got != tc.want {
			t.Errorf("%q: %+v, want %+v", tc.args, got, tc.want)
		}
		if u.theme != c.Theme {
			t.Errorf("%q: the window and the chart have different themes", tc.args)
		}
	}
	for _, typ := range chart.Types {
		if got := mustParse(t, "-type", typ.ID()).newUI().chart.Type(); got != typ {
			t.Errorf("-type %s is %s", typ.ID(), got.ID())
		}
	}
}

func TestFlagErrors(t *testing.T) {
	var ids []string
	for _, typ := range chart.Types {
		ids = append(ids, typ.ID())
	}
	for _, tc := range []struct {
		args string
		want []string // all in the error
	}{
		{"-type heikinashi", append(ids, "heikinashi")},
		{"-type", []string{"-type"}},
		{"-theme blue", []string{"blue", "dark", "light"}},
		{"-scale linear", []string{"linear", "normal", "log", "percent", "indexed"}},
		{"-small-text-weight bold", []string{"bold", "regular", "medium", "semibold"}},
		{"-crosshair 0.5", []string{"-crosshair", "0.5"}},
		{"-bench fast", []string{"-bench", "fast"}},
		{"-bench -1s", []string{"-bench"}},
		{"-idle -1s", []string{"-idle"}},
		{"-bench-bars 1280", []string{"-bench-bars", "-bench"}},
		{"-bench-hold 30s", []string{"-bench-hold", "-bench"}},
		{"-bench-zoomed-out", []string{"-bench-zoomed-out", "-bench"}},
		{"-bench 5s -bench-bars -5", []string{"-bench-bars"}},
		{"-bench 5s -bench-hold -5s", []string{"-bench-hold"}},
		{"-bench 5s -bench-bars 1280 -bench-zoomed-out", []string{"-bench-bars", "-bench-zoomed-out"}},
		{"-bench 5s -idle 5s", []string{"-bench", "-idle"}},
		{"-fixture x -symbol BINANCE:ETHUSDT", []string{"-fixture", "-symbol"}},
		{"-fixture x -tf 1D", []string{"-fixture", "-tf"}},
		{"-fixture x -limit 10", []string{"-fixture", "-limit"}},
		{"-volume false -type renko", []string{"false"}}, // the flags after it would be lost
	} {
		_, err := parseFlags(strings.Fields(tc.args), io.Discard)
		if err == nil {
			t.Errorf("%q: no error", tc.args)
			continue
		}
		for _, s := range tc.want {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("%q: %q doesn't name %s", tc.args, err, s)
			}
		}
	}
	// A script's empty variable must not end up on the network.
	if _, err := parseFlags([]string{"-fixture", ""}, io.Discard); err == nil {
		t.Error("an empty -fixture is no error")
	}
	var help strings.Builder
	if _, err := parseFlags([]string{"-h"}, &help); !errors.Is(err, flag.ErrHelp) || !strings.Contains(help.String(), "-small-text-weight") {
		t.Errorf("-h: %v, and it prints %q", err, help.String())
	}
}

// The measurement hooks are only there when a flag asks for one of them.
func TestDiagIsOffByDefault(t *testing.T) {
	for args, want := range map[string]bool{
		"": false, "-type renko -fixture x -specimen": false, "-bench 5s": true, "-idle 5s": true, "-crosshair 0.5,0.5": true, "-timing": true,
	} {
		if got := mustParse(t, strings.Fields(args)...).newUI().diag != nil; got != want {
			t.Errorf("%q: diag is on: %v", args, got)
		}
	}
}

// With -bench-bars and -bench-zoomed-out the benchmark pans and keeps the bar spacing. It stays on the
// bars, also for the types that make few of them.
func TestBenchPansOverTheBars(t *testing.T) {
	for _, args := range [][]string{{"-bench-bars", "1280"}, {"-bench-zoomed-out"}} {
		for _, typ := range chart.Types {
			w := openWindow(t, append(args, "-bench", "15s", "-fixture", fixtureFile, "-type", typ.ID())...)
			w.waitForLoad()
			c, d := w.u.chart, w.u.diag
			bars := len(chart.DisplayBars(typ, c.Data().Bars))
			want := min(bars, 1280)
			if args[0] == "-bench-zoomed-out" {
				want = min(bars, int(c.PlotWidth()/scale.MinSpacing))
			}
			lo, hi := math.Inf(1), math.Inf(-1) // the bar at the left edge
			spacing, moved := 0.0, 0
			const frames = 90
			for i := range frames {
				d.benchStart = time.Now().Add(-time.Duration(i) * 15 * time.Second / frames)
				before := c.IndexAt(0)
				if !d.step(w.u) {
					t.Fatal("not benchmarking")
				}
				w.frame()
				at := c.IndexAt(0)
				lo, hi = min(lo, at), max(hi, at)
				if i == 0 {
					spacing = c.Spacing()
				} else if at != before {
					moved++
				}
				if c.Spacing() != spacing {
					t.Fatalf("%v %s: the spacing went from %v to %v", args, typ.ID(), spacing, c.Spacing())
				}
				// The price axis can get wider, and a type whose bars are all in view loses a tenth of them.
				if n := c.VisibleBars(); n < want*85/100 || n > want+2 {
					t.Fatalf("%v %s: %d bars in view, want about %d", args, typ.ID(), n, want)
				}
			}
			if moved < frames*9/10 || (hi-lo)*spacing < 50 {
				t.Errorf("%v %s: it moved in %d frames, between bar %v and %v", args, typ.ID(), moved, lo, hi)
			}
		}
	}
}

// Idle CPU and frames are counted after the wait, and not from the start.
func TestMeasureIdle(t *testing.T) {
	if _, ok := cpuTime(); !ok {
		t.Skip("no CPU time on this system")
	}
	d := &diag{}
	burn := func(dur time.Duration) {
		for t0 := time.Now(); time.Since(t0) < dur; {
		}
	}
	const wait, measured = 400 * time.Millisecond, 400 * time.Millisecond
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.frames.Add(5)
		burn(wait * 3 / 4)
		time.Sleep(wait / 2) // into the part that is measured
		d.frames.Add(3)
		burn(50 * time.Millisecond)
	}()
	cpu, frames := d.measureIdle(wait, measured)
	<-done
	if frames != 3 || cpu < 10*time.Millisecond || cpu > 250*time.Millisecond {
		t.Errorf("%v and %d frames, want about 50ms and 3", cpu, frames)
	}
}

// Gio sends a new pointer area a Cancel in the frame after its first one, and the chart then hides the
// crosshair. The fixture is there so early that no frame would follow to show it again.
func TestCrosshairAsksForTheFramesItNeeds(t *testing.T) {
	w := openWindow(t, "-fixture", fixtureFile, "-crosshair", "0.7,0.3")
	w.waitForLoad()
	frames := 1 // with the chart
	for ; frames < 10; frames++ {
		if _, ok := w.r.WakeupTime(); !ok {
			break
		}
		w.frame()
	}
	if frames < 3 || frames == 10 {
		t.Errorf("%d frames with the chart, want at least 3 and then no more", frames)
	}
}

// Memory is given back after the first frame of a load or a type and when there are more bars in view than
// before by a quarter, not while the chart pans.
func TestLeavesGarbage(t *testing.T) {
	u := mustParse(t).newUI()
	var got []int
	frames := func(ns ...int) {
		for _, n := range ns {
			if u.leavesGarbage(n) {
				got = append(got, n)
			}
		}
	}
	frames(0, 0, 160, 161, 160, 200, 201, 160, 240, 1280, 1281, 1280, 40)
	u.chart.SetSeries(&chart.Data{})
	u.setType(chart.Renko)
	frames(150, 151)
	if want := []int{160, 201, 1280, 150}; !slices.Equal(got, want) {
		t.Errorf("after the frames with %v bars, want %v", got, want)
	}
}

// With no flags, or only -home and -port, the app opens the shell. Any of 1a's flags, or -bare, opens 1a's
// bare window, and it doesn't go with -home or -port.
func TestFlagsPickTheWindow(t *testing.T) {
	for _, tc := range []struct {
		args string
		bare bool
		home string
		port int
	}{
		{"", false, "", 3777},
		{"-home /tmp/tc -port 0", false, "/tmp/tc", 0},
		{"-port 3790", false, "", 3790},
		{"-fixture x", true, "", 3777},
		{"-bare", true, "", 3777},
		{"-theme light", true, "", 3777},
		{"-bench 5s", true, "", 3777},
		{"-specimen", true, "", 3777},
	} {
		o := mustParse(t, strings.Fields(tc.args)...)
		if o.bare != tc.bare || o.home != tc.home || o.port != tc.port {
			t.Errorf("%q: bare %v, home %q, port %d", tc.args, o.bare, o.home, o.port)
		}
	}
	for _, tc := range []struct {
		args string
		want []string
	}{
		{"-fixture x -port 0", []string{"-fixture", "-port"}},
		{"-home /tmp/tc -theme light", []string{"-home", "-theme"}},
		{"-bare -home /tmp/tc", []string{"-bare", "-home"}},
		{"-port -1", []string{"-port"}},
		{"-port 70000", []string{"-port"}},
		{"-home", []string{"-home"}},
	} {
		_, err := parseFlags(strings.Fields(tc.args), io.Discard)
		if err == nil {
			t.Errorf("%q: no error", tc.args)
			continue
		}
		for _, s := range tc.want {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("%q: %q doesn't name %s", tc.args, err, s)
			}
		}
	}
}

// -gallery shows the widgets and no chart, so it goes with -theme and with nothing else.
func TestGalleryFlag(t *testing.T) {
	if mustParse(t).gallery {
		t.Error("the gallery is on without -gallery")
	}
	for args, name := range map[string]string{"-gallery": "dark", "-gallery -theme light": "light", "-theme dark -gallery": "dark"} {
		if o := mustParse(t, strings.Fields(args)...); !o.gallery || o.bare || o.theme.Name != name {
			t.Errorf("%q: gallery %v, bare %v, in the %s theme", args, o.gallery, o.bare, o.theme.Name)
		}
	}
	// Also with flags that are wrong among themselves: what is said names -gallery.
	for _, args := range []string{
		"-gallery -type renko", "-gallery -tf 1h", "-gallery -bench 5s", "-specimen -gallery", "-gallery -fixture " + fixtureFile,
		"-gallery -bench-bars 100", "-gallery -tf 1h -fixture " + fixtureFile, "-bench-zoomed-out -gallery -bench-bars 5",
		"-gallery -port 0", "-home /tmp/tc -gallery", "-bare -gallery",
	} {
		if _, err := parseFlags(strings.Fields(args), io.Discard); err == nil || !strings.Contains(err.Error(), "-gallery") {
			t.Errorf("%q: %v", args, err)
		}
	}
}

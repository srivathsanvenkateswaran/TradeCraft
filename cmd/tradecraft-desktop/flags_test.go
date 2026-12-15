package main

import (
	"context"
	"errors"
	"flag"
	"image"
	"io"
	"io/fs"
	"log"
	"math"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/instance"
	"tradecraft/internal/state"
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
			start := time.Now()
			d.pan.Start(start)
			for i := range frames {
				before := c.IndexAt(0)
				if !d.pan.Step(c, start.Add(time.Duration(i)*15*time.Second/frames)) {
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
		// The measurements of idle time and of the start go with either window.
		{"-idle 10s", true, "", 3777},
		{"-home /tmp/tc -port 0 -idle 10s", false, "/tmp/tc", 0},
		{"-timing -port 0", false, "", 0},
		{"-shell -fixture x", false, "", 3777},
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
		{"-home /tmp/tc -idle 10s -bench 5s", []string{"-bench", "-idle"}},
		{"-port 0 -bench 5s", []string{"-bench", "-port"}},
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

// noServer makes the test fail if anything takes a data folder's lock or opens a listener.
func noServer(t *testing.T) {
	t.Helper()
	oldListen, oldLock := listen, lockFolder
	listen = func(host string, port, tries int) (net.Listener, int, error) {
		t.Errorf("a listener was opened on %s:%d", host, port)
		return nil, 0, errors.New("no listeners in this test")
	}
	lockFolder = func(dir string) (*instance.Writer, error) {
		t.Errorf("%s was locked", dir)
		return nil, errors.New("no locks in this test")
	}
	t.Cleanup(func() { listen, lockFolder = oldListen, oldLock })
}

// openTestMeasured opens the measured shell that o says in a window of 1280 by 800 dp at 2×, and lays
// out frames until it has settled.
func openTestMeasured(t *testing.T, o *options) (*measuredShell, *kittest.Window) {
	t.Helper()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	woke := make(chan struct{}, 1)
	m, err := openMeasured(o, func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.close() })
	w := kittest.New(t, image.Pt(2560, 1600), 2, func(gtx layout.Context) { m.shell.Layout(gtx) })
	deadline := time.After(20 * time.Second)
	for !m.shell.Settled() {
		select {
		case <-woke:
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("the measured shell didn't settle")
		}
		w.Frame()
	}
	return m, w
}

// -drawings N puts N generated drawings, all 17 tools in turn, on the measured shell's chart, for the runs of
// docs/desktop-perf.md's "Stage 2: drawings".
func TestShellDrawingsFlag(t *testing.T) {
	noServer(t)
	o := mustParse(t, "-shell", "-fixture", fixtureFile, "-drawings", "200")
	if o.drawings != 200 {
		t.Fatalf("-drawings is %d", o.drawings)
	}
	m, _ := openTestMeasured(t, o)
	var n int
	m.state.View(func(st *state.State) {
		list, _ := st.Drawings.Get(fixture.Symbol)
		n = len(list)
	})
	if n != 200 {
		t.Errorf("the state has %d drawings", n)
	}
	for _, args := range []string{"-fixture x -drawings 5", "-shell -fixture x -drawings -1", "-shell -fixture x -drawings x"} {
		if _, err := parseFlags(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("%s was taken", args)
		}
	}
}

// -grid 16c4 lays the measured shell out in sixteen charts, each on its own 3,000 bars of the fixture, for
// docs/desktop-perf.md's "Stage 3: many charts".
func TestShellGridFlag(t *testing.T) {
	noServer(t)
	o := mustParse(t, "-shell", "-fixture", fixtureFile, "-grid", "16c4")
	m, _ := openTestMeasured(t, o)
	var panes int
	var grid string
	m.state.View(func(st *state.State) {
		panes = len(st.Panes)
		if st.Layout != nil {
			grid = *st.Layout
		}
	})
	if panes != 16 || grid != "16" { // the browser's id of 16c4
		t.Errorf("%d panes in grid %q", panes, grid)
	}
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	d := fixtureData{bars}
	a, _ := d.Candles(context.Background(), fixture.Symbol, fixture.Tf, 3000)
	b, _ := d.Candles(context.Background(), fixture.Symbol+"~2", fixture.Tf, 3000)
	if len(b.Candles) != 3000 || b.Candles[2999].Time != a.Candles[2999-1500].Time {
		t.Error("the third chart's bars aren't 1,500 bars earlier")
	}
	for _, args := range []string{"-fixture x -grid 4", "-shell -fixture x -grid 7x"} {
		if _, err := parseFlags(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("%s was taken", args)
		}
	}
}

// -replay gives the measured shell's layout a replay of all its charts 20,000 bars back, which the shell
// resumes paused and the window then plays, for docs/desktop-perf.md's "Stage 3: bar replay".
func TestShellReplayFlag(t *testing.T) {
	noServer(t)
	o := mustParse(t, "-shell", "-fixture", fixtureFile, "-grid", "16c4", "-replay", "10")
	m, _ := openTestMeasured(t, o)
	var r *state.ReplayState
	var panes int
	m.state.View(func(st *state.State) {
		if l, ok := st.Layouts.Get("perf"); ok {
			r, panes = l.Replay, len(l.Panes)
		}
	})
	if r == nil || *r.Mode != "all" || panes != 16 || m.replay == nil || m.replay.speed != 10 {
		t.Errorf("the measured layout's replay is %+v with %d panes", r, panes)
	}
	for _, args := range []string{"-shell -fixture x -replay 0", "-fixture x -replay 5", "-shell -fixture x -replay 5 -bench 5s", "-shell -fixture x -replay 5 -idle 10s"} {
		if _, err := parseFlags(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("%s was taken", args)
		}
	}
}

// -shell opens the shell instead of 1a's bare window: on the fixture's bars, with no server and no lock,
// as the chart type, theme, volume and indicators that the flags say. It needs -fixture, and doesn't go
// with the flags of 1a's window that the shell has no place for, nor with the app's own.
func TestShellFlag(t *testing.T) {
	noServer(t)
	bars, err := fixture.LoadFile(fixtureFile)
	if err != nil {
		t.Fatal(err)
	}
	o := mustParse(t, "-shell", "-fixture", fixtureFile)
	if !o.shell || o.bare || len(o.indicators) > 0 {
		t.Errorf("-shell -fixture: shell %v, bare %v, indicators %v", o.shell, o.bare, o.indicators)
	}
	m, _ := openTestMeasured(t, o)
	c := m.shell.Chart()
	if d := c.Data(); d.Symbol != fixture.Symbol || d.Tf != fixture.Tf || !slices.Equal(d.Bars, bars) {
		t.Errorf("the chart has %s %s and %d bars, not the fixture", d.Symbol, d.Tf, len(d.Bars))
	}
	if c.Type() != chart.Candles || c.Theme.Tokens.Name != "dark" || !c.ShowVolume || len(c.Studies()) > 0 {
		t.Errorf("%s in the %s theme, volume %v, %d indicators", c.Type().ID(), c.Theme.Tokens.Name, c.ShowVolume, len(c.Studies()))
	}

	o = mustParse(t, strings.Fields("-shell -fixture "+fixtureFile+" -type renko -theme light -volume=false -indicators ema:21,rsi,macd -bench 5s -bench-bars 1280")...)
	if want := []measuredIndicator{{"ema", 21}, {"rsi", 0}, {"macd", 0}}; !slices.Equal(o.indicators, want) {
		t.Errorf("-indicators is %v, want %v", o.indicators, want)
	}
	m, _ = openTestMeasured(t, o)
	c = m.shell.Chart()
	if c.Type() != chart.Renko || c.Theme.Tokens.Name != "light" || c.ShowVolume {
		t.Errorf("%s in the %s theme, volume %v", c.Type().ID(), c.Theme.Tokens.Name, c.ShowVolume)
	}
	var names []string
	for _, st := range c.Studies() {
		names = append(names, st.Name)
	}
	if want := []string{"EMA", "RSI", "MACD"}; !slices.Equal(names, want) {
		t.Errorf("indicators %q, want %q", names, want)
	}
	var params []string
	m.state.View(func(st *state.State) {
		for _, ind := range st.Panes[0].Indicators {
			params = append(params, string(ind.Params))
		}
	})
	if want := []string{`{"length":21}`, `{}`, `{}`}; !slices.Equal(params, want) {
		t.Errorf("the indicators' params are %q, want %q", params, want)
	}

	for _, tc := range []struct {
		args string
		want []string
	}{
		{"-shell", []string{"-shell", "-fixture"}},
		{"-shell -bench 5s", []string{"-shell", "-fixture"}},
		{"-shell -fixture x -home /tmp/tc", []string{"-shell", "-home"}},
		{"-shell -fixture x -port 0", []string{"-shell", "-port"}},
		{"-shell -fixture x -bare", []string{"-shell", "-bare"}},
		{"-shell -fixture x -paths", []string{"-shell", "-paths"}},
		{"-shell -fixture x -scale log", []string{"-shell", "-scale"}},
		{"-shell -fixture x -inverted", []string{"-shell", "-inverted"}},
		{"-shell -fixture x -specimen", []string{"-shell", "-specimen"}},
		{"-shell -fixture x -small-text-weight medium", []string{"-shell", "-small-text-weight"}},
		{"-shell -fixture x -memlog", []string{"-shell", "-memlog"}},
		{"-shell -fixture x -heapprofile h", []string{"-shell", "-heapprofile"}},
		{"-fixture x -indicators rsi", []string{"-indicators", "-shell"}},
		{"-shell -fixture x -indicators ema:x", []string{"-indicators", "ema:x"}},
		{"-shell -fixture x -indicators ema:0", []string{"-indicators", "ema:0"}},
		{"-shell -fixture x -indicators rsi,,macd", []string{"-indicators"}},
		{"-shell -fixture x -indicators nosuch", []string{"-indicators", "nosuch"}},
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

// A measured shell writes its state in a folder of its own under the system's temp folder, removes it when
// it stops, and touches no data folder, config folder or working directory, nor takes a lock or opens a
// listener.
func TestMeasuredShellTouchesNothing(t *testing.T) {
	noServer(t)
	fixturePath, err := filepath.Abs(fixtureFile)
	if err != nil {
		t.Fatal(err)
	}
	fake, elsewhere := t.TempDir(), t.TempDir()
	// The fake home: where temp folders go.
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, fake)
	}
	// Everything that could name a data folder points elsewhere, and the test runs there.
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(name, filepath.Join(elsewhere, "home"))
	}
	t.Setenv("QT_DATA_DIR", filepath.Join(elsewhere, "data"))
	t.Setenv("TRADECRAFT_ROOT", filepath.Join(elsewhere, "root"))
	t.Chdir(elsewhere)

	m, _ := openTestMeasured(t, mustParse(t, "-shell", "-fixture", fixturePath, "-indicators", "ema:21,rsi"))
	if err := m.state.Flush(); err != nil {
		t.Fatal(err)
	}
	written := tree(t, fake)
	if len(written) != 2 || written[0] != filepath.Base(m.dir) || written[1] != filepath.Join(filepath.Base(m.dir), state.File) {
		t.Errorf("while it runs, the fake home has %q, want its folder with %s", written, state.File)
	}
	if err := m.close(); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, fake); len(got) > 0 {
		t.Errorf("after it stopped, the fake home has %q", got)
	}
	if got := tree(t, elsewhere); len(got) > 0 {
		t.Errorf("it wrote %q outside the fake home", got)
	}
}

// tree is every file and folder under dir, relative to it, sorted.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		out = append(out, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// The hooks drive the measured shell's chart as they drive the bare window's: the benchmark starts with the
// first frame in which the shell has settled, shows 1,280 bars and pans over them, and ends the window
// through end once it is over.
func TestBenchDrivesTheShell(t *testing.T) {
	noServer(t)
	o := mustParse(t, "-shell", "-fixture", fixtureFile, "-indicators", "rsi", "-bench", "1s", "-bench-bars", "1280")
	m, w := openTestMeasured(t, o)
	// The report goes to standard output, which the test doesn't show.
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = null
	t.Cleanup(func() { os.Stdout = stdout; null.Close() })
	d := o.diag.start()
	woken, ended := 0, make(chan struct{}, 1)
	d.attach(func() { woken++ }, func() { ended <- struct{}{} })
	c := m.shell.Chart()
	frame := func() bool {
		benching := d.step(m.shell)
		w.Frame()
		d.frameDone(m.shell, time.Millisecond, 2*time.Millisecond, benching)
		return benching
	}
	if frame() || !d.pan.Running() || woken != 1 {
		t.Fatalf("the benchmark didn't start with the settled shell's frame (woken %d times)", woken)
	}
	at := c.IndexAt(0)
	moved := false
	for i := 0; ; i++ {
		select {
		case <-ended:
			if !moved {
				t.Error("the chart didn't pan")
			}
			return
		default:
		}
		if i > 1000 {
			t.Fatal("the benchmark didn't end")
		}
		if !frame() {
			t.Fatal("a frame wasn't benchmarked")
		}
		if n := c.VisibleBars(); n < 1280*85/100 || n > 1282 {
			t.Fatalf("%d bars in view", n)
		}
		moved = moved || c.IndexAt(0) != at
		time.Sleep(5 * time.Millisecond)
	}
}

// Only a command line that prints and ends has the exe take over the terminal it was started from on
// Windows: one that starts the app with other flags leaves it, so closing it doesn't end the app.
func TestOnlyWhatPrintsAndEndsTakesTheTerminal(t *testing.T) {
	for _, tc := range []struct {
		args string
		want bool
	}{
		{"", false},
		{"-version", true},
		{"-port 0 -version", true},
		{"-h", true},
		{"-help", true},
		{"-no-such-flag", true},
		{"-port 0", false},
		{"-home C:/somewhere -port 0", false},
		{"-gallery", false},
	} {
		o, err := parseFlags(strings.Fields(tc.args), io.Discard)
		if got := printsAndExits(o, err); got != tc.want {
			t.Errorf("%q: %v, want %v", tc.args, got, tc.want)
		}
	}
}

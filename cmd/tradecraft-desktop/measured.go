package main

// The measured shell: -shell opens the app's window on the fixture's bars, so that the whole window can be
// measured against stage 1a's limits (docs/desktop-perf.md) without touching a data folder or a port. Its
// shell.Data serves the fixture for any symbol and has no live feed and no quotes; its state is a
// state.Store on a temp folder that it removes when it stops; it takes no lock and starts no server.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/bench"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/visible"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// measuredIndicator is one of -indicators: an indicator's id, and its length when it isn't the default (0).
type measuredIndicator struct {
	id     string
	length int
}

// parseIndicators reads -indicators: ids of ta's built-in indicators, each with ":length" or not,
// separated by commas.
func parseIndicators(s string) ([]measuredIndicator, error) {
	var out []measuredIndicator
	for item := range strings.SplitSeq(s, ",") {
		id, length, hasLength := strings.Cut(item, ":")
		if _, ok := ta.Get(id); !ok {
			return nil, fmt.Errorf("there is no indicator %q", id)
		}
		ind := measuredIndicator{id: id}
		if hasLength {
			n, err := strconv.Atoi(length)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("%q: a length is a whole number above 0", item)
			}
			ind.length = n
		}
		out = append(out, ind)
	}
	return out, nil
}

// fixtureData is the measured shell's shell.Data: the fixture's bars for any symbol, on the fixture's
// timeframe only, and ta's built-in indicators. It has no feed, no quotes, no search and no data sources.
//
// A symbol with a slice number after the fixture's, "DEMO~3", has bars that end that many times a quarter of
// the limit earlier: the charts of a grid (-grid) each have their own bars, as charts of their own symbols do.
// "DEMO~3/40" ends three fortieths of the limit earlier: the charts of -sync-click, which a click's moment
// has to be on.
type fixtureData struct {
	bars []series.Candle
}

// Candles is the last limit bars of the fixture. The shell copies them before it changes them.
func (f fixtureData) Candles(_ context.Context, symbol, tf string, limit int) (series.Chart, error) {
	if tf != fixture.Tf {
		return series.Chart{}, fmt.Errorf("the measured shell has %s bars only", fixture.Tf)
	}
	end := len(f.bars)
	if _, k, ok := strings.Cut(symbol, "~"); ok {
		k, parts, hasParts := strings.Cut(k, "/")
		n := 4
		if hasParts {
			n, _ = strconv.Atoi(parts)
		}
		if i, err := strconv.Atoi(k); err == nil && i > 0 && n > 0 {
			end = max(min(limit, end), end-i*limit/n)
		}
	}
	n := min(limit, end)
	return series.Chart{Symbol: symbol, Tf: tf, Provider: fixture.Provider, Candles: f.bars[end-n : end], Reached: n == end}, nil
}

// CandlesBefore is the fixture's bars before end.
func (f fixtureData) CandlesBefore(_ context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	if tf != fixture.Tf {
		return series.Chart{}, fmt.Errorf("the measured shell has %s bars only", fixture.Tf)
	}
	i, _ := slices.BinarySearchFunc(f.bars, end, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
	n := min(limit, i)
	return series.Chart{Symbol: symbol, Tf: tf, Provider: fixture.Provider, Candles: f.bars[i-n : i], Reached: n == i}, nil
}

func (fixtureData) Search(context.Context, string) ([]shell.Symbol, error) { return nil, nil }
func (fixtureData) Resolve(_ context.Context, raw string) (string, error)  { return raw, nil }
func (fixtureData) Quotes(context.Context, []string) (map[string]shell.Quote, error) {
	return nil, nil
}
func (fixtureData) Sources(context.Context) (map[string]shell.Source, error) { return nil, nil }
func (fixtureData) Indicators(context.Context) ([]ta.Def, error)             { return ta.All(), nil }
func (fixtureData) Compute(_ context.Context, id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
	return ta.ComputeOn(id, bars, params, on)
}
func (fixtureData) Live(string, string, string, func(live.Update)) shell.Feed { return nil }

// measuredShell is the shell that -shell opens, and the temp folder its state is in.
type measuredShell struct {
	replay    *replayBench    // -replay's, nil without it
	syncClick *syncClickBench // -sync-click's, nil without it
	tabs      *tabsBench      // -tabs', nil without it
	dir       string
	state     *state.Store
	shell     *shell.Shell   // the one shown
	view      atomic.Uintptr // the window's view, for visible.Visible
	// newShell makes a shell on the measured state, bound to a layout's id ("" for the open layout's).
	newShell func(layoutID string) *shell.Shell
	wake     func() // the window's Invalidate
}

// openMeasured reads the fixture, writes the state that the flags say into a new temp folder and opens the
// shell on it. wake is the window's Invalidate.
func openMeasured(o *options, wake func()) (*measuredShell, error) {
	bars, err := fixture.LoadFile(o.fixture)
	if err != nil {
		return nil, err
	}
	b, err := measuredState(o, bars)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "tradecraft-measured-")
	if err != nil {
		return nil, err
	}
	m := &measuredShell{dir: dir, wake: wake}
	if o.replay > 0 {
		m.replay = &replayBench{speed: o.replay}
	}
	if o.syncClick {
		m.syncClick = &syncClickBench{wake: wake, hoverOnly: o.syncHover}
	}
	if err := os.WriteFile(filepath.Join(dir, state.File), b, 0o644); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if m.state, err = state.Open(dir); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	m.newShell = func(layoutID string) *shell.Shell {
		return shell.New(shell.Config{
			State: m.state, Data: fixtureData{bars}, GOOS: runtime.GOOS, Now: time.Now, Wake: wake,
			Visible: func() bool { return visible.Visible(m.view.Load()) },
			DataDir: dir, LayoutID: layoutID,
		})
	}
	if o.tabs > 0 {
		m.tabs = &tabsBench{shells: make([]*shell.Shell, o.tabs)}
		m.tabs.shells[0] = m.newShell(tabLayoutID(0))
		m.shell = m.tabs.shells[0]
		return m, nil
	}
	m.shell = m.newShell("")
	return m, nil
}

// measuredState is the state.json that the flags say: one chart of the fixture's symbol and timeframe with
// all of its bars, of the chart type and with the indicators of -type and -indicators, in the theme of
// -theme, with the volume unless -volume=false.
func measuredState(o *options, bars []series.Candle) ([]byte, error) {
	type indicator struct {
		UID    string         `json:"uid"`
		ID     string         `json:"id"`
		Params map[string]any `json:"params"`
	}
	inds := []indicator{}
	for i, ind := range o.indicators {
		params := map[string]any{}
		if ind.length > 0 {
			params["length"] = ind.length
		}
		inds = append(inds, indicator{UID: "m" + strconv.Itoa(i+1), ID: ind.id, Params: params})
	}
	st := map[string]any{
		"panes": []any{map[string]any{
			"symbol": fixture.Symbol, "tf": fixture.Tf, "type": o.typ.ID(), "indicators": inds,
		}},
		"settings": map[string]any{"theme": o.theme.Name, "volume": o.volume, "bars": series.MaxBars},
	}
	if o.grid != "" { // -grid: as many charts, each on its own slice of 3,000 bars
		g, _ := layouts.Of(o.grid)
		panes := make([]any, g.Count)
		for i := range panes {
			sym := fixture.Symbol
			if i > 0 {
				sym += "~" + strconv.Itoa(i)
			}
			panes[i] = map[string]any{"symbol": sym, "tf": fixture.Tf, "type": o.typ.ID(), "indicators": inds}
		}
		st["layout"], st["panes"] = state.BrowserGrid(o.grid), panes // the top-level key has the browser's id
		st["settings"].(map[string]any)["bars"] = 3000
	}
	if o.syncClick { // -sync-click: the charts on the same stretch of time, and the layout's time synced
		panes := st["panes"].([]any)
		for i := 1; i < len(panes); i++ {
			panes[i].(map[string]any)["symbol"] = fixture.Symbol + "~" + strconv.Itoa(i) + "/40"
		}
		st["layoutId"] = "perf"
		st["layouts"] = map[string]any{"perf": map[string]any{
			"layout": o.grid, "panes": panes, "active": 0, "sync": map[string]any{"time": true},
		}}
	}
	if o.tabs > 0 { // -tabs: a layout of four charts for each tab, each chart on its own slice
		layouts := map[string]any{}
		for t := range o.tabs {
			panes := make([]any, 4)
			for i := range panes {
				sym := fixture.Symbol
				if k := 4*t + i; k > 0 {
					sym += "~" + strconv.Itoa(k)
				}
				panes[i] = map[string]any{"symbol": sym, "tf": fixture.Tf, "type": o.typ.ID(), "indicators": inds}
			}
			layouts[tabLayoutID(t)] = map[string]any{"name": "Tab " + strconv.Itoa(t+1), "layout": "4", "panes": panes, "active": 0}
		}
		st["layoutId"], st["layouts"] = tabLayoutID(0), layouts
		st["settings"].(map[string]any)["bars"] = 3000
	}
	if o.replay > 0 { // -replay: the open layout has a replay of all its charts, which the shell resumes paused
		grid := "s"
		if o.grid != "" {
			grid = o.grid
		}
		at := replay.End(bars[max(len(bars)-measuredReplayBack, 0)].Time, fixture.Tf)
		st["layoutId"] = "perf"
		st["layouts"] = map[string]any{"perf": map[string]any{
			"layout": grid, "panes": st["panes"], "active": 0,
			"replay": map[string]any{"at": at, "mode": "all", "chart": 0},
		}}
	}
	if o.drawings > 0 { // -drawings: all 17 tools in turn over the last bars (bench.Drawings)
		st["drawings"] = map[string]any{fixture.Symbol: bench.Drawings(bars, o.drawings)}
	}
	b, err := json.Marshal(st)
	if err != nil || st["layouts"] == nil {
		return b, err
	}
	// With layouts the top-level keys are the open layout's mirror, as the store derives it.
	parsed, err := state.Parse(b)
	if err != nil {
		return nil, err
	}
	state.DeriveMirror(parsed)
	return parsed.Marshal()
}

// measuredReplayBack is how many of the fixture's bars before its end the replay of -replay starts: before
// every chart's own slice, so that each asks for its window and pages as a replay into the past does.
const measuredReplayBack = 20000

// close stops the shells, then the state, and removes the temp folder.
func (m *measuredShell) close() error {
	if m.tabs != nil {
		for _, sh := range m.tabs.shells {
			if sh != nil {
				sh.Close()
			}
		}
	} else {
		m.shell.Close()
	}
	err := m.state.Close()
	return errors.Join(err, os.RemoveAll(m.dir))
}

// runMeasured opens the measured shell's window and doesn't return.
func runMeasured(o *options) {
	w := new(app.Window)
	m, err := openMeasured(o, w.Invalidate)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	collectSooner()
	var end atomic.Bool
	d := o.diag.start()
	d.attach(w.Invalidate, func() {
		end.Store(true)
		w.Invalidate()
	})
	go func() {
		w.Option(windowOptions(m.shell)...)
		err := m.run(w, d, &end)
		if cerr := m.close(); err == nil {
			err = cerr
		}
		if err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

// run is the window's event loop, as runWindow's, with the measurement hooks around each frame. It returns
// when the window is closed or when a measurement has set end.
func (m *measuredShell) run(w *app.Window, d *diag, end *atomic.Bool) error {
	var ops op.Ops
	var view uintptr
	var left garbage
	mode := app.Windowed
	defer func() { pinch.Watch(view, nil) }()
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ViewEvent:
			pinch.Watch(view, nil)
			view = viewHandle(e)
			pinch.Watch(view, func(p pinch.Event) { m.shell.Pinch(p.Factor, p.X, p.Y) })
			visible.Watch(view)
			m.view.Store(view)
		case app.ConfigEvent:
			mode = e.Config.Mode
			if !e.Config.Focused {
				m.shell.Blur()
			}
		case app.FrameEvent:
			t0 := time.Now()
			if name, ok := modeName(mode); ok {
				m.shell.SetWindow(dpSize(e.Size, e.Metric.PxPerDp), name)
			}
			if m.tabs.beforeFrame(m) { // -tabs shows each tab in turn, and then the first
				fmt.Println("BENCH tabs ready")
				time.AfterFunc(tabsHold, func() { // perf.sh reads the footprint meanwhile
					end.Store(true)
					w.Invalidate()
				})
			}
			gtx := app.NewContext(&ops, e)
			m.replay.beforeFrame(m.shell)    // -replay plays once the charts show
			m.syncClick.beforeFrame(m.shell) // -sync-click clicks once they show
			benching := d.step(m.shell)
			d.hover(m.shell, gtx)
			m.shell.Layout(gtx)
			build := time.Since(t0)
			e.Frame(gtx.Ops)
			d.frameDone(m.shell, build, time.Since(t0), benching)
			if m.replay.frameDone(m.shell, build, time.Since(t0)) || m.syncClick.frameDone(m.shell, build, time.Since(t0)) {
				return nil // measured: the window ends
			}
			left.giveBack(m.shell)
		}
		if end.Load() {
			return nil
		}
	}
}

// windowOptions are the measured window's title, size and mode, as the shell's preferences remember them.
func windowOptions(sh *shell.Shell) []app.Option {
	opts := []app.Option{app.Title("TradeCraft"), app.MinSize(unit.Dp(480), unit.Dp(320))}
	size, mode, ok := sh.WindowSize()
	if !ok {
		return append(opts, app.Size(unit.Dp(1280), unit.Dp(800)))
	}
	opts = append(opts, app.Size(unit.Dp(size.X), unit.Dp(size.Y)))
	switch mode {
	case "maximized":
		opts = append(opts, app.Maximized.Option())
	case "fullscreen":
		opts = append(opts, app.Fullscreen.Option())
	}
	return opts
}

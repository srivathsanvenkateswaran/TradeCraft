// Package shell is TradeCraft's window content around the chart, the same on the desktop and in a browser
// page: the header, the chart and, in later pull requests, the side panel and the bottom bar, laid out as
// tradingview.com lays them out.
//
// It gets everything from outside through small interfaces: Data for bars, search and quotes, State for
// the saved state, PrefsStore for what one surface remembers for itself. So it imports neither the server
// nor the data sources nor os, has no cgo, and compiles for GOOS=js GOARCH=wasm. What is native (the lock,
// the window, the trackpad's pinch) is the caller's, and every file here builds for the browser.
//
// What it may be made of is a list in build/wasm-imports.sh, which CI runs. internal/state is on it as a
// known exception: its Store reads and writes state.json, but the shell uses only state's types and its
// own State interface, never state.Open or the Store, and the script fails if it does. Stage 1c may split
// the types from the Store.
//
// The shell's methods are called on the goroutine that lays it out, except Pinch, which may be called on
// any. Nothing that can wait runs there: loads and saves run on goroutines that end with one Config.Wake.
// The shell asks for no frame of its own.
package shell

import (
	"context"
	"image"
	"runtime"
	"slices"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// What the first chart is until the shell reads the state (Task 22): the browser's defaults.
const (
	defaultSymbol = "BINANCE:BTCUSDT"
	defaultTf     = "1D"
	defaultBars   = 3000
)

// loadTimeout bounds one chart load; 50 pages of 1m bars take 10 to 15 s.
const loadTimeout = 90 * time.Second

// Config is what the shell is made with. Only State and Data are needed; the rest have defaults.
type Config struct {
	State   State
	Data    Data
	Prefs   PrefsStore       // nil keeps nothing
	GOOS    string           // whose key names are printed: runtime.GOOS on the desktop, the visitor's system in a browser; runtime.GOOS when ""
	Web     bool             // in a browser page (stage 1c reads it)
	Now     func() time.Time // time.Now when nil
	Wake    func()           // the window's Invalidate, safe to call from any goroutine
	OpenURL func(url string) // the system's browser, or a new tab; nil does nothing
}

// Shell is the window's content. Make it with New, lay it out in every frame with Layout, and Close it
// when the window goes.
type Shell struct {
	cfg Config

	th    *kit.Theme
	host  kit.Host
	focus kit.FocusSet // every text field of the window is laid out with it (Tasks 23 to 27)
	chart *chart.Chart

	loads   loader.Loader[*chart.Data]
	loadErr error // why the last load failed; Task 22 shows it

	prefs   *prefsKeeper
	regions regions // of the last Layout

	pinchMu sync.Mutex
	pinches []pinchStep

	closeOnce sync.Once
}

// pinchStep is one Pinch call.
type pinchStep struct {
	factor float64
	at     f32.Point
}

// New makes the shell, reads the preferences and starts loading the first chart.
func New(cfg Config) *Shell {
	if cfg.GOOS == "" {
		cfg.GOOS = runtime.GOOS
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Wake == nil {
		cfg.Wake = func() {}
	}
	if cfg.OpenURL == nil {
		cfg.OpenURL = func(string) {}
	}
	s := &Shell{cfg: cfg, prefs: openPrefs(cfg.Prefs)}
	// Only the bundled Inter: the same text on every platform and in a browser, which can't read the
	// system's fonts.
	shaper := text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))
	s.th = kit.NewTheme(theme.Dark, shaper)
	s.th.Host = &s.host
	s.chart = chart.New(shaper, chart.ThemeFor(theme.Dark))
	s.chart.SetClock(cfg.Now)
	// The shell reads ⌥L, ⌥P, ⌥I and ⌥R itself (Task 23), so that they don't fire while a text field has
	// the keyboard.
	s.chart.Shortcuts = false
	s.loads.Timeout, s.loads.Wake = loadTimeout, cfg.Wake
	s.load(defaultSymbol, defaultTf, defaultBars)
	return s
}

// Layout lays out a frame: the regions, then the popups over them.
func (s *Shell) Layout(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	s.regions = regionsOf(gtx, size)
	s.applyLoad()
	s.applyPinches()
	content := gtx
	if s.host.Modal() {
		content = content.Disabled()
	}
	s.layoutRegions(content)
	s.host.Layout(gtx, s.th)
	return layout.Dimensions{Size: size}
}

// Pinch is one step of a trackpad pinch: zoom by factor around (x, y), in px of the window. Over the chart
// it zooms the chart at the next frame, which it asks for. It may be called on any goroutine.
func (s *Shell) Pinch(factor float64, x, y float32) {
	s.pinchMu.Lock()
	s.pinches = append(s.pinches, pinchStep{factor, f32.Pt(x, y)})
	s.pinchMu.Unlock()
	s.cfg.Wake()
}

// applyPinches zooms the chart for the pinches made over it, at the pinch's x in the chart. Under a modal
// popup they are dropped: they come from the native hook, not through the router, which would give them
// to nothing there.
func (s *Shell) applyPinches() {
	s.pinchMu.Lock()
	ps := s.pinches
	s.pinches = nil
	s.pinchMu.Unlock()
	if s.host.Modal() {
		return
	}
	r := s.regions.chart
	for _, p := range ps {
		if image.Pt(int(p.at.X), int(p.at.Y)).In(r) {
			s.chart.Pinch(p.factor, p.at.X-float32(r.Min.X))
		}
	}
}

// Close cancels the load in flight and saves the preferences. It doesn't close the State: whoever made it
// does. Calling it again does nothing.
func (s *Shell) Close() {
	s.closeOnce.Do(func() {
		s.loads.Stop()
		s.prefs.close()
	})
}

// load starts loading bars of symbol on tf. The load before it is cancelled and its result dropped. The
// chart gets a copy of the bars (see chart.SetSeries), because Data may hand out its cache's.
func (s *Shell) load(symbol, tf string, bars int) {
	data, now := s.cfg.Data, s.cfg.Now
	s.loads.Start(symbol+" "+tf, func(ctx context.Context) (*chart.Data, error) {
		ch, err := data.Candles(ctx, symbol, tf, bars)
		if err != nil {
			return nil, err
		}
		// The chart's timeframe is what came back, or what was asked for if that says nothing usable.
		t, perr := series.ParseTf(ch.Tf)
		if perr != nil {
			ch.Tf = tf
			t, _ = series.ParseTf(tf)
		}
		intraday := t.Seconds < 86400
		return &chart.Data{
			Symbol: ch.Symbol, Tf: ch.Tf, Provider: ch.Provider, Bars: slices.Clone(ch.Candles),
			Shift: scale.Shift(intraday, now()),
			Time:  scale.TimeFormat{TimeVisible: intraday, SecondsVisible: t.Seconds < 60},
		}, nil
	})
}

// applyLoad shows the latest load's result once it has arrived.
func (s *Shell) applyLoad() {
	r, ok := s.loads.Take()
	if !ok {
		return
	}
	if s.loadErr = r.Err; r.Err != nil {
		return
	}
	s.chart.SetSeries(r.Val)
}

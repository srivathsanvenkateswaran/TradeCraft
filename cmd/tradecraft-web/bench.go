//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall/js"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/bench"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/state/remote"
	"tradecraft/internal/webclient"
)

// The page measures itself when its address has ?bench= and one of these names (docs/web-perf.md). Its
// chart is then BINANCE:BTCUSDT on 1h with 50,000 candles and the indicators of the name, as state.json has
// them, and the result goes into window.tcBench and the tab's title.
//
// Such a page keeps nothing and changes nothing: the state, the preferences and the theme are its own, and
// no request of it that would change something reaches the server (measurement.Do).
var benches = map[string]string{
	"load":           "",
	"idle":           emaRSI,
	"pan":            "",
	"pan-indicators": emaRSI + `,{"uid":"m3","id":"macd","params":{}}`,
	// webbench has this one (build/webbench). The server computes it again when a live bar comes, which the
	// page gets every liveEvery.
	"pan-custom": `{"uid":"m1","id":"custom:webbench","params":{}}`,
	"decode":     "",
	"state":      "",
	// Stage 2's drawings: all 17 tools in turn over the last bars (bench.Drawings), as many as drawingsOf says.
	"pan-drawings":    "",
	"idle-drawings":   "",
	"memory-drawings": "",
	// Stage 3's grids, as gridOf has them: each chart on its own 3,000 bars of the fixture (webbench's "~k").
	"pan-grid":  "",
	"load-grid": "",
	"idle-grid": "",
	// Stage 4's strategy on the chart: its run in the page on the 50,000 bars, and the frames meanwhile.
	// Stage 4's panels, each on its page: the screener's 6,000 rows and the heatmap's 500 tiles (webbench), and
	// the frames that a wheel over the rows or a pointer over the tiles makes (pageFrame).
	"screener": "",
	"heatmap":  "",
	"backtest": `{"uid":"b1","id":"strategy:EMA cross (9/21)","params":{"indicators":{"fast":{"id":"ema","params":{"length":9}},"slow":{"id":"ema","params":{"length":21}}},` +
		`"entryLong":[{"left":"fast","op":"crossesAbove","right":"slow"}],"exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"}]}}`,
}

// gridOf is the grid of the measurements that have several charts: the browser's id of it, and how many.
var gridOf = map[string]struct {
	id     string
	charts int
}{"pan-grid": {"4", 4}, "load-grid": {"16", 16}, "idle-grid": {"16", 16}}

// pageOf is the page that a panels' measurement opens in the chart's place.
var pageOf = map[string]string{"screener": "/screener/", "heatmap": "/heatmap/stock/"}

// drawingsOf is how many generated drawings the measurements that have some put on the chart.
var drawingsOf = map[string]int{"pan-drawings": 200, "idle-drawings": 200, "memory-drawings": 1000}

const emaRSI = `{"uid":"m1","id":"ema","params":{"length":21}},{"uid":"m2","id":"rsi","params":{}}`

const (
	panBars   = 1280 // bars in view, as the desktop's runs have
	liveEvery = 2 * time.Second
	repeats   = 20 // of a decode and of an Update
)

// Tests make these short.
var (
	panFor   = 10 * time.Second
	idleWait = 5 * time.Second // what the start leaves to draw is drawn by then, and the feed's first poll
	idleFor  = 10 * time.Second
)

// measurement is what ?bench= asks for. Its methods do nothing on a nil one, which is the page without it.
type measurement struct {
	mode   string
	server webclient.Fetcher
	wake   func()

	started bool
	hidden  bool // the browser stopped or slowed the page's frames for a while
	frames  int
	// A backtest's measurement: the frames while the strategy ran, the last one's time and the longest wait
	// between two.
	btFrames int
	btLast   time.Time
	btGap    time.Duration
	pan      bench.Pan
	last     atomic.Pointer[series.Candle] // the chart's last bar while it pans
	runs     int                           // of custom indicators, while it pans

	candleJSON []byte        // the chart's bars as the server sent them, for decode
	firstTook  time.Duration // to decode them the first time

	// A panels' measurement: the first frame, whether frames are counted now, and the ones counted.
	pageMu               sync.Mutex
	pageFirst, pageLast  time.Time
	pageOn               bool
	pageGaps, pageBuilds []time.Duration
	pageTotals           []time.Duration
}

// benchMode is the measurement that the query of the page's address asks for, or "".
func benchMode(query string) string {
	q, _ := url.ParseQuery(strings.TrimPrefix(query, "?"))
	if _, ok := benches[q.Get("bench")]; !ok {
		return ""
	}
	return q.Get("bench")
}

// newMeasurement is the measurement that query asks for, or nil. It stands between client and its server
// from here on. wake is the window's Invalidate.
func newMeasurement(query string, client *webclient.Client, wake func()) *measurement {
	mode := benchMode(query)
	if mode == "" {
		return nil
	}
	m := &measurement{mode: mode, server: client.Fetch, wake: wake, hidden: !pageVisible()}
	m.pan.For, m.pan.Bars = panFor, panBars
	// Without a Dial the feed polls the server, which has no new bar: a closed market. A feed with a socket
	// open makes the bottom bar's clock go on every second.
	client.Fetch, client.Dial = m, nil
	if mode == "pan-custom" {
		client.Dial = m.dial
	}
	if doc := js.Global().Get("document"); doc.Type() == js.TypeObject {
		doc.Set("title", "Measuring "+mode+": nothing here is saved")
		listenTo(doc, "visibilitychange", func(js.Value) { m.hidden = m.hidden || !pageVisible() })
	}
	return m
}

// Do is the page's Fetcher while it measures. The server is asked as ever, so that a load takes what it
// takes, but the state it has is put aside for the measurement's. A request that would change something
// isn't sent, and there are no quotes.
func (m *measurement) Do(ctx context.Context, r webclient.Request) (int, []byte, error) {
	const compute = "/api/indicators/compute"
	path, _, _ := strings.Cut(r.Path, "?")
	reads := path == compute || path == "/api/screen" && pageOf[m.mode] != "" // a POST that changes nothing
	if r.Method != "GET" && !reads || path == "/api/quotes" {
		return 200, []byte(`{}`), nil
	}
	status, body, err := m.server.Do(ctx, r)
	if err != nil || status != 200 {
		return status, body, err
	}
	switch {
	case path == "/api/state" && gridOf[m.mode].charts > 0:
		body = m.gridState()
	case path == "/api/state":
		list := m.generated(ctx)
		body = []byte(`{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","type":"candles","indicators":[` + benches[m.mode] +
			`]}],"settings":{"theme":"dark","volume":true,"bars":50000}` + list + `}`)
	case path == "/api/candles" && m.mode == "decode" && m.candleJSON == nil:
		m.candleJSON = body
		m.firstTook = m.decode() // before the page has decoded anything like it
	case path == compute && m.pan.Running():
		m.runs++
	}
	return status, body, nil
}

// step moves the chart before a frame's layout, and says whether it did. It asks for the next frame, as an
// animation does. The desktop's hooks call the window's Invalidate after each frame, which isn't enough in a
// page: in Gio's browser backend it does nothing from a frame that another Invalidate brought.
func (m *measurement) step(gtx layout.Context, sh *shell.Shell) bool {
	if m == nil || !m.pan.Step(sh.Chart(), time.Now()) {
		return false
	}
	gtx.Execute(op.InvalidateCmd{})
	return true
}

// frameDone is told of each frame once it is submitted: how long it took to lay out, how long with
// submitting it, and what step said. The measurement starts with the first frame that has the chart and,
// unless it is the load that is measured, the chart's indicators.
func (m *measurement) frameDone(sh *shell.Shell, build, total time.Duration, moved bool) {
	if m == nil {
		return
	}
	now := time.Now()
	m.frames++
	if pageOf[m.mode] != "" {
		m.pageFrame(now, build, total)
		return
	}
	if m.mode == "backtest" {
		m.backtestFrame(sh, now)
		return
	}
	c := sh.Chart()
	if moved {
		if m.pan.Done(now, build, total, c.VisibleBars()) {
			m.tellPan(len(c.Data().Bars))
		}
		return
	}
	var bars []series.Candle
	if d := c.Data(); d != nil {
		bars = d.Bars
	}
	if m.started || !sh.Loaded() || len(bars) > 0 && m.mode != "load" && !sh.Settled() {
		return
	}
	charts := gridOf[m.mode].charts
	if shown, n := sh.ChartsShown(); charts > 0 && len(bars) > 0 && (n != charts || shown < n) {
		return // a grid is measured once every chart shows its bars
	}
	m.started = true
	switch {
	case len(bars) == 0:
		m.tell(map[string]any{"error": "the chart didn't load, so there is nothing to measure"})
	case m.mode == "load":
		m.tellLoad(len(bars))
	case m.mode == "load-grid":
		// From the time origin of the page, as boot.js's first-chart mark is.
		m.tell(map[string]any{"bars": len(bars), "lastChartMs": float(js.Global().Get("performance").Call("now"))})
	case m.mode == "idle" || m.mode == "idle-drawings" || m.mode == "memory-drawings" || m.mode == "idle-grid":
		go m.idle()
	case m.mode == "decode":
		go m.decodes(len(bars))
	case m.mode == "state":
		go m.updates()
	default:
		last := bars[len(bars)-1]
		m.last.Store(&last)
		m.pan.Start(now)
		time.AfterFunc(10*time.Millisecond, m.wake) // not here: see step
	}
}

// backtestFrame is a frame of the backtest's measurement: while the strategy runs it counts the frames and
// the longest wait between two, asking for the next one as an animation does, and once the report is there
// it tells how long the run took.
func (m *measurement) backtestFrame(sh *shell.Shell, now time.Time) {
	if m.started {
		return
	}
	if took, bars, trades, ok := sh.StrategyReport(); ok {
		m.started = true
		m.tell(map[string]any{"bars": bars, "trades": trades, "backtestMs": ms(took), "framesMeanwhile": m.btFrames, "longestGapMs": ms(m.btGap)})
		return
	}
	if !sh.StrategyBusy() {
		return
	}
	if !m.btLast.IsZero() {
		m.btGap = max(m.btGap, now.Sub(m.btLast))
	}
	m.btLast = now
	m.btFrames++
	time.AfterFunc(4*time.Millisecond, m.wake)
}

// openPage opens the page of a panels' measurement with goTo, the page view's.
func (m *measurement) openPage(goTo func(addr string)) {
	if m == nil || pageOf[m.mode] == "" {
		return
	}
	goTo(pageOf[m.mode])
}

// pageFrame is a frame of a panels' measurement. The first starts the wait for the page's rows or tiles;
// idleWait after it the frames are counted for panFor, and window.tcBenchStarted tells the driver to start
// its wheel or its pointer (docs/web-perf.md). A page that nobody touches draws nothing, so what is counted
// is the frames that the input makes, and how long each took.
func (m *measurement) pageFrame(now time.Time, build, total time.Duration) {
	m.pageMu.Lock()
	defer m.pageMu.Unlock()
	if m.pageFirst.IsZero() {
		m.pageFirst = now
		time.AfterFunc(idleWait, m.startPageFrames)
		return
	}
	if !m.pageOn {
		return
	}
	if !m.pageLast.IsZero() {
		m.pageGaps = append(m.pageGaps, now.Sub(m.pageLast))
	}
	m.pageLast = now
	m.pageBuilds = append(m.pageBuilds, build)
	m.pageTotals = append(m.pageTotals, total)
}

func (m *measurement) startPageFrames() {
	m.pageMu.Lock()
	m.pageOn = true
	m.pageMu.Unlock()
	js.Global().Set("tcBenchStarted", true)
	time.AfterFunc(panFor, m.tellPageFrames)
}

func (m *measurement) tellPageFrames() {
	m.pageMu.Lock()
	m.pageOn = false
	n, secs := len(m.pageTotals), panFor.Seconds()
	result := map[string]any{
		"frames": n, "seconds": rounded(secs), "fps": rounded(float64(n) / secs),
		"interval": timesMs(bench.TimesOf(m.pageGaps)), "build": timesMs(bench.TimesOf(m.pageBuilds)), "frame": timesMs(bench.TimesOf(m.pageTotals)),
	}
	m.pageMu.Unlock()
	m.tell(result)
}

// gridState is the state of a grid measurement: gridOf's charts of BINANCE:BTCUSDT on 1h, each on its own
// 3,000 bars, the first on the fixture's last ones.
func (m *measurement) gridState() []byte {
	g := gridOf[m.mode]
	panes := make([]map[string]any, g.charts)
	for i := range panes {
		sym := "BINANCE:BTCUSDT"
		if i > 0 {
			sym += "~" + strconv.Itoa(i)
		}
		panes[i] = map[string]any{"symbol": sym, "tf": "1h", "type": "candles", "indicators": []any{}}
	}
	b, _ := json.Marshal(map[string]any{
		"layout": g.id, "panes": panes, "active": 0,
		"settings": map[string]any{"theme": "dark", "volume": true, "bars": 3000},
	})
	return b
}

// generated is the state's "drawings" member for a measurement that has drawings, with a comma before it,
// or "". The bars they go on are the server's, asked for once more than the chart will.
func (m *measurement) generated(ctx context.Context) string {
	n := drawingsOf[m.mode]
	if n == 0 {
		return ""
	}
	status, body, err := m.server.Do(ctx, webclient.Request{Method: "GET", Path: "/api/candles?symbol=BINANCE%3ABTCUSDT&tf=1h&limit=50000"})
	if err != nil || status != 200 {
		return ""
	}
	ch, err := (&webclient.Client{Fetch: canned{"/api/candles": body}}).Candles(ctx, "", "", 0)
	if err != nil {
		return ""
	}
	b, err := json.Marshal(map[string]any{"BINANCE:BTCUSDT": bench.Drawings(ch.Candles, n)})
	if err != nil {
		return ""
	}
	return `,"drawings":` + string(b)
}

// tellLoad is the time of the mark that boot.js makes when it takes the loader page away, and how the
// program came: programBytes is 0 or a few hundred when the browser had it.
func (m *measurement) tellLoad(bars int) {
	perf := js.Global().Get("performance")
	entry := func(name string) js.Value {
		es := perf.Call("getEntriesByName", name)
		if es.Length() == 0 {
			return js.ValueOf(map[string]any{})
		}
		return es.Index(0)
	}
	program := entry(js.Global().Get("location").Get("origin").String() + "/app/app.wasm")
	m.tell(map[string]any{
		"bars":         bars,
		"firstChartMs": float(entry("tc-first-chart").Get("startTime")),
		"programMs":    float(program.Get("responseEnd")),
		"programBytes": float(program.Get("transferSize")),
	})
}

func (m *measurement) tellPan(bars int) {
	r := m.pan.Result()
	out := map[string]any{
		"bars": bars, "visible": r.MaxVisible, "frames": r.Frames, "seconds": rounded(r.Seconds), "fps": rounded(r.FPS),
		"interval": timesMs(r.Interval), "build": timesMs(r.Build), "frame": timesMs(r.Frame),
	}
	if m.mode == "pan-custom" {
		out["runs"] = m.runs
	}
	m.tell(out)
}

// idle counts the frames of a page that nobody touches.
func (m *measurement) idle() {
	time.Sleep(idleWait)
	before := m.frames
	time.Sleep(idleFor)
	m.tell(map[string]any{"frames": m.frames - before, "seconds": idleFor.Seconds()})
}

// decode is how long the page takes to make bars of the server's answer.
func (m *measurement) decode() time.Duration {
	c := webclient.Client{Fetch: canned{"/api/candles": m.candleJSON}}
	t0 := time.Now()
	c.Candles(context.Background(), "", "", 0) // the same answer for any chart
	return time.Since(t0)
}

func (m *measurement) decodes(bars int) {
	took := make([]time.Duration, repeats)
	for i := range took {
		took[i] = m.decode()
	}
	m.tell(map[string]any{"bars": bars, "bytes": len(m.candleJSON), "firstMs": ms(m.firstTook), "decode": timesMs(bench.TimesOf(took))})
}

// updates is how long a change of one drawing holds the page's state when it has 5,000. The state is
// another one than the page's, with nothing behind it.
func (m *measurement) updates() {
	const symbols, each = 50, 100
	st := remote.Open(context.Background(), remote.Options{Transport: &webclient.Client{Fetch: canned{
		"/api/health": []byte(`{"dataDirId":"bench","drawingsBySymbol":true,"drawingsRev":true,"layoutsById":true,"stateChanges":true,"patchNumbers":true}`),
		"/api/state":  drawings(symbols, each),
	}}})
	took := make([]time.Duration, repeats)
	for i := range took {
		price := 50000 + float64(i)
		t0 := time.Now()
		st.Update(shell.Origin, func(s *state.State) {
			list, _ := s.Drawings.Get("BENCH:S0")
			list[0].Points[1].Price = &price
		})
		took[i] = time.Since(t0)
	}
	m.tell(map[string]any{"drawings": symbols * each, "updateMs": ms(took[0]), "update": timesMs(bench.TimesOf(took))})
}

// drawings is a state with as many trend lines on each of as many symbols.
func drawings(symbols, each int) []byte {
	b := []byte(`{"drawings":{`)
	for s := range symbols {
		if s > 0 {
			b = append(b, ',')
		}
		b = fmt.Appendf(b, `"BENCH:S%d":[`, s)
		for d := range each {
			if d > 0 {
				b = append(b, ',')
			}
			t := 1700000000 + 3600*d
			b = fmt.Appendf(b, `{"id":"d%d-%d","type":"trend","points":[{"time":%d,"price":%d.25},{"time":%d,"price":%d.75}],"color":"#2962ff"}`,
				s, d, t, 40000+d, t+360000, 41000+d)
		}
		b = append(b, ']')
	}
	return append(b, `}}`...)
}

// tell puts the result where it is read: window.tcBench and the tab's title. Every result has what it was
// measured in: the window, the clock's smallest step, the memory that Go has of the page's, and whether the
// tab was hidden meanwhile, which makes a result of frames worthless.
func (m *measurement) tell(result map[string]any) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	window := js.Global()
	result["bench"] = m.mode
	if n := drawingsOf[m.mode]; n > 0 {
		result["drawings"] = n
	}
	if g := gridOf[m.mode]; g.charts > 0 {
		result["charts"] = g.charts
	}
	result["window"] = fmt.Sprintf("%vx%v@%v", float(window.Get("innerWidth")), float(window.Get("innerHeight")), pixelRatio())
	result["clockMs"] = clockStep().Seconds() * 1000
	result["memoryMB"] = rounded(float64(mem.Sys) / (1 << 20))
	if m.hidden {
		result["hidden"] = true
	}
	b, _ := json.Marshal(result) // numbers and texts: no error
	window.Set("tcBench", window.Get("JSON").Call("parse", string(b)))
	if doc := window.Get("document"); doc.Type() == js.TypeObject {
		doc.Set("title", string(b))
	}
}

// clockStep is the smallest step of the clock that all of this is measured with, performance.now, or how
// long Go takes to read it if that is longer. Browsers round it, to 0.1 ms or more, and to less in a page that
// is cross-origin isolated, as webbench's are.
func clockStep() time.Duration {
	step := time.Hour
	at := time.Now()
	for range 10 {
		next := time.Now()
		for i := 0; i < 1e6 && !next.After(at); i++ {
			next = time.Now()
		}
		step, at = min(step, next.Sub(at)), next
	}
	return step
}

// ms is d in milliseconds, to the microsecond.
func ms(d time.Duration) float64 { return rounded(d.Seconds() * 1000) }

func rounded(v float64) float64 { return math.Round(v*1000) / 1000 }

func timesMs(t bench.Times) map[string]any {
	return map[string]any{"p50": ms(t.P50), "p95": ms(t.P95), "p99": ms(t.P99), "max": ms(t.Max)}
}

// canned is a Fetcher that has every answer, by path.
type canned map[string][]byte

func (c canned) Do(_ context.Context, r webclient.Request) (int, []byte, error) {
	path, _, _ := strings.Cut(r.Path, "?")
	return 200, c[path], nil
}

// dial is the live feed's socket in pan-custom: no exchange is asked, and the chart gets its last bar with
// another price every liveEvery, as from Binance.
func (m *measurement) dial(context.Context, string) (live.Conn, error) {
	return &benchSocket{m: m, closed: make(chan struct{}, 1)}, nil
}

type benchSocket struct {
	m      *measurement
	n      int
	closed chan struct{}
}

func (s *benchSocket) Read(ctx context.Context) ([]byte, error) {
	select {
	case <-time.After(liveEvery):
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.closed:
		return nil, errors.New("closed")
	}
	b := s.m.last.Load()
	if b == nil {
		return []byte(`{}`), nil // nothing for the feed
	}
	s.n++
	return fmt.Appendf(nil, `{"k":{"t":%d,"o":%g,"h":%g,"l":%g,"c":%g,"v":%g}}`,
		b.Time*1000, b.Open, b.High, b.Low, b.Low+(b.High-b.Low)*float64(s.n%10)/10, b.Volume+float64(s.n)), nil
}

func (s *benchSocket) Close() {
	select {
	case s.closed <- struct{}{}:
	default:
	}
}

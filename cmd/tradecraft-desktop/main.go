// Command tradecraft-desktop is a spike of TradeCraft as a native desktop app: one chart window
// drawn with Gio, loading bars in-process through internal/providers. No browser, no JavaScript.
//
//	go run ./cmd/tradecraft-desktop                      # BINANCE:BTCUSDT, 1W
//	go run ./cmd/tradecraft-desktop -tf 1h -limit 50000  # stress test
//	go run ./cmd/tradecraft-desktop -bench 10s           # scripted pan/zoom, prints frame stats
//
// Set TC_LAUNCH_NS to the launch time in Unix nanoseconds to have startup measured from it.
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

var start = time.Now()

func main() {
	symbol := flag.String("symbol", "BINANCE:BTCUSDT", "symbol to chart")
	tf := flag.String("tf", "1W", "timeframe")
	limit := flag.Int("limit", 3000, "bars to load (the browser UI's default is 3000; at most 50000)")
	bench := flag.Duration("bench", 0, "after the chart loads, pan and zoom by script for this long, print frame stats and exit")
	cross := flag.String("crosshair", "", "debug: put the crosshair at x,y (fractions of the chart area) for screenshots")
	fonts := flag.String("font", "system", `"system" (the Mac's system fonts, like the browser) or "go" (bundled Go fonts)`)
	typeface := flag.String("typeface", "", "with -font system: the font families to use, comma separated (default SF Pro, as the browser's -apple-system)")
	zoomOut := flag.Bool("bench-zoomed-out", false, "with -bench: zoom all the way out first (most bars on screen) and only pan")
	rects := flag.Bool("rects", false, "draw each candle and volume bar as its own rectangle instead of one path per colour (less GPU memory, more CPU)")
	flag.Parse()
	chart.BatchPaths = !*rects

	if ns, err := strconv.ParseInt(os.Getenv("TC_LAUNCH_NS"), 10, 64); err == nil {
		start = time.Unix(0, ns)
	}
	ui := newUI(*symbol, *tf, *limit, *fonts, *typeface)
	ui.bench, ui.benchOut = *bench, *zoomOut
	if _, err := fmt.Sscanf(*cross, "%f,%f", &ui.crossX, &ui.crossY); err != nil {
		ui.crossX = -1
	}
	go func() {
		w := new(app.Window)
		w.Option(app.Title("TradeCraft"), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(unit.Dp(480), unit.Dp(320)))
		ui.w = w
		pinch.Start(w.Invalidate)
		ui.load(*tf, *limit)
		if err := ui.run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

type ui struct {
	w      *app.Window
	shaper *text.Shaper
	theme  chart.Theme
	chart  *chart.Chart
	symbol string

	tfButtons []tfButton
	loading   string
	status    string
	errMsg    string
	loadedAt  time.Time

	firstFrame, firstChart bool
	bench                  time.Duration
	benchOut               bool
	crossX, crossY         float32
	benchStart             time.Time
	stats                  frameStats
}

type tfButton struct {
	label, tf string
	limit     int
	click     widget.Clickable
}

type loaded struct {
	data *chart.Data
	err  error
	took time.Duration
}

func newUI(symbol, tf string, limit int, fonts, typeface string) *ui {
	u := &ui{symbol: symbol, theme: chart.Dark}
	t0 := time.Now()
	if fonts == "go" {
		u.shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	} else {
		// The browser asks for -apple-system; these are its names in the system font index.
		u.shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
		if typeface == "" {
			typeface = "SF Pro Text, SF Pro, System Font, .AppleSystemUIFont, Helvetica Neue, Helvetica"
		}
		u.theme.Font = font.Font{Typeface: font.Typeface(typeface)}
	}
	log.Printf("shaper ready in %v (fonts=%s)", time.Since(t0).Round(time.Microsecond), fonts)
	u.chart = chart.New(u.shaper, u.theme)
	for _, b := range []struct {
		l, tf string
		n     int
	}{{"1m", "1m", 3000}, {"5m", "5m", 3000}, {"1h", "1h", 3000}, {"4h", "4h", 3000}, {"1D", "1D", 3000}, {"1W", "1W", 3000}, {"50k × 1h", "1h", 50000}, {"50k × 1m", "1m", 50000}} {
		u.tfButtons = append(u.tfButtons, tfButton{label: b.l, tf: b.tf, limit: b.n})
	}
	u.loading = tf + "/" + strconv.Itoa(limit)
	return u
}

var results = make(chan loaded, 4)

func (u *ui) load(tf string, limit int) {
	u.loading = tf + "/" + strconv.Itoa(limit)
	u.status = "Loading " + tf + "…"
	go func() {
		t0 := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		ch, err := providers.GetCandles(ctx, u.symbol, tf, limit)
		if err != nil {
			results <- loaded{err: err, took: time.Since(t0)}
			u.w.Invalidate()
			return
		}
		res, err := ta.Compute("ema", ch.Candles, ta.Params{"length": 21.0})
		var lines []chart.Line
		if err == nil {
			lines = append(lines, chart.Line{Label: "EMA 21", Color: chart.Hex("#2962ff"), Width: 1, Values: res.Series["value"]})
		}
		intraday := isIntraday(tf)
		loc := time.UTC
		if intraday {
			loc = time.Local // web/js/chart.js shifts intraday bars to local time, D and up stay UTC
		}
		results <- loaded{data: &chart.Data{Symbol: ch.Symbol, Tf: ch.Tf, Provider: ch.Provider, Bars: ch.Candles, Lines: lines, Loc: loc, Intraday: intraday}, took: time.Since(t0)}
		u.w.Invalidate()
	}()
}

func isIntraday(tf string) bool {
	t, err := series.ParseTf(tf)
	return err == nil && t.Seconds < 86400
}

func (u *ui) run() error {
	var ops op.Ops
	for {
		switch e := u.w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			t0 := time.Now()
			select {
			case r := <-results:
				u.loading = ""
				if r.err != nil {
					u.errMsg = r.err.Error()
					u.status = ""
				} else {
					u.errMsg = ""
					u.chart.SetData(r.data)
					u.loadedAt = time.Now()
					u.status = fmt.Sprintf("%d bars in %v", len(r.data.Bars), r.took.Round(time.Millisecond))
					log.Printf("loaded %s %s: %d bars from %s in %v", r.data.Symbol, r.data.Tf, len(r.data.Bars), r.data.Provider, r.took.Round(time.Millisecond))
					go logMem()
				}
			default:
			}
			for _, p := range pinch.Drain() {
				u.chart.Zoom(p.Factor, p.X)
			}
			gtx := app.NewContext(&ops, e)
			benching := u.benchStep(gtx)
			u.layout(gtx)
			build := time.Since(t0)
			e.Frame(gtx.Ops)
			total := time.Since(t0)
			u.afterFrame(build, total, benching)
		}
	}
}

func (u *ui) afterFrame(build, total time.Duration, benching bool) {
	now := time.Now()
	if !u.firstFrame {
		u.firstFrame = true
		log.Printf("first frame %v after launch", now.Sub(start).Round(time.Millisecond))
	}
	if !u.firstChart && u.chart.Data() != nil {
		u.firstChart = true
		log.Printf("first chart frame %v after launch (%d bars)", now.Sub(start).Round(time.Millisecond), len(u.chart.Data().Bars))
		if u.bench > 0 {
			u.benchStart = now
			u.stats = frameStats{}
			u.w.Invalidate()
		}
	}
	if benching {
		u.stats.add(build, total, now, u.chart.VisibleBars())
		if now.Sub(u.benchStart) >= u.bench {
			u.stats.report(u.chart.Data())
			os.Exit(0)
		}
		u.w.Invalidate()
	}
}

// benchStep pans and zooms by script, about what a user dragging and pinching does: a slow sweep
// left and right, with the zoom breathing in and out.
func (u *ui) benchStep(gtx layout.Context) bool {
	if u.benchStart.IsZero() || u.chart.Data() == nil {
		return false
	}
	t := time.Since(u.benchStart).Seconds()
	w := u.chart.PlotWidth()
	u.chart.Pan(math.Sin(t*1.3) * 30 * float64(gtx.Metric.PxPerDp))
	if u.benchOut {
		u.chart.ZoomAt(1e-3, w) // stays at the minimum bar spacing
	} else {
		u.chart.ZoomAt(math.Exp(math.Sin(t*0.7)*0.03), w*0.6)
	}
	return true
}

var (
	colPanel = chart.Hex("#2a2e39")
	colWhite = color.NRGBA{255, 255, 255, 255}
)

func (u *ui) layout(gtx layout.Context) {
	for i := range u.tfButtons {
		b := &u.tfButtons[i]
		if b.click.Clicked(gtx) {
			u.load(b.tf, b.limit)
		}
	}
	// Keyboard: 1..8 pick the toolbar buttons in order.
	for {
		ev, ok := gtx.Event(key.Filter{Name: ""})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if k, err := strconv.Atoi(string(e.Name)); err == nil && k >= 1 && k <= len(u.tfButtons) {
				b := u.tfButtons[k-1]
				u.load(b.tf, b.limit)
			}
		}
	}
	paint.Fill(gtx.Ops, u.theme.Bg)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.toolbar),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if u.crossX >= 0 {
				u.chart.SetHover(f32.Pt(u.crossX*float32(gtx.Constraints.Max.X), u.crossY*float32(gtx.Constraints.Max.Y)))
			}
			d := u.chart.Layout(gtx)
			if msg := u.errMsg; msg != "" || u.chart.Data() == nil {
				if msg == "" {
					msg = "Loading…"
				}
				u.label(gtx, msg, 13, u.theme.Muted, font.Normal, image.Pt(gtx.Dp(16), gtx.Dp(16)))
			}
			return d
		}),
	)
}

func (u *ui) toolbar(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(44)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, u.theme.Bg, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, u.theme.Border, clip.Rect{Min: image.Pt(0, h-max(1, gtx.Dp(1))), Max: size}.Op())
	x := gtx.Dp(10)
	logo(gtx, image.Pt(x, (h-gtx.Dp(22))/2), gtx.Dp(22))
	x += gtx.Dp(22) + gtx.Dp(10)
	tick := u.symbol
	if k := strings.IndexByte(tick, ':'); k >= 0 {
		tick = tick[k+1:]
	}
	x += u.label(gtx, tick, 13, u.theme.Text, font.SemiBold, image.Pt(x, (h-gtx.Dp(18))/2)).X + gtx.Dp(12)
	paint.FillShape(gtx.Ops, u.theme.Border, clip.Rect{Min: image.Pt(x, gtx.Dp(10)), Max: image.Pt(x+max(1, gtx.Dp(1)), h-gtx.Dp(10))}.Op())
	x += gtx.Dp(6)
	cur := ""
	if d := u.chart.Data(); d != nil {
		cur = d.Tf + "/" + strconv.Itoa(len(d.Bars))
	}
	for i := range u.tfButtons {
		b := &u.tfButtons[i]
		active := strings.HasPrefix(cur, b.tf+"/") && (b.limit == 50000) == (len(u.chart.Data().Bars) > 10000)
		t := op.Offset(image.Pt(x, (h-gtx.Dp(32))/2)).Push(gtx.Ops)
		dims := b.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			col := u.theme.Text
			if active {
				col = chart.Hex("#2962ff")
			}
			m := op.Record(gtx.Ops)
			sz := u.label(gtx, b.label, 13, col, font.Normal, image.Pt(gtx.Dp(9), 0))
			call := m.Stop()
			bsz := image.Pt(sz.X+gtx.Dp(18), gtx.Dp(32))
			if b.click.Hovered() || active {
				paint.FillShape(gtx.Ops, colPanel, clip.RRect{Rect: image.Rectangle{Max: bsz}, NW: gtx.Dp(4), NE: gtx.Dp(4), SW: gtx.Dp(4), SE: gtx.Dp(4)}.Op(gtx.Ops))
			}
			t := op.Offset(image.Pt(0, (bsz.Y-sz.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			t.Pop()
			return layout.Dimensions{Size: bsz}
		})
		t.Pop()
		x += dims.Size.X + gtx.Dp(2)
	}
	status := u.status
	if u.loading != "" {
		status = "Loading " + u.loading + "…"
	}
	if status != "" {
		m := op.Record(gtx.Ops)
		sz := u.label(gtx, status, 12, u.theme.Muted, font.Normal, image.Point{})
		call := m.Stop()
		t := op.Offset(image.Pt(size.X-sz.X-gtx.Dp(12), (h-sz.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
	}
	return layout.Dimensions{Size: size}
}

func (u *ui) label(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight, at image.Point) image.Point {
	t := op.Offset(at).Push(gtx.Ops)
	defer t.Pop()
	cm := op.Record(gtx.Ops)
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	mat := cm.Stop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	f := u.theme.Font
	f.Weight = w
	return widget.Label{MaxLines: 1}.Layout(gtx, u.shaper, f, size, s, mat).Size
}

// logo is docs/BRAND.md's mark: a T whose stem is a candlestick, white on a #2962ff tile.
func logo(gtx layout.Context, at image.Point, size int) {
	s := float32(size) / 32
	r := func(x, y, w, h, rad float32) clip.RRect {
		rr := int(rad * s)
		return clip.RRect{Rect: image.Rect(at.X+int(x*s), at.Y+int(y*s), at.X+int((x+w)*s), at.Y+int((y+h)*s)), NW: rr, NE: rr, SW: rr, SE: rr}
	}
	paint.FillShape(gtx.Ops, chart.Hex("#2962ff"), r(0, 0, 32, 32, 7).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colWhite, r(6, 6, 20, 4.5, 1.5).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colWhite, r(15, 9, 2, 18, 1).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colWhite, r(12, 14, 8, 8, 1.5).Op(gtx.Ops))
}

// frameStats collects frame times during the benchmark.
type frameStats struct {
	build, total []time.Duration
	last         time.Time
	gaps         []time.Duration
	visible      []int
}

func (s *frameStats) add(build, total time.Duration, now time.Time, visible int) {
	s.build = append(s.build, build)
	s.total = append(s.total, total)
	if !s.last.IsZero() {
		s.gaps = append(s.gaps, now.Sub(s.last))
	}
	s.last = now
	s.visible = append(s.visible, visible)
}

func (s *frameStats) report(d *chart.Data) {
	pct := func(xs []time.Duration, p float64) time.Duration {
		if len(xs) == 0 {
			return 0
		}
		ys := append([]time.Duration(nil), xs...)
		sort.Slice(ys, func(i, j int) bool { return ys[i] < ys[j] })
		return ys[min(len(ys)-1, int(p*float64(len(ys))))]
	}
	var sum time.Duration
	for _, g := range s.gaps {
		sum += g
	}
	fps := 0.0
	if sum > 0 {
		fps = float64(len(s.gaps)) / sum.Seconds()
	}
	minV, maxV := math.MaxInt, 0
	for _, v := range s.visible {
		minV, maxV = min(minV, v), max(maxV, v)
	}
	ms := func(d time.Duration) string { return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000) }
	fmt.Printf("BENCH %s %s bars=%d frames=%d fps=%.1f visible=%d..%d\n", d.Symbol, d.Tf, len(d.Bars), len(s.total), fps, minV, maxV)
	fmt.Printf("BENCH build(layout) p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.build, .5)), ms(pct(s.build, .95)), ms(pct(s.build, .99)), ms(pct(s.build, 1)))
	fmt.Printf("BENCH frame(layout+submit) p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.total, .5)), ms(pct(s.total, .95)), ms(pct(s.total, .99)), ms(pct(s.total, 1)))
	fmt.Printf("BENCH interval p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.gaps, .5)), ms(pct(s.gaps, .95)), ms(pct(s.gaps, .99)), ms(pct(s.gaps, 1)))
	if mb := peakRSSMB(); mb > 0 {
		fmt.Printf("BENCH peak RSS %.1f MB\n", mb)
	}
}

// logMem prints the Go heap after a load, then returns freed pages to the OS. Decoding 50 pages
// of JSON leaves a heap far bigger than the bars themselves, and Go's scavenger gives it back
// only slowly.
func logMem() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	log.Printf("heap after load: alloc %.1f MB, sys %.1f MB", float64(m.HeapAlloc)/1e6, float64(m.HeapSys)/1e6)
	if f := os.Getenv("TC_HEAPPROF"); f != "" {
		if out, err := os.Create(f); err == nil {
			_ = pprof.WriteHeapProfile(out)
			out.Close()
		}
	}
	if os.Getenv("TC_NO_FREE") == "" {
		debug.FreeOSMemory()
		runtime.ReadMemStats(&m)
		log.Printf("heap after FreeOSMemory: alloc %.1f MB, released %.1f MB", float64(m.HeapAlloc)/1e6, float64(m.HeapReleased)/1e6)
	}
}

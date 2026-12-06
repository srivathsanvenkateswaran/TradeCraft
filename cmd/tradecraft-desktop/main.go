// Command tradecraft-desktop is a spike of TradeCraft as a native desktop app: one chart window
// drawn with Gio, loading bars in-process through internal/providers. No browser, no JavaScript.
//
//	go run ./cmd/tradecraft-desktop                      # BINANCE:BTCUSDT, 1W
//	go run ./cmd/tradecraft-desktop -tf 1h -limit 50000  # stress test
//	go run ./cmd/tradecraft-desktop -bench 10s           # scripted pan/zoom, prints frame stats
//
// The measurement and screenshot hooks are in diag.go, behind their own flags.
package main

import (
	"context"
	"flag"
	"image"
	"image/color"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// loadTimeout bounds one chart load; 50 pages of 1m bars take 10 to 15 s.
const loadTimeout = 90 * time.Second

func main() {
	symbol := flag.String("symbol", "BINANCE:BTCUSDT", "symbol to chart")
	tf := flag.String("tf", "1W", "timeframe")
	limit := flag.Int("limit", 3000, "bars to load (the browser UI's default is 3000; at most 50000)")
	rects := flag.Bool("rects", false, "draw each candle and volume bar as its own rectangle instead of one path per colour (less GPU memory, more CPU)")
	dg := diagFlags()
	flag.Parse()

	u := newUI(*symbol)
	u.chart.BatchPaths = !*rects
	u.diag = dg.start()
	go func() {
		w := new(app.Window)
		w.Option(app.Title("TradeCraft"), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(unit.Dp(480), unit.Dp(320)))
		u.w = w
		u.loads.wake = w.Invalidate
		u.load(*tf, *limit)
		if err := u.run(); err != nil {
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
	loads     loader[*chart.Data]
	shown     string // label of the load on screen
	status    string
	errMsg    string

	view      uintptr         // the window's NSView, for pinch events
	chartRect image.Rectangle // where the chart was laid out, in window device pixels
	pinchMu   sync.Mutex
	pinches   []pinch.Event

	diag *diag // nil unless a diagnostic flag is set
}

type tfButton struct {
	label, tf string
	limit     int
	click     widget.Clickable
}

func newUI(symbol string) *ui {
	u := &ui{symbol: symbol, theme: chart.Dark, loads: loader[*chart.Data]{timeout: loadTimeout}}
	// Only the bundled Inter: the same text on every platform, real bold weights, and no
	// parsing of the system's variable fonts.
	u.shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))
	u.theme.Font = font.Font{Typeface: fonts.Typeface}
	u.chart = chart.New(u.shaper, u.theme)
	for _, b := range []struct {
		l, tf string
		n     int
	}{{"1m", "1m", 3000}, {"5m", "5m", 3000}, {"1h", "1h", 3000}, {"4h", "4h", 3000}, {"1D", "1D", 3000}, {"1W", "1W", 3000}, {"50k × 1h", "1h", 50000}, {"50k × 1m", "1m", 50000}} {
		u.tfButtons = append(u.tfButtons, tfButton{label: b.l, tf: b.tf, limit: b.n})
	}
	return u
}

func loadLabel(tf string, limit int) string { return tf + "/" + strconv.Itoa(limit) }

// load starts loading tf. A load already running is cancelled and its result dropped.
func (u *ui) load(tf string, limit int) {
	symbol := u.symbol
	u.loads.Start(loadLabel(tf, limit), func(ctx context.Context) (*chart.Data, error) {
		ch, err := providers.LoadCandles(ctx, symbol, tf, limit)
		if err != nil {
			return nil, err
		}
		var lines []chart.Overlay
		if res, err := ta.Compute("ema", ch.Candles, ta.Params{"length": 21.0}); err == nil {
			lines = append(lines, chart.Overlay{Label: "EMA 21", Color: theme.Hex("#2962ff"), Width: 1, Values: res.Series["value"]})
		}
		t, _ := series.ParseTf(tf)
		intraday := t.Seconds < 86400
		return &chart.Data{
			Symbol: ch.Symbol, Tf: ch.Tf, Provider: ch.Provider, Bars: ch.Candles, Lines: lines,
			Shift: scale.Shift(intraday, time.Now()),
			Time:  scale.TimeFormat{TimeVisible: intraday, SecondsVisible: t.Seconds < 60},
		}, nil
	})
}

func (u *ui) run() error {
	var ops op.Ops
	for {
		switch e := u.w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ViewEvent:
			u.watchPinch(viewHandle(e))
		case app.FrameEvent:
			t0 := time.Now()
			u.applyLoad()
			u.applyPinches()
			gtx := app.NewContext(&ops, e)
			benching := u.diag.step(u, gtx)
			u.layout(gtx)
			build := time.Since(t0)
			e.Frame(gtx.Ops)
			u.diag.frameDone(u, build, time.Since(t0), benching)
		}
	}
}

// applyLoad shows the latest load's result once it arrives.
func (u *ui) applyLoad() {
	r, ok := u.loads.Take()
	if !ok {
		return
	}
	if r.err != nil {
		u.errMsg, u.status = r.err.Error(), ""
		return
	}
	d := r.val
	u.errMsg = ""
	u.shown = r.label
	u.chart.SetSeries(d)
	u.status = strconv.Itoa(len(d.Bars)) + " bars in " + r.took.Round(time.Millisecond).String()
	log.Printf("loaded %s %s: %d bars from %s in %v", d.Symbol, d.Tf, len(d.Bars), d.Provider, r.took.Round(time.Millisecond))
	u.diag.loaded()
}

// watchPinch routes this window's pinch gestures to u.pinches.
func (u *ui) watchPinch(view uintptr) {
	if u.view != 0 {
		pinch.Watch(u.view, nil)
	}
	u.view = view
	pinch.Watch(view, func(e pinch.Event) {
		u.pinchMu.Lock()
		u.pinches = append(u.pinches, e)
		u.pinchMu.Unlock()
		u.w.Invalidate()
	})
}

// applyPinches zooms the chart for pinches made over it, at the pinch's x in the chart.
func (u *ui) applyPinches() {
	u.pinchMu.Lock()
	ps := u.pinches
	u.pinches = nil
	u.pinchMu.Unlock()
	for _, p := range ps {
		if pt := image.Pt(int(p.X), int(p.Y)); pt.In(u.chartRect) {
			u.chart.Pinch(p.Factor, p.X-float32(u.chartRect.Min.X))
		}
	}
}

var (
	colPanel  = theme.Hex("#2a2e39")
	colWhite  = color.NRGBA{255, 255, 255, 255}
	colAccent = theme.Hex("#2962ff")
)

func (u *ui) layout(gtx layout.Context) {
	for i := range u.tfButtons {
		b := &u.tfButtons[i]
		if b.click.Clicked(gtx) {
			u.load(b.tf, b.limit)
		}
	}
	// Keyboard: 1..8 pick the toolbar buttons in order. Other keys are left to the chart.
	for i := range u.tfButtons {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.Name(strconv.Itoa(i + 1))})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				b := &u.tfButtons[i]
				u.load(b.tf, b.limit)
			}
		}
	}
	paint.Fill(gtx.Ops, u.theme.Bg)
	top := 0
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := u.toolbar(gtx)
			top = d.Size.Y
			return d
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			u.chartRect = image.Rectangle{Min: image.Pt(0, top), Max: image.Pt(gtx.Constraints.Max.X, top+gtx.Constraints.Max.Y)}
			u.diag.hover(u, gtx.Constraints.Max)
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
	for i := range u.tfButtons {
		b := &u.tfButtons[i]
		active := loadLabel(b.tf, b.limit) == u.shown
		t := op.Offset(image.Pt(x, (h-gtx.Dp(32))/2)).Push(gtx.Ops)
		dims := b.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			col := u.theme.Text
			if active {
				col = colAccent
			}
			m := op.Record(gtx.Ops)
			sz := u.label(gtx, b.label, 13, col, font.Normal, image.Pt(gtx.Dp(9), 0))
			call := m.Stop()
			bsz := image.Pt(sz.X+gtx.Dp(18), gtx.Dp(32))
			if b.click.Hovered() || active {
				rr := gtx.Dp(4)
				paint.FillShape(gtx.Ops, colPanel, clip.RRect{Rect: image.Rectangle{Max: bsz}, NW: rr, NE: rr, SW: rr, SE: rr}.Op(gtx.Ops))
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
	if p := u.loads.Pending(); p != "" {
		status = "Loading " + p + "…"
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
	paint.FillShape(gtx.Ops, colAccent, r(0, 0, 32, 32, 7).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colWhite, r(6, 6, 20, 4.5, 1.5).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colWhite, r(15, 9, 2, 18, 1).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colWhite, r(12, 14, 8, 8, 1.5).Op(gtx.Ops))
}

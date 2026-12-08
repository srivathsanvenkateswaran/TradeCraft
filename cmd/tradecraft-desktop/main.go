// Command tradecraft-desktop is TradeCraft as a native desktop app, so far one chart in a window. It is
// drawn with Gio and loads bars in-process through internal/providers. No browser, no JavaScript.
//
//	go run ./cmd/tradecraft-desktop                      # BINANCE:BTCUSDT, 1W
//	go run ./cmd/tradecraft-desktop -tf 1h -limit 50000  # stress test
//	go run ./cmd/tradecraft-desktop -bench 10s           # scripted pan/zoom, prints frame stats
//	go run ./cmd/tradecraft-desktop -type renko -theme light -scale log \
//	    -fixture internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz  # from a file, without the network
//	go run ./cmd/tradecraft-desktop -gallery -theme light  # the widget kit's gallery and no chart
//
// Until the app has menus, T shows the next chart type, Shift+T the previous one, and K switches between
// the themes.
//
// The measurement and screenshot hooks are in diag.go, behind their own flags. perf.sh runs them.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"os"
	"runtime/debug"
	"slices"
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
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// loadTimeout bounds one chart load; 50 pages of 1m bars take 10 to 15 s.
const loadTimeout = 90 * time.Second

func main() {
	o, err := parseFlags(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\nRun it with -h for the flags.\n", err)
		os.Exit(2)
	}
	if o.gallery {
		go func() {
			w := new(app.Window)
			w.Option(app.Title("TradeCraft widgets"), app.Size(unit.Dp(900), unit.Dp(700)), app.MinSize(unit.Dp(480), unit.Dp(320)))
			if err := runGallery(w, o.theme); err != nil {
				log.Fatal(err)
			}
			os.Exit(0)
		}()
		app.Main()
		return
	}
	u := o.newUI()
	// By default Go lets the garbage grow to the size of what is in use, which is 20 to 30 MB with 50,000
	// bars. With half of that it collects every 1 to 4 seconds while the chart moves, for about 1 ms each time.
	debug.SetGCPercent(50)
	go func() {
		w := new(app.Window)
		w.Option(app.Title("TradeCraft"), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(unit.Dp(480), unit.Dp(320)))
		u.w = w
		u.loads.wake = w.Invalidate
		u.open(o)
		if err := u.run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

// options is what the flags say.
type options struct {
	symbol, tf string
	limit      int
	fixture    string // a file to load instead, or ""

	typ              chart.Type
	theme            theme.Tokens
	smallWeight      font.Weight
	mode             scale.Mode
	inverted, volume bool
	paths            bool
	specimen         bool
	gallery          bool // the widget kit's gallery instead of the chart

	diag diag
}

// parseFlags reads the command line without the program's name. With -h it prints the flags to help and
// returns flag.ErrHelp.
func parseFlags(args []string, help io.Writer) (*options, error) {
	o := &options{theme: theme.Dark, smallWeight: font.Normal}
	fs := flag.NewFlagSet("tradecraft-desktop", flag.ContinueOnError)
	// The flag package prints all flags after an error, which is then out of sight. main prints it.
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.symbol, "symbol", fixture.Symbol, "`symbol` to chart")
	fs.StringVar(&o.tf, "tf", "1W", "`timeframe`")
	fs.IntVar(&o.limit, "limit", 3000, "bars to load (the browser UI's default is 3000; at most 50000)")
	fs.StringVar(&o.fixture, "fixture", "", "load "+fixture.Symbol+" "+fixture.Tf+" from this `file` and nothing from the network")
	var ids []string
	for _, t := range chart.Types {
		ids = append(ids, t.ID())
	}
	fs.Func("type", "chart `type`: "+strings.Join(ids, ", ")+" (default candles)", func(s string) (err error) {
		o.typ, err = oneOf(s, ids, chart.Types[:])
		return err
	})
	fs.Func("theme", "`dark` or light (default dark)", func(s string) (err error) {
		o.theme, err = oneOf(s, []string{"dark", "light"}, []theme.Tokens{theme.Dark, theme.Light})
		return err
	})
	fs.Func("scale", "what the price axis measures: `normal`, log, percent or indexed (default normal)", func(s string) (err error) {
		o.mode, err = oneOf(s, []string{"normal", "log", "percent", "indexed"}, []scale.Mode{scale.Normal, scale.Log, scale.Percent, scale.Indexed})
		return err
	})
	fs.BoolVar(&o.inverted, "inverted", false, "put low prices at the top")
	fs.BoolVar(&o.volume, "volume", true, "show the volume; -volume=false hides it")
	fs.BoolVar(&o.paths, "paths", false, "draw the candles and volume bars as one path per colour instead of a rectangle each (more GPU memory, slower to lay out)")
	fs.Func("small-text-weight", "weight of the text under 13 sp, for judging it on a 1× display: `regular`, medium or semibold (default regular)", func(s string) (err error) {
		o.smallWeight, err = oneOf(s, []string{"regular", "medium", "semibold"}, []font.Weight{font.Normal, font.Medium, font.SemiBold})
		return err
	})
	fs.BoolVar(&o.specimen, "specimen", false, "draw a card over the chart with text in the sizes and weights that dialogs will use")
	fs.BoolVar(&o.gallery, "gallery", false, "show the widget kit's gallery and no chart; goes with -theme only")
	o.diag.addFlags(fs)

	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(help, "Flags of tradecraft-desktop:")
		fs.SetOutput(help)
		fs.PrintDefaults()
	}
	if err != nil {
		return nil, err
	}
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("%q isn't a flag; a bool is turned off with -name=false", fs.Arg(0))
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	// -gallery is checked first, so that what is said about another flag beside it names -gallery. The
	// flags are looked at in the order of their names, so the same line names the same flag every time.
	if o.gallery {
		var others []string
		for name := range set {
			if name != "gallery" && name != "theme" {
				others = append(others, name)
			}
		}
		if slices.Sort(others); len(others) > 0 {
			return nil, fmt.Errorf("-%s doesn't go with -gallery, which shows the widgets and no chart", others[0])
		}
	}
	if set["fixture"] && o.fixture == "" {
		return nil, errors.New("-fixture needs the path of a file")
	}
	for _, name := range []string{"symbol", "tf", "limit"} {
		if o.fixture != "" && set[name] {
			return nil, fmt.Errorf("-%s doesn't go with -fixture, which is all of %s %s in the file", name, fixture.Symbol, fixture.Tf)
		}
	}
	if err := o.diag.check(set); err != nil {
		return nil, err
	}
	return o, nil
}

// runGallery shows the widget kit's gallery in w until the window is closed.
func runGallery(w *app.Window, tokens theme.Tokens) error {
	th := kit.NewTheme(tokens, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	th.Host = new(kit.Host)
	page := kit.Gallery(th)
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			page.Layout(gtx)
			th.Host.Layout(gtx, th)
			e.Frame(gtx.Ops)
		}
	}
}

// oneOf is the value whose name is s.
func oneOf[T any](s string, names []string, values []T) (T, error) {
	if i := slices.Index(names, s); i >= 0 {
		return values[i], nil
	}
	var none T
	return none, fmt.Errorf("want one of %s", strings.Join(names, ", "))
}

type ui struct {
	w      *app.Window
	shaper *text.Shaper
	theme  chart.Theme
	chart  *chart.Chart
	symbol string
	// fetch gets bars over the network. With -fixture nothing calls it.
	fetch func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)

	tfButtons []tfButton // none with -fixture
	loads     loader[*chart.Data]
	shown     string // label of the load on screen
	freed     int    // see leavesGarbage
	status    string
	errMsg    string

	view      uintptr         // the window's NSView, for pinch events
	chartRect image.Rectangle // where the chart was laid out, in window device pixels
	pinchMu   sync.Mutex
	pinches   []pinch.Event

	specimen bool
	diag     *diag // nil unless a diagnostic flag is set
}

type tfButton struct {
	label, tf string
	limit     int
	click     widget.Clickable
}

func (o *options) newUI() *ui {
	u := &ui{
		symbol: o.symbol, fetch: providers.LoadCandles, loads: loader[*chart.Data]{timeout: loadTimeout},
		specimen: o.specimen, diag: o.diag.start(),
	}
	// Only the bundled Inter: the same text on every platform, real bold weights, and no
	// parsing of the system's variable fonts.
	u.shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))
	u.theme = chart.ThemeFor(o.theme)
	u.theme.SmallWeight = o.smallWeight
	u.chart = chart.New(u.shaper, u.theme)
	u.chart.BatchPaths = o.paths
	u.chart.ShowVolume = o.volume
	u.chart.SetType(o.typ)
	u.chart.SetMode(o.mode)
	u.chart.SetInverted(o.inverted)
	if o.fixture != "" {
		return u
	}
	for _, b := range []struct {
		l, tf string
		n     int
	}{{"1m", "1m", 3000}, {"5m", "5m", 3000}, {"1h", "1h", 3000}, {"4h", "4h", 3000}, {"1D", "1D", 3000}, {"1W", "1W", 3000}, {"50k × 1h", "1h", 50000}, {"50k × 1m", "1m", 50000}} {
		u.tfButtons = append(u.tfButtons, tfButton{label: b.l, tf: b.tf, limit: b.n})
	}
	return u
}

func loadLabel(tf string, limit int) string { return tf + "/" + strconv.Itoa(limit) }

// open starts loading what the flags say.
func (u *ui) open(o *options) {
	if o.fixture == "" {
		u.load(o.tf, o.limit)
		return
	}
	u.start("fixture", func(context.Context) (series.Chart, error) {
		bars, err := fixture.LoadFile(o.fixture)
		return series.Chart{Symbol: fixture.Symbol, Tf: fixture.Tf, Provider: fixture.Provider, Candles: bars}, err
	})
}

// load starts loading tf over the network.
func (u *ui) load(tf string, limit int) {
	symbol, fetch := u.symbol, u.fetch
	u.start(loadLabel(tf, limit), func(ctx context.Context) (series.Chart, error) {
		ch, err := fetch(ctx, symbol, tf, limit)
		ch.Candles = slices.Clone(ch.Candles) // these are in the provider's cache, and the chart changes its bars
		return ch, err
	})
}

// start gets bars in the background, which the chart then owns (see chart.SetSeries). A load already
// running is cancelled and its result dropped.
func (u *ui) start(label string, get func(context.Context) (series.Chart, error)) {
	u.loads.Start(label, func(ctx context.Context) (*chart.Data, error) {
		ch, err := get(ctx)
		if err != nil {
			return nil, err
		}
		t, _ := series.ParseTf(ch.Tf)
		intraday := t.Seconds < 86400
		return &chart.Data{
			Symbol: ch.Symbol, Tf: ch.Tf, Provider: ch.Provider, Bars: ch.Candles,
			Shift: scale.Shift(intraday, time.Now()),
			Time:  scale.TimeFormat{TimeVisible: intraday, SecondsVisible: t.Seconds < 60},
		}, nil
	})
}

// setType shows the bars as another chart type.
func (u *ui) setType(t chart.Type) {
	u.chart.SetType(t)
	u.setLines()
}

// setLines computes the EMA on the bars that the chart type shows, which are others for each type.
func (u *ui) setLines() {
	d := u.chart.Data()
	if d == nil {
		return
	}
	u.freed = 0
	var lines []chart.Overlay
	if res, err := ta.Compute("ema", chart.DisplayBars(u.chart.Type(), d.Bars), ta.Params{"length": 21.0}); err == nil {
		lines = append(lines, chart.Overlay{Label: "EMA 21", Color: theme.Hex("#2962ff"), Width: 1, Values: res.Series["value"]})
	}
	u.chart.SetLines(lines)
}

// toggleTheme switches between the dark theme and the light one.
func (u *ui) toggleTheme() {
	next := theme.Light
	if u.theme.Tokens.Name == next.Name {
		next = theme.Dark
	}
	weight := u.theme.SmallWeight
	u.theme = chart.ThemeFor(next)
	u.theme.SmallWeight = weight
	u.chart.Theme = u.theme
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
			benching := u.diag.step(u)
			u.layout(gtx)
			build := time.Since(t0)
			e.Frame(gtx.Ops)
			u.diag.frameDone(u, build, time.Since(t0), benching)
			if u.leavesGarbage(u.chart.VisibleBars()) {
				go debug.FreeOSMemory()
			}
		}
	}
}

// leavesGarbage is whether a frame with n bars in view leaves much more garbage than the others, so that
// it is worth giving the memory back at once. That is the first frame of a load or a chart type, after which
// what it was made from is garbage, and one with a lot more bars than there were before. Gio's buffer for
// the vertices grows by a quarter at a time and all its smaller versions are garbage, together several times
// as large as it is. Other frames allocate only about 60 KB, so it would be 1 to 4 seconds until Go collects
// that by itself.
func (u *ui) leavesGarbage(n int) bool {
	if n <= u.freed*5/4 {
		return false
	}
	u.freed = n
	return true
}

// applyLoad shows the latest load's result once it arrives.
func (u *ui) applyLoad() {
	r, ok := u.loads.Take()
	if !ok {
		return
	}
	if r.err != nil {
		u.errMsg, u.status = r.err.Error(), ""
		u.diag.loadFailed(r.err)
		return
	}
	d := r.val
	u.errMsg = ""
	u.shown = r.label
	u.chart.SetSeries(d)
	u.setLines() // now and not with the bars, as the type can have changed since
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
	u.devKeys(gtx)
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
			u.diag.hover(u, gtx)
			d := u.chart.Layout(gtx)
			if msg := u.errMsg; msg != "" || u.chart.Data() == nil {
				if msg == "" {
					msg = "Loading…"
				}
				u.label(gtx, msg, 13, u.theme.Muted, font.Normal, image.Pt(gtx.Dp(16), gtx.Dp(16)))
			}
			if u.specimen {
				u.drawSpecimen(gtx)
			}
			return d
		}),
	)
}

// devKeys applies the keys that stand in for menus: T, Shift+T and K. The filters don't match with any
// other modifier held.
func (u *ui) devKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: "T", Optional: key.ModShift}, key.Filter{Name: "K"})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == "K" {
			u.toggleTheme()
			continue
		}
		n, step := len(chart.Types), 1
		if e.Modifiers.Contain(key.ModShift) {
			step = n - 1
		}
		u.setType(chart.Types[(slices.Index(chart.Types[:], u.chart.Type())+step)%n])
	}
}

func (u *ui) toolbar(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(44)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, u.theme.Bg, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, u.theme.Tokens.Border, clip.Rect{Min: image.Pt(0, h-max(1, gtx.Dp(1))), Max: size}.Op())
	x := gtx.Dp(10)
	logo(gtx, image.Pt(x, (h-gtx.Dp(22))/2), gtx.Dp(22))
	x += gtx.Dp(22) + gtx.Dp(10)
	tick := u.symbol
	if k := strings.IndexByte(tick, ':'); k >= 0 {
		tick = tick[k+1:]
	}
	x += u.label(gtx, tick, 13, u.theme.Text, font.SemiBold, image.Pt(x, (h-gtx.Dp(18))/2)).X + gtx.Dp(12)
	if len(u.tfButtons) > 0 {
		paint.FillShape(gtx.Ops, u.theme.Tokens.Border, clip.Rect{Min: image.Pt(x, gtx.Dp(10)), Max: image.Pt(x+max(1, gtx.Dp(1)), h-gtx.Dp(10))}.Op())
	}
	x += gtx.Dp(6)
	for i := range u.tfButtons {
		b := &u.tfButtons[i]
		active := loadLabel(b.tf, b.limit) == u.shown
		t := op.Offset(image.Pt(x, (h-gtx.Dp(32))/2)).Push(gtx.Ops)
		dims := b.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			col := u.theme.Text
			if active {
				col = u.theme.Accent
			}
			m := op.Record(gtx.Ops)
			sz := u.label(gtx, b.label, 13, col, font.Normal, image.Pt(gtx.Dp(9), 0))
			call := m.Stop()
			bsz := image.Pt(sz.X+gtx.Dp(18), gtx.Dp(32))
			if b.click.Hovered() || active {
				rr := gtx.Dp(4)
				paint.FillShape(gtx.Ops, u.theme.Tokens.Hover, clip.RRect{Rect: image.Rectangle{Max: bsz}, NW: rr, NE: rr, SW: rr, SE: rr}.Op(gtx.Ops))
			}
			t := op.Offset(image.Pt(0, (bsz.Y-sz.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			t.Pop()
			return layout.Dimensions{Size: bsz}
		})
		t.Pop()
		x += dims.Size.X + gtx.Dp(2)
	}
	status := ""
	if u.status != "" {
		status = u.chart.Type().Name() + " · " + u.status
	}
	if p := u.loads.Pending(); p != "" {
		status = "Loading " + p + "…"
	}
	if status != "" {
		m := op.Record(gtx.Ops)
		sz := u.label(gtx, status, 12, u.theme.Muted, u.theme.SmallWeight, image.Point{})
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

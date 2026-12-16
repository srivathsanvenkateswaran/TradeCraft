// Command tradecraft-desktop is TradeCraft as a native desktop app. It is drawn with Gio and loads bars
// in-process through internal/providers. No browser, no JavaScript.
//
//	go run ./cmd/tradecraft-desktop                         # the app, on the data folder paths.Resolve finds
//	go run ./cmd/tradecraft-desktop -home /tmp/tc -port 0   # on another folder
//	go run ./cmd/tradecraft-desktop -version                # print the version and exit, opening nothing
//
// The app is its data folder's only writer, and it serves the browser UI on the folder from the same process
// (http://localhost:3777 or the next free port). Launched again on the folder, it brings the first window
// forward and exits. run.go has the start and the stop.
//
// 1a's flags open 1a's bare window instead: one chart with a row of timeframe buttons, for measurements.
//
//	go run ./cmd/tradecraft-desktop -bare                   # BINANCE:BTCUSDT, 1W
//	go run ./cmd/tradecraft-desktop -tf 1h -limit 50000     # stress test
//	go run ./cmd/tradecraft-desktop -bench 10s              # scripted pan/zoom, prints frame stats
//	go run ./cmd/tradecraft-desktop -type renko -theme light -scale log \
//	    -fixture internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz  # generated bars from a file, shown as DEMO, without the network
//
// The fixture file holds generated bars, not recorded ones; the window shows them as DEMO.
//
// In the bare window T shows the next chart type, Shift+T the previous one, and K switches between the
// themes. Its measurement and screenshot hooks are in diag.go, behind their own flags. perf.sh runs them.
//
// -shell opens the app's whole window on the fixture instead, for measurements: no server, no lock, its state
// in a temp folder that it removes when it stops (measured.go). -idle and -timing also measure the app itself,
// beside -home or -port.
//
//	go run ./cmd/tradecraft-desktop -shell -fixture internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz \
//	    -indicators ema:21,rsi,macd -bench 15s -bench-bars 1280
//	go run ./cmd/tradecraft-desktop -home /tmp/tc -port 0 -idle 10s
//
// -gallery opens the widget kit's gallery and no chart, and goes with -theme only.
//
//	go run ./cmd/tradecraft-desktop -gallery -theme light
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strings"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/version"
)

func main() {
	var help bytes.Buffer
	o, err := parseFlags(os.Args[1:], &help)
	if printsAndExits(o, err) {
		attachConsole() // before anything is printed
	}
	if errors.Is(err, flag.ErrHelp) {
		os.Stderr.Write(help.Bytes())
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\nRun it with -h for the flags.\n", err)
		os.Exit(2)
	}
	if printVersion(o, os.Stdout) {
		return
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
	if o.shell {
		runMeasured(o)
	}
	if o.bare {
		runBare(o)
	}
	if err := runShell(o); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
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

	bare bool   // 1a's window: -bare, or any of 1a's flags
	home string // -home: the folder that holds data/, "" for paths.Resolve's rules
	port int    // -port: the first port the server tries, 0 for any

	version bool // -version: print the version and exit, before any window, lock or server

	shell      bool                // -shell: the app's window on the fixture, for measurements (measured.go)
	indicators []measuredIndicator // -indicators: on the measured shell's chart
	drawings   int                 // -drawings: generated drawings on the measured shell's chart
	grid       string              // -grid: the measured shell's grid of charts, TradingView's id
	replay     float64             // -replay: the measured shell plays a replay of all its charts at this speed
	syncClick  bool                // -sync-click: the measured grid has time sync, and the window clicks a chart in every other frame
	syncHover  bool                // -sync-hover: with -sync-click, the pointer moves and nothing clicks
	tabs       int                 // -tabs: the measured window has this many tabs of four charts each
}

// printsAndExits is whether the command line only has the program print something and end: -version, -h or
// a mistake in it. Only then does the exe on Windows take over the terminal it was started from, so that
// closing that terminal or a Ctrl+C in it doesn't end an app that was started with other flags.
func printsAndExits(o *options, err error) bool {
	return err != nil || o.version
}

// parseFlags reads the command line without the program's name. With -h it prints the flags to help and
// returns flag.ErrHelp.
func parseFlags(args []string, help io.Writer) (*options, error) {
	o := &options{theme: theme.Dark, smallWeight: font.Normal}
	fs := flag.NewFlagSet("tradecraft-desktop", flag.ContinueOnError)
	// The flag package prints all flags after an error, which is then out of sight. main prints it.
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.symbol, "symbol", "BINANCE:BTCUSDT", "`symbol` to chart")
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
	fs.BoolVar(&o.bare, "bare", false, "open 1a's bare window, as any of the flags above does")
	fs.StringVar(&o.home, "home", "", "the `folder` that holds data/ and custom/ (default: found as paths.Resolve says)")
	fs.IntVar(&o.port, "port", 3777, "the first `port` the server tries; 0 for any free one")
	fs.BoolVar(&o.shell, "shell", false, "with -fixture: open the app's window instead of the bare one, on the fixture's bars, with no server, no lock and its state in a temp folder, for measurements")
	fs.BoolVar(&o.version, "version", false, "print the version and exit")
	fs.IntVar(&o.drawings, "drawings", 0, "with -shell: put this many generated drawings on the chart, all 17 tools in turn")
	fs.StringVar(&o.grid, "grid", "", "with -shell: show a grid of charts, TradingView's `id` (16c4 is four by four), each on its own 3,000 bars of the fixture")
	fs.Float64Var(&o.replay, "replay", 0, "with -shell: play a replay of all the charts at this `speed` in steps a second (10 is TradingView's fastest), from 20,000 bars before the fixture's end; from the first step shown, time the frames for 10s, print them and the steps shown and exit")
	fs.BoolVar(&o.syncClick, "sync-click", false, "with -shell and -grid: give the grid time sync, its charts the same stretch of time, and click its last chart in every other frame once they show; time the frames for 10s, print them and exit")
	fs.BoolVar(&o.syncHover, "sync-hover", false, "with -sync-click: move the pointer between the same two places and click nothing, so that only the synced crosshair changes")
	fs.IntVar(&o.tabs, "tabs", 0, "with -shell: open this many tabs of four charts each, show each until its charts show and go back to the first, then print \"BENCH tabs ready\"; for the footprint of hidden tabs")
	fs.Func("indicators", "with -shell: the indicators on the chart, as `id[:length],...` (e.g. ema:21,rsi,macd)", func(s string) (err error) {
		o.indicators, err = parseIndicators(s)
		return err
	})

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
	if o.version {
		// The version is all it says, whatever else the command line holds.
		return &options{version: true}, nil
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
		return o, nil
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
	if set["home"] && o.home == "" {
		return nil, errors.New("-home needs the path of a folder")
	}
	if o.port < 0 || o.port > 65535 {
		return nil, fmt.Errorf("-port %d isn't a port", o.port)
	}
	if o.drawings < 0 {
		return nil, fmt.Errorf("-drawings %d isn't a number of drawings", o.drawings)
	}
	if set["grid"] {
		if g, known := layouts.Of(o.grid); !known || g.ID != o.grid {
			return nil, fmt.Errorf("-grid %q isn't one of TradingView's grids", o.grid)
		}
	}
	if set["replay"] && o.replay <= 0 {
		return nil, fmt.Errorf("-replay %v isn't a speed", o.replay)
	}
	if o.replay > 0 {
		o.diag.timing = true // perf.sh waits for the first chart frame's line
	}
	if set["replay"] && (set["bench"] || set["idle"]) {
		return nil, errors.New("-replay measures the replay itself: it doesn't go with -bench or -idle")
	}
	if set["sync-click"] && (!set["grid"] || set["bench"] || set["idle"] || set["replay"]) {
		return nil, errors.New("-sync-click measures the clicks of a -grid itself: it needs -grid and doesn't go with -bench, -idle or -replay")
	}
	if set["sync-hover"] && !set["sync-click"] {
		return nil, errors.New("-sync-hover changes -sync-click's run, and goes with it only")
	}
	if set["tabs"] && (o.tabs < 1 || set["grid"] || set["bench"] || set["idle"] || set["replay"] || set["sync-click"]) {
		return nil, errors.New("-tabs takes a number of tabs of four charts, and doesn't go with -grid, -bench, -idle, -replay or -sync-click")
	}
	if o.syncClick || o.tabs > 0 {
		o.diag.timing = true // perf.sh waits for the first chart frame's line
	}
	if o.shell {
		return o, checkShell(set)
	}
	if set["sync-click"] || set["tabs"] {
		return nil, errors.New("-sync-click and -tabs only work with -shell")
	}
	if set["replay"] {
		return nil, errors.New("-replay only works with -shell")
	}
	if set["indicators"] {
		return nil, errors.New("-indicators only works with -shell")
	}
	if set["drawings"] {
		return nil, errors.New("-drawings only works with -shell")
	}
	if set["grid"] {
		return nil, errors.New("-grid only works with -shell")
	}
	// Every flag but the app's own is 1a's and opens the bare window, except the measurements of idle time
	// and of the start, which beside the app's own flags measure the app.
	var bare, own, either []string
	fs.Visit(func(f *flag.Flag) {
		switch name := "-" + f.Name; {
		case f.Name == "home" || f.Name == "port":
			own = append(own, name)
		case appMeasures[f.Name]:
			either = append(either, name)
		default:
			bare = append(bare, name)
		}
	})
	if len(own) == 0 {
		bare = append(bare, either...)
	}
	o.bare = len(bare) > 0
	if o.bare && len(own) > 0 {
		return nil, fmt.Errorf("%s opens 1a's bare window, which doesn't take %s", strings.Join(bare, " "), strings.Join(own, " "))
	}
	return o, nil
}

// appMeasures is the measurement flags that go with the app's window as well as with 1a's.
var appMeasures = map[string]bool{"idle": true, "timing": true, "launch-ns": true}

// shellTakes is the flags that go with -shell besides 1a's measurement flags: the shell has no place for
// the others, and it has no data folder or server for -home and -port.
var shellTakes = map[string]bool{"shell": true, "fixture": true, "indicators": true, "drawings": true, "grid": true, "replay": true, "sync-click": true, "sync-hover": true, "tabs": true, "type": true, "theme": true, "volume": true}

// checkShell is whether the flags in set go with -shell, which the window then opens.
func checkShell(set map[string]bool) error {
	if !set["fixture"] {
		return errors.New("-shell needs -fixture: it measures the shell on the fixture's bars")
	}
	var others []string
	for name := range set {
		if !shellTakes[name] && !shellMeasures[name] {
			others = append(others, name)
		}
	}
	if slices.Sort(others); len(others) > 0 {
		return fmt.Errorf("-%s doesn't go with -shell", others[0])
	}
	return nil
}

// printVersion prints the version to w when -version asks for it, and reports whether it did: main then
// stops before any window, lock or server. The release calls the desktop app "tradecraft".
func printVersion(o *options, w io.Writer) bool {
	if o.version {
		fmt.Fprintln(w, version.Line("tradecraft"))
	}
	return o.version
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

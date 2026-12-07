// Command tradecraft-desktop is TradeCraft as a native desktop app. It is drawn with Gio and loads bars
// in-process through internal/providers. No browser, no JavaScript.
//
//	go run ./cmd/tradecraft-desktop                         # the app, on the data folder paths.Resolve finds
//	go run ./cmd/tradecraft-desktop -home /tmp/tc -port 0   # on another folder
//
// 1a's flags open 1a's bare window instead: one chart with a row of timeframe buttons, for measurements.
//
//	go run ./cmd/tradecraft-desktop -bare                   # BINANCE:BTCUSDT, 1W
//	go run ./cmd/tradecraft-desktop -tf 1h -limit 50000     # stress test
//	go run ./cmd/tradecraft-desktop -bench 10s              # scripted pan/zoom, prints frame stats
//	go run ./cmd/tradecraft-desktop -type renko -theme light -scale log \
//	    -fixture internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz  # from a file, without the network
//
// In the bare window T shows the next chart type, Shift+T the previous one, and K switches between the
// themes. Its measurement and screenshot hooks are in diag.go, behind their own flags. perf.sh runs them.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"log"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/paths"
	"tradecraft/internal/state"
)

func main() {
	o, err := parseFlags(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\nRun it with -h for the flags.\n", err)
		os.Exit(2)
	}
	if o.bare {
		runBare(o)
	}
	if err := runShell(o); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runShell opens the app's window on the data folder. It returns only an error from before the window
// opens: closing the window ends the process. Task 21 makes it the folder's only writer and runs the server
// in the same process.
func runShell(o *options) error {
	home, err := paths.Resolve(o.home, paths.OS())
	if err != nil {
		return err
	}
	if err := home.Ensure(); err != nil {
		return err
	}
	st, err := state.Open(home.DataDir)
	if err != nil {
		return err
	}
	go func() {
		w := new(app.Window)
		sh := shell.New(shell.Config{
			State: st, Data: providerData{}, Prefs: prefsFile{dir: home.DataDir},
			GOOS: runtime.GOOS, Now: time.Now, Wake: w.Invalidate,
		})
		w.Option(windowOptions(sh)...)
		err := runWindow(w, sh)
		sh.Close()
		if cerr := st.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main() // doesn't return: the window's goroutine ends the process
	return nil
}

// windowOptions are the window's title, size and mode, as the shell's preferences remember them.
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

// runWindow is the window's event loop. Pinches go to the shell from the hook's own thread.
func runWindow(w *app.Window, sh *shell.Shell) error {
	var ops op.Ops
	var view uintptr
	mode := app.Windowed
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			pinch.Watch(view, nil)
			return e.Err
		case app.ViewEvent:
			pinch.Watch(view, nil)
			view = viewHandle(e)
			pinch.Watch(view, func(p pinch.Event) { sh.Pinch(p.Factor, p.X, p.Y) })
		case app.ConfigEvent:
			mode = e.Config.Mode
		case app.FrameEvent:
			if name, ok := modeName(mode); ok {
				sh.SetWindow(dpSize(e.Size, e.Metric.PxPerDp), name)
			}
			gtx := app.NewContext(&ops, e)
			sh.Layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

// modeName is the shell's name of a window mode. A minimized window isn't remembered.
func modeName(m app.WindowMode) (string, bool) {
	switch m {
	case app.Windowed:
		return "windowed", true
	case app.Maximized:
		return "maximized", true
	case app.Fullscreen:
		return "fullscreen", true
	}
	return "", false
}

// dpSize is a size of px in dp, rounded.
func dpSize(px image.Point, pxPerDp float32) image.Point {
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	r := func(v int) int { return int(math.Round(float64(v) / float64(pxPerDp))) }
	return image.Pt(r(px.X), r(px.Y))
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

	diag diag

	bare bool   // 1a's window: -bare, or any of 1a's flags
	home string // -home: the folder that holds data/, "" for paths.Resolve's rules
	port int    // -port: the first port the server tries, 0 for any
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
	o.diag.addFlags(fs)
	fs.BoolVar(&o.bare, "bare", false, "open 1a's bare window, as any of the flags above does")
	fs.StringVar(&o.home, "home", "", "the `folder` that holds data/ and custom/ (default: found as paths.Resolve says)")
	fs.IntVar(&o.port, "port", 3777, "the first `port` the server tries; 0 for any free one")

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
	// Every flag but the app's own is 1a's and opens the bare window.
	var bare, own []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "home" || f.Name == "port" {
			own = append(own, "-"+f.Name)
		} else {
			bare = append(bare, "-"+f.Name)
		}
	})
	o.bare = len(bare) > 0
	if o.bare && len(own) > 0 {
		return nil, fmt.Errorf("%s opens 1a's bare window, which doesn't take %s", strings.Join(bare, " "), strings.Join(own, " "))
	}
	return o, nil
}

// oneOf is the value whose name is s.
func oneOf[T any](s string, names []string, values []T) (T, error) {
	if i := slices.Index(names, s); i >= 0 {
		return values[i], nil
	}
	var none T
	return none, fmt.Errorf("want one of %s", strings.Join(names, ", "))
}

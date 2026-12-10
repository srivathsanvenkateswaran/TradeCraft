package main

import (
	"errors"
	"fmt"
	"image"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/desktop/quit"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/single"
	"tradecraft/internal/desktop/visible"
	"tradecraft/internal/instance"
	"tradecraft/internal/paths"
	"tradecraft/internal/server"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
	"tradecraft/internal/webapp"
	"tradecraft/web"
)

// host is where the app's server listens: this machine only.
const host = "127.0.0.1"

// listen and lockFolder are server.Listen and single.Start. Tests replace them to see that the measured
// shell does neither.
var (
	listen     = server.Listen
	lockFolder = single.Start
)

// runShell opens the app's window on the data folder, as the folder's only writer, with the server in the
// same process. A second launch on the folder brings the first one's window forward and returns nil; a launch
// on a folder that a headless server writes shows a window that says so. Otherwise it returns only an error
// from before the window opens: the window's goroutine ends the process.
func runShell(o *options) error {
	env := paths.OS()
	env.RootFlag = "-home"
	home, err := paths.Resolve(o.home, env)
	if err != nil {
		return err
	}
	if err := home.Ensure(); err != nil {
		return err
	}
	w := new(app.Window)
	d, err := launch(home, o.port, providerData{}, w.Invalidate)
	var held *instance.Held
	switch {
	case errors.Is(err, single.ErrRaised):
		return nil
	case errors.As(err, &held):
		runRunning(held, errors.Is(err, single.ErrHeadless)) // doesn't return
	case err != nil:
		if home.DataDirFromEnv {
			err = fmt.Errorf("%w (QT_DATA_DIR is set to this folder)", err)
		}
		return err
	}

	// ⌘Q, the Dock's Quit, a logout, Ctrl+C and POST /api/shutdown all end the window loop, so that the
	// app stops in the same order as when the window is closed. A second Ctrl+C ends a stop that hangs.
	quit.Hook(d.askToQuit)
	// The menu bar's Quit is AppKit's terminate:, which the hook above holds until the app has stopped.
	installMenu(d.shell)
	// -idle and -timing: an idle measurement stops the app as a quit does.
	d.diag = o.diag.start()
	d.diag.attach(w.Invalidate, d.askToQuit)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		signal.Stop(sig)
		d.askToQuit()
	}()

	collectSooner()
	go func() {
		defer d.closeOnPanic()
		w.Option(windowOptions(d.shell)...)
		err := runWindow(w, d)
		if cerr := d.close(); err == nil {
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

// desktop is what runs besides the window: the right to write the data folder, the state, the server and the
// shell.
type desktop struct {
	writer *instance.Writer
	srv    *server.Server
	hs     *http.Server
	shell  *shell.Shell
	follow *follower     // the system's appearance, while the theme is "System" (follow.go)
	diag   *diag         // nil unless -idle or -timing is set
	info   instance.Info // what the server announced
	// shown is shell once it is made: the server may call CustomChanged before, from a request.
	shown atomic.Pointer[shell.Shell]

	raise raiser
	quit  atomic.Bool
	wake  func()
	// view is the window's native view (viewHandle), 0 before it has one: visible.Visible asks about it on
	// the quotes' goroutine.
	view atomic.Uintptr

	watchdog sync.Once
	stopOnce sync.Once
	stopErr  error
	stopped  chan struct{}  // closed when close has stopped everything, or panicked
	exit     func(code int) // os.Exit; tests replace it
}

// stopLimit is how long the app may take to stop once it was asked to quit or its window has gone, before
// the watchdog ends the process. Server.Stop gives requests and the alert checker two seconds, and saving the
// state takes far less; a stop that takes longer hangs.
var stopLimit = 10 * time.Second

// rewake is how often a request that the window loop hasn't read yet wakes the window again.
const rewake = 100 * time.Millisecond

// launch makes this process the writer of home's data folder and starts everything but the window on it.
// When another process writes the folder, the error is single.Start's: single.ErrRaised when its window
// came forward, an *instance.Held when it has none. Nothing in the folder is read or written before this
// process holds its lock. wake is the window's Invalidate.
func launch(home paths.Home, port int, data shell.Data, wake func()) (*desktop, error) {
	writer, err := lockFolder(home.DataDir)
	if err != nil {
		return nil, err
	}
	return open(home, writer, port, data, wake)
}

// open starts the state, the server and the shell on a folder that writer holds. On an error the folder is
// free again.
func open(home paths.Home, writer *instance.Writer, port int, data shell.Data, wake func()) (*desktop, error) {
	store.DataDir = home.DataDir
	st, err := state.Open(home.DataDir)
	if err != nil {
		writer.Release()
		return nil, err
	}
	// Before the server's alert checker and the shell's first load reach out.
	badProxy := applySavedProxy(home.DataDir)
	ln, p, err := listen(host, port, 20)
	if err != nil {
		st.Close()
		writer.Release()
		return nil, err
	}
	d := &desktop{writer: writer, wake: wake, stopped: make(chan struct{}), exit: os.Exit}
	d.raise.wake, d.raise.quitting = wake, d.quitting
	// New starts the alert checker: alerts are evaluated by this process, the folder's writer, and no other.
	d.srv = server.New(server.Config{
		Host: host, Web: web.Files, App: webapp.Files(), CustomDir: home.CustomDir, Root: home.Root, State: st, Raise: d.raise.Raise,
		CustomChanged: d.customChanged,
	})
	d.srv.Shutdown = d.askToQuit
	d.hs = &http.Server{Handler: d.srv, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := d.hs.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("the server for the browser stopped: %v", err)
		}
	}()
	// For the others that find the lock held: a second launch asks this URL to raise the window, and
	// tradecraft-cli sends its alert changes here.
	d.info = instance.Info{Port: p, URL: server.LocalURL(host, p), DataDir: home.DataDir,
		Version: version.Short(), Started: time.Now().UTC().Format(time.RFC3339)}
	if err := writer.Announce(d.info); err != nil {
		log.Printf("couldn't write %s: %v", instance.File, err)
	}
	d.shell = shell.New(shell.Config{
		State: st, Data: data, Prefs: prefsFile{dir: home.DataDir},
		GOOS: runtime.GOOS, Now: time.Now, Wake: wake, OpenURL: server.OpenBrowser,
		Visible: func() bool { return visible.Visible(d.view.Load()) },
		DataDir: home.DataDir,
		Desktop: d.hooks(),
	})
	if badProxy != nil {
		d.shell.Toast("The proxy in "+prefsName+" isn't used: "+badProxy.Error(), kit.Failure, 0)
	}
	d.follow = &follower{sh: d.shell}
	if d.shell.DesktopPrefs().Theme == themeSystem {
		d.follow.startNow()
	}
	d.shown.Store(d.shell)
	return d, nil
}

// customChanged is the server's CustomChanged: a custom indicator saved or deleted from the browser version
// or the CLI is in the window's list at its next run. Before the shell is made there is nothing to tell: it
// asks for the list when it first needs it.
func (d *desktop) customChanged() {
	if sh := d.shown.Load(); sh != nil {
		sh.IndicatorsChanged()
	}
}

// closeOnPanic is deferred by the window's goroutine: a panic in a frame still stops the app in order, so
// that the last changes are saved and the folder is free for the next launch. The panic goes on after that,
// with its stack logged first, since the one it ends with is this function's.
func (d *desktop) closeOnPanic() {
	p := recover()
	if p == nil {
		return
	}
	log.Printf("panic: %v\n%s", p, debug.Stack())
	d.close()
	panic(p)
}

// askToQuit asks the window loop to end. It may be called on any goroutine and doesn't block. From here the
// app has stopLimit to stop.
func (d *desktop) askToQuit() {
	d.startWatchdog()
	d.quit.Store(true)
	d.wake()
}

// startWatchdog ends the process if close hasn't finished within stopLimit. Only the first call counts.
func (d *desktop) startWatchdog() {
	d.watchdog.Do(func() {
		within := stopLimit
		go func() {
			limit := time.After(within)
			tick := time.NewTicker(rewake)
			defer tick.Stop()
			for {
				select {
				case <-d.stopped:
					return
				case <-tick.C:
					if d.quitting() {
						d.wake() // until the loop has seen it: see runWindow
					}
				case <-limit:
					log.Printf("TradeCraft didn't stop within %v and ends now; its last changes may not be saved", within)
					d.exit(1)
					return
				}
			}
		}()
	})
}

// quitting is whether askToQuit was called.
func (d *desktop) quitting() bool { return d.quit.Load() }

// close stops the app: first the shell, the last thing besides the server that changes the state, then the
// server, which saves the state and frees the folder (Server.Stop's order).
//
// Only the first call stops anything; a later one returns the first one's error. A call while the first is
// still under way returns once that one is done. A panic in the first one goes on, and later calls return
// at once.
func (d *desktop) close() error {
	// However the app stops (a quit, the window closed, a signal), a raise from now on is answered 409.
	d.quit.Store(true)
	d.startWatchdog()
	d.stopOnce.Do(func() {
		defer close(d.stopped)
		d.follow.close() // before the shell: the watch's goroutine calls it
		d.shell.Close()
		d.stopErr = d.srv.Stop(d.hs, d.writer)
	})
	return d.stopErr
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

// runWindow is the window's event loop. It returns when the window is closed or when askToQuit was called.
// Pinches go to the shell from the hook's own thread.
//
// The requests of the server and of the quit hook are looked at after every event, not only after a frame: a
// minimized window draws none. In Gio v0.10.3 Window.Invalidate delivers an event of its own, also to a
// minimized window, unless it thinks one is on its way. A wake that comes just as the loop has read the last
// event can be dropped that way, so a request wakes the window again every rewake until the loop has read it.
func runWindow(w *app.Window, d *desktop) error {
	var ops op.Ops
	var view uintptr
	var left garbage
	mode := app.Windowed
	defer func() { pinch.Watch(view, nil) }()
	for {
		e := w.Event()
		switch e := e.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ViewEvent:
			pinch.Watch(view, nil)
			view = viewHandle(e)
			pinch.Watch(view, func(p pinch.Event) { d.shell.Pinch(p.Factor, p.X, p.Y) })
			visible.Watch(view)
			d.view.Store(view)
		case app.ConfigEvent:
			mode = e.Config.Mode
			if !e.Config.Focused {
				// The release of a key that is down now goes to another window.
				d.shell.Blur()
			}
		case app.FrameEvent:
			t0 := time.Now()
			if name, ok := modeName(mode); ok {
				d.shell.SetWindow(dpSize(e.Size, e.Metric.PxPerDp), name)
			}
			gtx := app.NewContext(&ops, e)
			d.shell.Layout(gtx)
			build := time.Since(t0)
			e.Frame(gtx.Ops)
			d.diag.frameDone(d.shell, build, time.Since(t0), false)
			left.giveBack(d.shell)
		}
		if d.quitting() {
			return nil
		}
		if d.raise.Pending() {
			// Gio runs an action on the main thread and waits for it. Outside a frame, view or stage event
			// that may deadlock with this goroutine, so it is asked from another one. On Wayland it does
			// nothing.
			go w.Perform(system.ActionRaise)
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

package main

import (
	"context"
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
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"

	"tradecraft/internal/alerts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/pinch"
	"tradecraft/internal/desktop/quit"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/single"
	"tradecraft/internal/desktop/visible"
	"tradecraft/internal/hub"
	"tradecraft/internal/instance"
	"tradecraft/internal/market"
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

// liveOptions is what the hub of the live streams asks the world outside with: nil dials real sockets and
// asks the providers. Tests give fakes.
var liveOptions *hub.Options

// marketSource is every panel's data, the shells' details among them: nil is the server's own
// marketinfo.Local, which asks the providers. Tests give a fake.
var marketSource market.Source

// runShell opens the app's window on the data folder, as the folder's only writer, with the server in the
// same process. A second launch on the folder brings the first one's window forward and returns nil; a launch
// on a folder that a headless server writes shows a window that says so. Otherwise it returns only an error
// from before the window opens: the window's goroutine ends the process.
//
// The first run of an installed copy, whose folder has no state.json yet, shows the first run's screen
// (firstrun.go) between taking the folder's lock and opening the state: an import after state.Open would be
// written over by the state's next save. No window draws before app.Main, so that run starts app.Main first
// and opens the app from the screen's goroutine.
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
	nativewin.Displays() // the first read, on the main thread (nativewin_darwin.go)
	setAppID()           // Windows: the AUMID, before the first window (appid_windows.go)
	var cur atomic.Pointer[desktop]
	if wantFirstRun(home) {
		writer, err := lockFolder(home.DataDir)
		if err != nil {
			return launchFailed(err, home)
		}
		hookProcess(&cur, o)
		go func() {
			if !runFirstRun(home, writer) {
				writer.Release()
				os.Exit(0) // closed without an answer: nothing was written
			}
			d, err := open(home, writer, o.port, &providerData{}, gioMaker{})
			if err != nil {
				log.Fatal(err)
			}
			cur.Store(d)
			startDesktop(d, o)
		}()
		app.Main() // doesn't return
		return nil
	}
	d, err := launchWith(home, o.port, &providerData{}, gioMaker{})
	if err != nil {
		return launchFailed(err, home)
	}
	cur.Store(d)
	hookProcess(&cur, o)
	startDesktop(d, o)
	app.Main() // doesn't return: the goroutine startDesktop starts ends the process
	return nil
}

// launchFailed is what runShell does with launch's error: nothing for a window that came forward, the
// "already running" window for a folder another process writes, else the error.
func launchFailed(err error, home paths.Home) error {
	var held *instance.Held
	switch {
	case errors.Is(err, single.ErrRaised):
		return nil
	case errors.As(err, &held):
		runRunning(held, errors.Is(err, single.ErrHeadless)) // doesn't return
	}
	if home.DataDirFromEnv {
		err = fmt.Errorf("%w (QT_DATA_DIR is set to this folder)", err)
	}
	return err
}

// hookProcess gives AppKit what must be in place before app.Main: the quit's hook, the Dock's reopen and the
// menu bar. Each goes to the desktop in cur, which is nil while the first run's screen shows: a quit then ends
// the process once an import under way has ended, and the menu bar does nothing.
func hookProcess(cur *atomic.Pointer[desktop], o *options) {
	// ⌘Q, the Dock's Quit, a logout, Ctrl+C and POST /api/shutdown all end the window loop, so that the
	// app stops in the same order as when the window is closed. A second Ctrl+C ends a stop that hangs.
	quit.Hook(func() {
		if d := cur.Load(); d != nil {
			d.quitByUser()
			return
		}
		go exitAfterImport(0) // the hook mustn't block the main thread
	})
	// A click on the Dock's icon while no window is open opens the last one again, as TradingView Desktop does.
	if !nativewin.OnReopen(func() {
		if d := cur.Load(); d != nil {
			d.reopenWindow()
		}
	}) && runtime.GOOS == "darwin" {
		log.Print("a click on the Dock's icon won't open a window while none is open: Gio's application delegate didn't take the reopen handler")
	}
	// The menu bar's Quit is AppKit's terminate:, which the hook above holds until the app has stopped.
	installMenu(cur)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		signal.Stop(sig)
		if d := cur.Load(); d != nil {
			d.askToQuit()
			return
		}
		exitAfterImport(1)
	}()
}

// startDesktop starts what runs once the app is open: the session's end on Windows, the measurements, the
// windows' loops, the update check, and the goroutine that ends the process after a quit.
func startDesktop(d *desktop, o *options) {
	// On Windows a logout, a shutdown and an installer that replaces the running copy ask nothing: the app
	// stops, unsaved layouts stay as drafts, and the state is saved before Windows gets its answer.
	if err := quit.OnSessionEnd(d.askToQuit, d.stopped); err != nil {
		log.Printf("a logout or an update may end TradeCraft before its last changes are saved: %v", err)
	}
	// -idle and -timing: an idle measurement stops the app as a quit does.
	d.diag = o.diag.start()
	d.diag.attach(d.wake, d.askToQuit)
	collectSooner()
	d.startLoops()
	d.startUpdates(appUpdates())
	go func() {
		// A quit ends every window's loop; then the app stops in order and the process ends. Closing the
		// last window asks for the quit itself, except on a Mac.
		<-d.quitAsked
		d.loops.Wait()
		if d.panicked.Load() {
			select {} // the window that panicked stops the app and ends the process with its panic
		}
		if err := d.close(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
}

// desktop is what runs besides the windows: the right to write the data folder, the state, the server, the
// preferences, and the windows with their tabs' shells (windows.go).
type desktop struct {
	writer *instance.Writer
	srv    *server.Server
	hs     *http.Server
	state  *state.Store
	proxy  *desktopProxy // the proxy and its password (proxysecret.go)
	data   shell.Data
	home   paths.Home
	prefs  *shell.SharedPrefs // desktop.json, for every shell and for the windows
	// sink is what the process notifies through, and stopNotify ends its telling of alert fires and paper
	// executions (notify_events.go). filesOf is the shells' Files (files.go).
	sink       notifierSink
	stopNotify func()
	filesOnce  sync.Once
	filesOf    *deskFiles
	link       *shell.Link // what carries sync between the tabs (H6)
	maker      windowMaker
	goos       string        // runtime.GOOS; tests set another
	follow     *follower     // the system's appearance, while the theme is "System" (follow.go)
	diag       *diag         // nil unless -idle or -timing is set
	info       instance.Info // what the server announced

	// saveMu is held while the windows are read and written to the preferences (saveWindows), taken before mu.
	saveMu sync.Mutex
	// mu guards the windows, each window's tabs for readers on other goroutines, the focused window, the
	// first shell, the theme shown and customGen.
	mu      sync.Mutex
	wins    []*deskWindow
	focus   *deskWindow
	started bool // the windows' loops run (startLoops)
	// shell is the first tab's shell: what a launch with one window and one tab shows.
	shell      *shell.Shell
	themeShown string
	customGen  uint64 // counts customChanged, for a shell that was being made meanwhile (deskWindow.shell)
	loops      sync.WaitGroup
	closed     []closedTab // the tabs closed in this run, the last one last (tabactions.go)
	// moving is the tabs on their way from one window to another: in neither's list, their shells still to
	// be closed if the app quits meanwhile.
	moving   map[*deskTab]struct{}
	reopenMu sync.Mutex // one reopenWindow at a time
	// quitAsking is whether a quit waits for the answer to its question (closequestion.go), and quitWin the
	// window that asks, under mu.
	quitAsking atomic.Bool
	quitWin    *deskWindow
	// order is the windows from the one that had the keyboard last to the one that had it longest ago: the
	// nearest the desktop knows to which window is in front (under mu).
	order    []*deskWindow
	panicked atomic.Bool // a window's goroutine panicked: it stops the app
	// stateGen counts the state's changes, for what is read from it when it changed: the tabs' titles.
	stateGen  atomic.Uint64
	stopState func()
	// updates is the update check's loop (updates.go), under mu; nil when it doesn't run.
	updates *deskUpdates
	// tabQuote is the tabs' prices by symbol, as the last quote request brought them (tabquotes.go); the map is
	// never changed once it is stored. quotesStop ends the request loop, which quotesDone says has ended.
	tabQuote    atomic.Pointer[map[string]shell.TabTitle]
	quoteBusy   atomic.Bool             // a request for the tabs' prices is under way (tabquotes.go)
	quoteGap    time.Duration           // the least time between two of them, tabQuoteGap when 0
	visibleView func(view uintptr) bool // visible.Visible, replaced in tests
	quotePoke   chan struct{}
	quotesStop  context.CancelFunc
	quotesDone  chan struct{}

	raise     raiser
	quit      atomic.Bool
	quitOnce  sync.Once
	quitAsked chan struct{} // closed by the first askToQuit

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
	return launchWith(home, port, data, wakeMaker(wake))
}

// launchWith is launch with the maker of the app's windows.
func launchWith(home paths.Home, port int, data shell.Data, maker windowMaker) (*desktop, error) {
	writer, err := lockFolder(home.DataDir)
	if err != nil {
		return nil, err
	}
	return open(home, writer, port, data, maker)
}

// wakeMaker makes windows that are nothing but a wake: what the measurements and the tests that need no
// window give launch.
type wakeMaker func()

func (m wakeMaker) New(windowOpts) windowHandle { return wakeWindow(m) }

type wakeWindow func()

func (w wakeWindow) Invalidate()                 { w() }
func (wakeWindow) Perform(system.Action)         {}
func (wakeWindow) Frame() (nativewin.Rect, bool) { return nativewin.Rect{}, false }
func (wakeWindow) SetFrame(nativewin.Rect) bool  { return false }
func (wakeWindow) SetTitle(string)               {}
func (wakeWindow) Front()                        {}
func (wakeWindow) Minimized() bool               { return false }
func (wakeWindow) Close()                        {}

// open starts the state, the server and the shell on a folder that writer holds. On an error the folder is
// free again.
func open(home paths.Home, writer *instance.Writer, port int, data shell.Data, maker windowMaker) (*desktop, error) {
	store.DataDir = home.DataDir
	st, err := state.Open(home.DataDir)
	if err != nil {
		writer.Release()
		return nil, err
	}
	// Before the server's alert checker and the shell's first load reach out.
	k := server.OpenKeys()
	px := openProxy(home.DataDir, k, nil)
	badProxy := px.start()
	ln, p, err := listen(host, port, 20)
	if err != nil {
		st.Close()
		k.Close()
		writer.Release()
		return nil, err
	}
	d := &desktop{writer: writer, state: st, proxy: px, data: data, home: home, maker: maker, goos: runtime.GOOS, moving: map[*deskTab]struct{}{}, visibleView: visible.Visible,
		quitAsked: make(chan struct{}), stopped: make(chan struct{}), exit: os.Exit}
	d.raise.wake, d.raise.quitting = d.wake, d.quitting
	// New starts the alert checker: alerts are evaluated by this process, the folder's writer, and no other.
	d.srv = server.New(server.Config{
		Host: host, Web: web.Files, App: webapp.Files(), CustomDir: home.CustomDir, Root: home.Root, State: st, Usage: server.OpenUsage(), Keys: k, Bars: server.OpenBars(writer, home.CacheDir), Raise: d.raiseOrOpen,
		CustomChanged: d.customChanged, Live: liveOptions, Market: marketOf(data),
	})
	d.srv.Shutdown = d.askToQuit
	// Alert fires and paper executions are told once by this process, with or without a window; a page on
	// this machine reads "notifies" and leaves it to it.
	d.sink = sinkFor(maker)
	d.stopNotify = notifyEvents(alerts.Default(), d.srv.Paper(), d.sink, d.alertSettings, d.tradingSettings, d.toastFocused)
	d.srv.OnHealth(func(h map[string]any) { h["notifies"] = true })
	// The charts' live bars come from the server's hub, which the pages share: before the first shell is made.
	if u, ok := data.(interface{ useHub(*hub.Hub) }); ok {
		u.useHub(d.srv.Hub())
	}
	d.hs = d.srv.HTTPServer()
	go func() {
		if err := d.hs.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("the server for the browser stopped: %v", err)
		}
	}()
	// For the others that find the lock held: a second launch asks this URL to raise the window, and
	// tradecraft-cli sends its alert changes here.
	d.info = instance.Info{Port: p, URL: server.LocalURL(host, p), DataDir: home.DataDir,
		Version: version.Short(), Started: time.Now().UTC().Format(time.RFC3339), App: d.srv.AppBuilt()}
	if err := writer.Announce(d.info); err != nil {
		log.Printf("couldn't write %s: %v", instance.File, err)
	}
	d.stopState = st.Subscribe(func(state.Change) {
		d.stateGen.Add(1)
		d.wake() // a tab's title may have changed
	})
	d.link = shell.NewLink()
	d.prefs = shell.OpenSharedPrefs(prefsFile{dir: home.DataDir})
	d.follow = &follower{sh: d}
	d.restoreWindows()
	d.startTabQuotes(tabQuoteEvery)
	switch unread, unparsed := d.prefs.Unread(); {
	case unread != nil:
		d.shell.Toast(prefsName+" can't be read, so changes to windows and settings won't be kept after you quit.", kit.Failure, 0)
	case unparsed != nil:
		d.shell.Toast(prefsName+" couldn't be read and starts empty. The old file is kept beside it as "+prefsName+".bad-…", kit.Failure, 0)
	}
	if badProxy != "" {
		d.shell.Toast(badProxy, kit.Failure, 0)
	}
	px.say = func(text string) {
		d.mu.Lock()
		shells := d.shellsLocked()
		d.mu.Unlock()
		if len(shells) > 0 {
			shells[0].Toast(text, kit.Failure, 0)
		}
	}
	px.ready(d.prefs)
	if d.shell.DesktopPrefs().Theme == themeSystem {
		d.follow.startNow()
	}
	return d, nil
}

// customChanged is the server's CustomChanged: a custom indicator saved or deleted from the browser version
// or the CLI is in the window's list at its next run. Before a shell is made there is nothing to tell: it
// asks for the list when it first needs it. One that is being made is told when it is there (deskWindow.shell).
func (d *desktop) customChanged() {
	d.mu.Lock()
	d.customGen++
	shells := d.shellsLocked()
	d.mu.Unlock()
	for _, sh := range shells {
		sh.IndicatorsChanged()
	}
}

// wake wakes every window. It may be called on any goroutine.
func (d *desktop) wake() {
	for _, w := range d.windows() {
		w.h.Invalidate()
	}
}

// raiseOrOpen is the server's Raise, for a second launch: the window that last had the keyboard comes
// forward. On a Mac that has no window left, the last one opens again.
func (d *desktop) raiseOrOpen() bool {
	if d.quitting() {
		return false
	}
	if len(d.windows()) == 0 {
		d.reopenWindow()
		return true
	}
	return d.raise.Raise()
}

// closeOnPanic is deferred by the window's goroutine: a panic in a frame still stops the app in order, so
// that the last changes are saved and the folder is free for the next launch. The panic goes on after that,
// with its stack logged first, since the one it ends with is this function's.
//
// The other windows may be in the middle of a frame, and closing their shells under them would be a second
// fault. So the quit is asked first and their loops get panicWait to end, done being this loop's own end;
// one that doesn't end in that time is closed under all the same.
func (d *desktop) closeOnPanic(done func()) {
	p := recover()
	if p == nil {
		return
	}
	log.Printf("panic: %v\n%s", p, debug.Stack())
	d.panicked.Store(true)
	done()
	d.askToQuit()
	ended := make(chan struct{})
	go func() { d.loops.Wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(panicWait):
		log.Printf("the other windows didn't stop within %v of the panic", panicWait)
	}
	d.close()
	panic(p)
}

// panicWait is how long the other windows' loops get to end after a window's goroutine panicked.
var panicWait = 2 * time.Second

// askToQuit asks the window loop to end. It may be called on any goroutine and doesn't block. From here the
// app has stopLimit to stop.
func (d *desktop) askToQuit() {
	d.startWatchdog()
	d.mu.Lock() // with startLoop: no window's loop starts once the quit is asked
	d.quit.Store(true)
	d.mu.Unlock()
	d.quitOnce.Do(func() { close(d.quitAsked) })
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

// close stops the app: first every tab's shell, each once, the last things besides the server that change
// the state, then the preferences, then the server, which saves the state and frees the folder (Server.Stop's
// order). The windows' loops have ended by then, or a panic ends the process.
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
		d.proxy.close()
		d.follow.close() // before the shells: the watch's goroutine calls them
		d.stopTabQuotes()
		d.stopState()
		d.mu.Lock()
		shells := d.shellsLocked()
		d.mu.Unlock()
		for _, sh := range shells {
			sh.Close()
		}
		d.closePages() // a page's goroutines end before the server they ask
		d.noteSeenLayout()
		d.stopUpdates() // before the preferences, which it writes
		d.prefs.Close()
		d.stopNotify() // before the server stops its engines
		d.sink.StopSound()
		d.stopErr = d.srv.Stop(d.hs, d.writer)
	})
	return d.stopErr
}

// startLoops starts the loop of every window there is, and of each made later.
func (d *desktop) startLoops() {
	d.mu.Lock()
	d.started = true
	wins := slices.Clone(d.wins)
	d.mu.Unlock()
	for _, w := range wins {
		d.startLoop(w)
	}
}

// startLoop runs a real window's loop on its own goroutine.
func (d *desktop) startLoop(w *deskWindow) {
	g, ok := w.h.(*gioWindow)
	if !ok {
		return
	}
	d.mu.Lock()
	if d.quit.Load() {
		d.mu.Unlock()
		return // the quit waits for the loops there are: none is added to them
	}
	d.loops.Add(1)
	d.mu.Unlock()
	go func() {
		done := sync.OnceFunc(d.loops.Done)
		defer done()
		defer d.closeOnPanic(done)
		if err := runWindow(g, w, d, done); err != nil {
			log.Printf("a window closed with an error: %v", err)
		}
	}()
}

// runWindow is a window's event loop. It returns when the window is closed or when askToQuit was called.
// Pinches go to the shown tab's shell from the hook's own thread.
//
// The requests of the server and of the quit hook are looked at after every event, not only after a frame: a
// minimized window draws none. In Gio v0.10.3 Window.Invalidate delivers an event of its own, also to a
// minimized window, unless it thinks one is on its way. A wake that comes just as the loop has read the last
// event can be dropped that way, so a request wakes the window again every rewake until the loop has read it.
//
// After a quit the loop is over (done is called, and nothing of the window is laid out again), but the
// window's events are still read until it is destroyed: Gio's windows share the main thread, which waits in
// each event's delivery until the window's goroutine asks for the next one. A window that stopped asking
// would keep the other windows from ever seeing the quit.
func runWindow(g *gioWindow, w *deskWindow, d *desktop, done func()) error {
	var ops op.Ops
	var view uintptr
	var left garbage
	defer func() { pinch.Watch(view, nil) }()
	for {
		e := g.w.Event()
		g.ex.ListenEvents(e)
		switch e := e.(type) {
		case app.DestroyEvent:
			g.destroyed.Store(true)
			visible.Forget(view)
			d.windowClosed(w)
			return e.Err
		case *app.ClosingEvent:
			// The red light, the task bar's Close, Alt+F4.
			if w.onClosing() {
				e.Abort()
			}
		case app.ViewEvent:
			pinch.Watch(view, nil)
			old := view
			view = viewHandle(e)
			w.view.Store(view)
			if view == 0 {
				visible.Forget(old) // a later window's view may get this one's address
				g.clearView()       // Gio has let the view go: nothing may use it from here on
			} else {
				g.setView(e)
				w.insets = nativewin.Install(e)
				pinch.Watch(view, func(p pinch.Event) {
					if sh := w.shownSh.Load(); sh != nil {
						sh.Pinch(p.Factor, p.X, p.Y-float32(w.stripPx.Load()))
					}
				})
				visible.Watch(view)
			}
		case app.ConfigEvent:
			name, _ := modeName(e.Config.Mode)
			w.config(name, e.Config.Focused)
			if v := g.native(); v != nil {
				w.insets = nativewin.Install(v) // Gio hides the traffic lights whenever it configures the window
			}
		case app.FrameEvent:
			t0 := time.Now()
			gtx := app.NewContext(&ops, e)
			w.layout(gtx)
			build := time.Since(t0)
			e.Frame(gtx.Ops)
			if sh := w.shownSh.Load(); sh != nil {
				d.diag.frameDone(sh, build, time.Since(t0), false)
				left.giveBack(sh)
			}
		}
		w.afterEvent()
		if d.quitting() {
			done()
			for {
				switch e := g.w.Event().(type) {
				case app.DestroyEvent:
					g.destroyed.Store(true)
					return nil
				case app.ViewEvent:
					if viewHandle(e) == 0 {
						visible.Forget(view)
						g.clearView()
					}
				case app.FrameEvent:
					e.Frame(&ops) // the last frame again
				}
			}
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

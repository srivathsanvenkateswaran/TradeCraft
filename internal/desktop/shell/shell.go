// Package shell is TradeCraft's window content around the chart, the same on the desktop and in a browser
// page: the header, the chart, the bottom bar under it and the side panel with its rail, laid out as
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
// The shell's methods are called on the goroutine that lays it out, except Pinch and IndicatorsChanged,
// which may be called on any. Nothing that can wait runs there. These ask for frames, each with one
// Config.Wake: a load or a reload that ended on its goroutine; the chart's live feed, once for the
// updates that came before a frame; and the chart, when a goroutine has rebuilt the display of Heikin
// Ashi, Renko, line break, range bars, Kagi or point & figure after live bars (chart.Chart.Wake). The
// shell asks for no frame of its own, but for one at the end of the second for which one of the last
// five types holds live bars, one when bars found missing may be loaded again, and one when a changed
// price in the watchlist is to be coloured. The bottom bar's clock asks for one at the next whole
// second while the chart is live, and at the next whole minute otherwise. A probe for a symbol's first
// bar (history.go) asks for one when it has its answer, once for a symbol. A page's title asks for one when
// a new price has waited for its second to end (title.go).
package shell

import (
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// loadTimeout bounds one chart load; 50 pages of 1m bars take 10 to 15 s.
const loadTimeout = 90 * time.Second

// Config is what the shell is made with. Only State and Data are needed; the rest have defaults.
type Config struct {
	State State
	Data  Data
	Prefs PrefsStore // nil keeps nothing
	// SharedPrefs is the preferences of every shell of a desktop process, used instead of Prefs when set
	// (sharedprefs.go). The page has none.
	SharedPrefs *SharedPrefs
	GOOS        string           // whose key names are printed: runtime.GOOS on the desktop, the visitor's system in a browser; runtime.GOOS when ""
	Web         bool             // in a browser page: the main menu has the classic version
	Now         func() time.Time // time.Now when nil
	Wake        func()           // the window's Invalidate, safe to call from any goroutine
	OpenURL     func(url string) // the system's browser, or a new tab; a path is the server's own page, in the same tab; nil does nothing
	// DataDir is the folder that everything is saved in, which the Settings dialog names: the desktop's data
	// folder, or the server's for a page. Empty leaves the line out.
	DataDir string
	// Visible is whether the window can be seen: not minimised and not covered. The watchlist asks for no
	// quotes while it can't. It is called on a goroutine of the shell's; nil is always.
	Visible func() bool
	// Initial is the chart that a page's address asks for, "" for what it leaves out: New puts it in the
	// state, as if it had been chosen, when the state has another. The interval may be spelled in any way
	// that the change-interval box takes, tradingview.com's "240" and "D" among them.
	//
	// Layout is the layout id of a page's address /app/chart/<id>/, "" for none: the shell is bound to it, and
	// it is opened, when the state has it.
	Initial struct{ Symbol, TF, Layout string }
	// OnAddress is told the page's address when the layout its shell shows isn't the one the address names:
	// "/app/chart/<id>/", or "/app/" for a state without layouts. The page shows it with history.replaceState.
	// nil on the desktop.
	OnAddress func(path string)
	// LayoutID is the layout this shell shows and edits: a desktop tab's (PR 11). "" is the one open when it
	// starts (the state's layoutId); the shell is bound to it from then on, and only opening another layout
	// in this shell rebinds it (layoutbook.go).
	LayoutID string
	// LayoutElsewhere is whether another tab of the process shows layout id: leaving the layout then asks nothing and
	// drops no draft, which that tab goes on showing (beforeLeaving). It is called on the goroutine that lays the
	// shell out, never inside an update. nil for none, as in the page.
	LayoutElsewhere func(id string) bool
	// Link is what carries sync between the desktop's tabs, and LinkColor the tab's colour tag at the start
	// (link.go, SetLinkColor). nil in the page, which has no tabs.
	Link      *Link
	LinkColor string
	// TabPrice is whether the shell publishes the close of its replay for a tab strip (TabReplayPrice). Only the
	// desktop has one.
	TabPrice bool
	// OnTitle is told a title for the page, with the chart's symbol and its price, by New and then in a frame
	// whenever it has changed, for a new price at most once a second. While Visible is false the live feed's
	// goroutine calls it with new prices. Calls never overlap, and it must not call the shell.
	OnTitle func(title string)
	// Desktop is what only the desktop app has: the System choice of the Color theme, Launch at login and the proxy
	// (desktopsettings.go). nil in the page, which shows none of it.
	Desktop *DesktopHooks

	// Stage 4's data, each nil where the binary doesn't wire the feature, which then shows nothing
	// (data_stage4.go). On the desktop they are the process's, the same for every tab's shell.
	Alerts  AlertsData
	Trading TradingData
	Market  market.Source
	Sources SourcesData
	PTQ     PTQData
	Files   Files
	Custom  Custom  // the custom indicators' files, for the editor
	Imports Imports // CSV bars and signals
	Images  Images  // the chart's picture, drawn off screen and copied by the binary (snapshot.go)
	// Notifier previews sounds and names them (notifier.go); nil is toasts only.
	Notifier Notifier
	// OpenPage opens a page by its address ("/screener/") in a tab of the desktop's window; nil in the
	// page, whose own router shows it (cmd/tradecraft-web).
	OpenPage func(addr string)
	// CopyText puts text on the clipboard by the host's own way and says whether it did. A page from a
	// LAN address has no navigator.clipboard, which Gio writes to, so it copies with a copy command of its
	// own; nil, or false, leaves it to Gio's clipboard.
	CopyText func(text string) bool

	quoteTicker newTicker // the watchlist's refresh of its quotes; time.NewTicker's when nil. Tests give a fake
	noHistory   bool      // nothing is learned of a symbol's history (history.go): tests whose bars say nothing true of it
}

// Shell is the window's content. Make it with New, lay it out in every frame with Layout, and Close it
// when the window goes.
type Shell struct {
	inReplay  atomic.Bool            // InReplay
	tabReplay atomic.Pointer[string] // TabReplayPrice
	closing   bool                   // PrepareClose: the frame ends with the normal pointer
	cfg       Config

	shaper *text.Shaper
	th     *kit.Theme // the state's theme; a theme switch makes a new one with the same Host
	host   kit.Host
	focus  kit.FocusSet // every text field of the window is laid out with it (Tasks 23 to 27)

	// slot is the chart the shell works on: the active one, or the one within runs a function for (slot.go).
	// slots is every chart of the window in grid order, active the index of the active one, and slotSeq the
	// last slot id given.
	*slot
	slots   []*slot
	active  int
	slotSeq uint64
	depth   int // how many withins are running
	// layoutID is the layout the shell is bound to: the one it shows and edits, "" while the state has no
	// layouts (layoutbook.go). book is the layouts' menu and dialogs.
	layoutID string
	book     book
	// queue runs the charts' loads, four at a time (loadqueue.go); maximized is the chart that fills the grid's
	// place, nil for none (splitter.go).
	queue loadQueue
	// compareButton is the header's Compare button (comparedialog.go).
	compareButton kit.Area
	// cmpSettings is a compare's settings dialog (comparesettings.go).
	cmpSettings cmpSettings
	// tpl is the indicator, drawing and chart templates' menus and dialog (tpl.go).
	tpl templates
	// recentCompares are the symbols compared last, newest first, for the Compare dialog's empty field.
	recentCompares []string
	maximized      *slot
	split          splitter // splitter.go
	// defs is the list of indicators that every chart's studies share (studies.go).
	defs studyDefs
	// prices is the last close a feed or a quote delivered for each symbol (live.go's price), and barHooks
	// what new bars on any chart call (onBars).
	prices   map[string]float64
	barHooks []func()

	// synced is whether there was a sync of the view of the state, and syncs how many. Each slot's shown is
	// what it shows as of the last one. dirty is set by the state's subscription and read in the next frame.
	synced bool
	// own is whether the change that is being synced is the window's own.
	own         bool
	syncs       uint64
	dirty       atomic.Bool
	stratsVer   atomic.Uint64 // counts the changes of the state's saved strategies (stateChanged)
	reconnected atomic.Bool   // set by Reconnected
	unsubscribe func()

	told       toldTitle  // title.go
	titleQuote titleQuote // title.go
	titlePrice titlePrice // title.go
	// badInitial is the message about Config.Initial that waits for the first load's end, "" for none, and
	// badLayout the one about its layout.
	badInitial, badLayout string

	// themeShown is the theme that ShowTheme asks for instead of the state's (showtheme.go).
	themeShown shownTheme

	prefs   *prefsKeeper
	regions regions // of the last Layout

	box intervalBox // interval.go

	pinchMu sync.Mutex
	pinches []pinchStep

	// touch is whether the last pointer event was a finger's (SetTouch).
	touch atomic.Bool

	// toasts is what Toast was given since the last frame. loaded is whether a frame has shown a load's
	// result (Loaded).
	toastMu sync.Mutex
	toasts  []outsideToast
	loaded  bool

	keys keys // keys.go
	// cmds is what the macOS menu bar asks for (commands.go).
	cmds commands

	header   header   // header.go
	tfMenu   tfMenu   // intervals.go
	mainMenu mainMenu // mainmenu.go
	typeMenu typeMenu // charttype.go
	search   search   // search.go
	side     side     // side.go
	// The bottom panel under the chart (bottompanel.go) and the overlay panel over the window's right half
	// (overlaypanel.go): closed until a registered tab or page is opened.
	bottomPanel bottomPanel
	over        overlayPanel
	// missing is the missing-data views by what they say (missing.go), and dataFocus the provider whose
	// row Settings › Data scrolls to when a view's link opened it; the section clears it.
	missing   map[string]*pages.MissingView
	dataFocus string
	// sources is Settings › Data (datasettings.go).
	sources  dataSettings
	bottom   bottomBar // bottombar.go
	barsSet  barsWant  // extended.go: extended hours and ADJ as the state has them
	scaleTip scaleTip  // the tooltip of the price axis' A or L under the pointer (scaletoggles.go)
	navTip   navTip    // the tooltip of the chart's navigation button under the pointer (navbuttons.go)
	ranges   ranges    // ranges.go
	// watchlist is the side panel's content (watchlist.go).
	watchlist watchlist
	picker    picker      // picker.go
	settings  indSettings // indsettings.go
	// chartSettings is the chart's Settings dialog (settings.go), the header's gear and ⌘,.
	chartSettings chartSettingsDialog
	goTo          goToDialog      // goto.go
	rp            layoutReplay    // bar replay (replay.go)
	gridMenu      gridMenu        // the Layout setup button and menu (layoutmenu.go)
	grid          gridView        // the open layout as of the last sync (grid.go)
	desk          desktopSettings // desktopsettings.go

	bar   drawBar                   // drawbar.go
	tbar  drawToolbar               // drawtoolbar.go
	dset  drawSettings              // drawsettings.go
	dmenu drawMenu                  // drawmenu.go
	cmenu chartMenu                 // the chart's, the price scale's and the time scale's menus (chartmenu.go)
	text  textBox                   // drawtext.go
	undos drawings.Stack[undoEntry] // undo.go
	// openIndicatorSettings opens the settings of the indicator with a uid: Task 42's dialog. nil does
	// nothing.
	openIndicatorSettings func(uid string)

	tab  hiddenTab // hidden.go
	link linked    // link.go

	closeOnce sync.Once
	closed    bool // Close has run
	// closers end what stage 4's files started for this shell: its subscriptions to the process's alert
	// fires and account changes (onClose).
	closers []func()
	// tester is the Strategy Tester's tab of the bottom panel, which shows the active chart's strategy
	// (tester.go).
	tester testerTab
	// stratDialog is a strategy's settings (strategydialog.go), and ptqCheck the dialog of its check with PTQ
	// (ptqcheck.go).
	stratDialog strategyDialog
	ptqCheck    ptqCheck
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
	s := &Shell{}
	wake, visible := cfg.Wake, cfg.Visible
	cfg.Wake = func() { s.wakeUnlessHidden(wake) }
	cfg.Visible = func() bool { return !s.tab.hidden.Load() && (visible == nil || visible()) }
	s.cfg = cfg
	if cfg.SharedPrefs != nil {
		s.prefs = cfg.SharedPrefs.k
	} else {
		s.prefs = openPrefs(cfg.Prefs)
	}
	cfg.State.View(func(st *state.State) { s.layoutID = boundLayout(st, cfg.LayoutID) })
	s.onDigit(s.typedInterval) // a digit or "," opens the change-interval box
	// Only the bundled Inter: the same text on every platform and in a browser, which can't read the
	// system's fonts.
	s.shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))
	s.initStudies() // the list of indicators, which every slot's studies share
	s.queue.wake = cfg.Wake
	s.slot = s.newSlot()
	s.slots = []*slot{s.slot}
	s.header.checks.Timeout, s.header.checks.Wake = sourcesTimeout, cfg.Wake
	s.ranges.hist.probe.Timeout, s.ranges.hist.probe.Wake = probeTimeout, cfg.Wake
	// Changes made elsewhere (a browser tab, the CLI) reach the window at its next frame.
	s.unsubscribe = cfg.State.Subscribe(s.stateChanged)
	s.initSearch()
	s.initCompare()
	s.initSide()
	s.initBottomPanel()
	s.initOverlay()
	s.initWatchlist()
	s.initPicker()
	s.initSettings()
	s.initChartSettings()
	s.initGoTo()
	s.initDesktopSettings()
	s.initLayoutMenu()
	s.initReplay()
	s.initSaveButton()
	s.initIndTemplates()
	s.initGridKeys()
	s.runShellInits() // what stage 4's files add for themselves (shellinit.go)
	s.titleQuote.feed.init(cfg)
	if cfg.Link != nil {
		s.link.color = cfg.LinkColor
		s.link.leave = cfg.Link.join(s, cfg.LinkColor)
	}
	s.openInitialLayout()
	s.openInitial()
	if !s.synced {
		s.sync() // the theme, and the first load
	}
	s.tellTitle(cfg.Now())
	s.inReplay.Store(s.rp.has)
	return s
}

// Layout lays out a frame: the regions, then the popups over them.
func (s *Shell) Layout(gtx layout.Context) layout.Dimensions {
	s.readKeys(gtx)
	s.runCommands(gtx)
	window := gtx.Constraints.Max
	// The window's own layout has all of the window, or the left part beside an overlay panel in split view.
	size := s.updateOverlay(gtx, window)
	px := max(gtx.Metric.PxPerDp, 1e-6)
	side, rail := s.updateSide(gtx, int(float32(size.X)/px))
	s.regions = regionsOf(gtx, size, side, rail, s.updateBottomPanel(gtx, int(float32(size.Y)/px)))
	s.placeReplayBar(gtx)
	if s.dirty.Load() {
		s.sync()
	}
	s.takeLink()
	s.takeReconnected()
	s.takeSources()
	s.takeProbe()
	s.queue.pump(s)
	s.forEachSlot(func(sl *slot) {
		s.loading = s.loads.Pending() != "" || s.queue.waits(sl)
		if s.applyLoad() {
			s.loading = false
			s.loaded = true
			for _, bad := range []*string{&s.badLayout, &s.badInitial} {
				if *bad != "" {
					s.Toast(*bad, kit.Failure, 0)
					*bad = ""
				}
			}
		}
	})
	s.showToasts()
	s.updateFrame() // the update notice, and a press on its Download (updatenotice.go)
	s.queue.hold()  // of a tab that was hidden (hidden.go): the active chart's reload starts first
	s.forEachSlot(func(*slot) {
		s.resumeFeed(gtx)
		s.resumeCompares()
	})
	s.queue.release(s)
	s.forEachSlot(func(sl *slot) {
		if s.hidden(sl) {
			return // its live bars wait for it to be laid out again: a hidden chart asks for no frames
		}
		s.applyLive(gtx)
		s.histScrollBack()
		s.applyCompares(gtx)
		s.takeStudies()
		s.giveHeights()
		s.chart.Loading = s.loading
		s.showSyncIcon()
		s.showLegendExtras(gtx)
	})
	s.replayFrame(gtx)
	s.forEachSlot(func(sl *slot) {
		if !s.hidden(sl) {
			s.slotFrame(gtx, false) // stage 4's parts of a chart (slot_stage4.go)
		}
	})
	s.applyPinches()
	content := gtx
	content.Constraints = layout.Exact(size)
	if s.host.Modal() {
		content = content.Disabled()
	}
	s.layoutRegions(content)
	over := gtx
	if s.host.Modal() {
		over = over.Disabled() // under a dialog the overlay's page is as still as the window under it
	}
	s.layoutOverlay(over)
	if s.host.Modal() {
		for _, sl := range s.slots {
			if at, ok := sl.chart.NextFrame(); ok && !s.hidden(sl) {
				// The chart's frames (the countdown, the loading dots) under a modal popup, which lays it out
				// disabled: a disabled context drops what it asks for. The settings dialog previews on it.
				gtx.Execute(op.InvalidateCmd{At: at})
			}
		}
	}
	s.layoutDragGhost(gtx)
	s.host.SetToastLeft(s.regions.chart.Min.X) // the event toasts are at the chart's bottom left (50.8)
	s.host.Layout(gtx, s.th)
	s.layoutDragCursor(gtx)
	// What the frame changed (the legend's buttons, the state) starts its run now, not a frame later.
	s.forEachSlot(func(sl *slot) {
		if !s.hidden(sl) {
			s.runStudies(gtx)
			s.watchCloses(gtx)
			s.slotFrame(gtx, true)
		}
	})
	if due := s.tellTitle(gtx.Now); !due.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: due})
	}
	s.inReplay.Store(s.rp.has)
	if s.cfg.TabPrice && s.publishTabReplay() && !s.rp.sess.Playing {
		// The strip is drawn before the shell, so it shows the price in the next frame. While playing that is
		// the next step's, which is already asked for: the strip follows a step behind, and no frame is added.
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: window}
}

// Pinch is one step of a trackpad pinch by factor, made at (x, y) in px of the window. Over the chart it
// zooms the chart at the next frame, which it asks for. It may be called on any goroutine.
func (s *Shell) Pinch(factor float64, x, y float32) {
	s.pinchMu.Lock()
	s.pinches = append(s.pinches, pinchStep{factor, f32.Pt(x, y)})
	s.pinchMu.Unlock()
	s.cfg.Wake()
}

// SetTouch tells the shell whether the last pointer event was a finger's. A page knows by the event's
// pointerType; a window needs no telling, as the chart sees its own fingers. While it is on, a drawing is
// taken within a finger's reach (drawings.TouchTolerance and TouchHandle), no drawing shows handles but the
// selected one, and nothing waits for a hover. A mouse event after a finger's turns it off. It may be called
// on any goroutine.
func (s *Shell) SetTouch(on bool) {
	if s.touch.Swap(on) != on {
		s.cfg.Wake()
	}
}

// applyPinches zooms the chart for the pinches made over it. Those over a popup, and all of them under a
// modal one, are dropped: they come from the native hook, or from Safari's events, not through the router,
// which would give the chart nothing there.
func (s *Shell) applyPinches() {
	s.pinchMu.Lock()
	ps := s.pinches
	s.pinches = nil
	s.pinchMu.Unlock()
	if s.host.Modal() {
		return
	}
	for _, p := range ps {
		at := image.Pt(int(p.at.X), int(p.at.Y))
		if sl, ok := s.slotAt(at); ok && !s.host.Covers(at) {
			sl.chart.Pinch(p.factor)
		}
	}
}

// keepOpenSettings closes the chart's, an indicator's and a compare's settings as their Ok does. They write what was
// changed only when they close, and the chart has been showing it: a window that goes keeps it, as
// tradingview.com keeps a change from when it is made.
func (s *Shell) keepOpenSettings() {
	s.closeSettings(true)
	if s.cmpSettings.open {
		s.closeCompareSettings(true)
	}
	s.chartSettings.dialog.Close(&s.host)
}

// Chart is the active chart. The measurements of the desktop app and the page (internal/desktop/bench) pan
// and zoom it by script; nothing else outside the shell should change it.
func (s *Shell) Chart() *chart.Chart { return s.chart }

// ChartRect is where the active chart was laid out in the last frame, in px of the window.
func (s *Shell) ChartRect() image.Rectangle { return s.cur().rect }

// Settled is whether the active chart shows what the state asks for: it has bars, and no load and no run of the
// indicators is under way, due, or done with a result that the next frame would take. The measurement
// hooks start measuring then, with the indicators drawn.
func (s *Shell) Settled() bool {
	st := &s.studies
	return s.chart.Data() != nil && !s.loads.Busy() && !s.dirty.Load() && !st.runs.Busy() && !st.due && !st.rerun.Load()
}

// Loaded is whether a frame has shown the result of a load: bars, or the message that says why there are
// none. A page takes its loading screen away then. It is for the goroutine that lays the shell out.
func (s *Shell) Loaded() bool { return s.loaded }

// outsideToast is a toast that Toast was given.
type outsideToast struct {
	text string
	kind kit.ToastKind
	d    time.Duration
}

// Toast shows text at the bottom right of the window for d, or for the usual 3.5 s when d is 0, from the
// next frame, which it asks for. It is for what happens outside the frames, such as a page's save that
// failed, and may be called on any goroutine.
func (s *Shell) Toast(text string, kind kit.ToastKind, d time.Duration) {
	s.toastMu.Lock()
	s.toasts = append(s.toasts, outsideToast{text, kind, d})
	s.toastMu.Unlock()
	s.cfg.Wake()
}

// showToasts hands the host what Toast was given.
func (s *Shell) showToasts() {
	s.toastMu.Lock()
	ts := s.toasts
	s.toasts = nil
	s.toastMu.Unlock()
	for _, t := range ts {
		s.host.ToastFor(t.text, t.kind, t.d)
	}
}

// Close keeps the text typed in an open text box (keepOpenText) and what an open settings dialog shows on the chart
// (keepOpenSettings). Then it stops the chart's
// live feed, cancels the load, the sources check, the search, the indicators' run, the watchlist's symbol
// checks, an upload's lookups and an export's write, and the quote requests in flight, stops the chart's
// rebuild under way, stops listening to the state and saves the preferences. Everything that asks Data stops here, the feed first, so that the caller can stop
// the server after. It doesn't close the State: whoever made it does, and only after this, which may write
// it. Calling it again does nothing.
func (s *Shell) Close() {
	s.closeOnce.Do(func() {
		s.closed = true
		s.unsubscribe()
		if s.link.leave != nil {
			s.linkCrossGone()
			s.link.leave()
		}
		for _, stop := range s.closers {
			stop()
		}
		s.keepOpenText()
		s.keepOpenSettings() // before the stops: a number of bars that is kept starts a load
		s.closeReplay()
		for _, sl := range s.slots {
			s.closeSlot(sl)
		}
		s.defs.defsCancel()
		s.ptqCheck.stop()
		s.ptqCheck.wg.Wait()
		s.header.checks.Stop()
		s.ranges.hist.probe.Stop()
		s.search.runs.Stop()
		s.watchlist.resolves.stop()
		s.watchlist.imports.close() // an upload's lookups and an export's write
		s.watchlist.feed.stop()
		s.titleQuote.feed.stop()
		if s.cfg.SharedPrefs == nil { // whoever opened the shared ones closes them, after every shell
			s.prefs.close()
		}
	})
}

// resolvedSymbol is a symbol as it was asked for and the id that the data resolved it to.
type resolvedSymbol struct{ asked, got string }

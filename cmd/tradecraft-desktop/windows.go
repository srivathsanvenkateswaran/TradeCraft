package main

import (
	"encoding/json"
	"image"
	"io"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/x/explorer"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/tabs"
	"tradecraft/internal/desktop/visible"
	"tradecraft/internal/server"
	"tradecraft/internal/state"
)

// The desktop's windows (stage 3, PR 11). A window is a Gio app.Window with its own goroutine and its tabs;
// a tab is one shell bound to one layout, made when the tab is first shown. Only the shown tab's shell is
// laid out: the others are hidden and stop their feeds (shell.SetHidden). Every shell of the process shares
// one state.Store, one Data and one desktop.json, which also keeps the windows, their frames and their tabs.
//
// A window's goroutine calls only its own tabs' shells, and draws its strip, its tab menu and its question with
// a theme and a text shaper of its own (deskWindow.theme): a shell takes its own along to another window. After
// anything that can move or close the shown tab, the shell is taken again (deskWindow.shell). What crosses
// windows (a tab moved to another window, a menu command, a quit) is posted to the window it concerns, which
// runs it at its next event.
// desktop.mu guards the list of windows and each window's list of tabs for those who read them from
// another goroutine; only a window's own goroutine changes its list.

// Window modes, as desktop.json has them.
const (
	modeWindowed   = "windowed"
	modeMaximized  = "maximized"
	modeFullscreen = "fullscreen"
)

// A new window's size in dp: the first launch's, and TradingView Desktop's for the windows opened after it
// (measurements file, section 22.2).
var (
	firstSize = image.Pt(1280, 800)
	newSize   = image.Pt(1024, 768)
)

// windowOpts is what a window is made with.
type windowOpts struct {
	// Frame is where the window opens when Placed; else only its W and H count, in dp, and the system
	// chooses the place.
	Frame  nativewin.Rect
	Placed bool
	Mode   string
	Title  string
}

// windowHandle is a window as the desktop uses it. Its methods may be called on any goroutine and don't
// wait for the window.
type windowHandle interface {
	Invalidate()
	Perform(system.Action)
	Frame() (nativewin.Rect, bool)
	SetFrame(nativewin.Rect) bool
	SetTitle(string)
	// Front brings the window in front of everything, out of the Dock or the task bar if it is there. It is
	// for the window's goroutine.
	Front()
	// Minimized is whether the window is out of sight in the Dock or the task bar.
	Minimized() bool
	Close()
}

// windowMaker makes the app's windows; the real one wraps app.Window and nativewin, the tests' records what
// was asked and lets them send frames and focus.
type windowMaker interface {
	New(o windowOpts) windowHandle
}

// displaysOf is the displays' frames, the main one first; tests replace it.
var displaysOf = nativewin.Displays

// deskTab is one tab: a layout, its colour tag and, once it was shown, its shell.
type deskTab struct {
	layout, color string
	// page is the address of the page the tab shows in place of a layout's charts, "" for a chart tab, and pt
	// the page with its theme (pagetabs.go). page is read under d.mu on other goroutines.
	page  string
	pt    pageTab
	sh    *shell.Shell
	win   atomic.Pointer[deskWindow] // the window it is in, for its shell's Wake and Visible
	extra map[string]json.RawMessage // its keys in desktop.json that this build doesn't know

	// title and unsaved are what the strip shows of its layout, as of state change labelGen (tabactions.go).
	title string
	name  string // the layout's name alone, for the window's title
	sym   string // the active chart's symbol as a tab writes it: without its exchange
	// symFull is the symbol as the state has it, which quotes are asked for by.
	symFull string
	// replays is whether the layout has a replay saved for its active chart: its price is the cut's, which only
	// its shell knows, so that a tab whose shell has not said it shows none.
	replays  bool
	unsaved  bool
	labelGen uint64
	labelFor string
}

// deskWindow is one window with its tabs.
type deskWindow struct {
	d      *desktop
	h      windowHandle
	tabs   []*deskTab
	active int
	insets nativewin.Insets

	frame  nativewin.Rect // as last read; with placed false only its size counts, in dp
	placed bool
	// minimized is whether the window was in the Dock or the task bar at its last event (under d.mu).
	minimized bool
	mode      string
	extra     map[string]json.RawMessage

	view    atomic.Uintptr              // the native view, for visible.Visible
	shownSh atomic.Pointer[shell.Shell] // the shown tab's shell, for the pinch hook's thread; nil while a page is shown
	// lastChart is the chart tab that was shown last, which a page's symbol link and the menu bar's commands
	// go to while a page is shown, and lastSh its shell for the menu bar's goroutine. The window's own
	// goroutine writes lastChart under d.mu and reads it without; another window's reads it under d.mu.
	lastChart *deskTab
	lastSh    atomic.Pointer[shell.Shell]
	// pageShown is whether the shown tab is a page, and pageCan the Edit commands that page takes now, a
	// bit for each pages.EditOp: what the menu bar's goroutine reads (menu.go).
	pageShown atomic.Bool
	pageCan   atomic.Uint32
	stripPx   atomic.Int32 // the strip's height in px, which the pinch hook takes off

	th      *kit.Theme // what the window draws itself with (theme)
	strip   tabs.Strip
	host    kit.Host // what the window shows over its content: the tab menu
	menu    kit.Menu
	menuTab *deskTab      // the tab the menu is for
	ask     closeQuestion // closequestion.go
	title   string        // the window's title as it was last set

	postMu          sync.Mutex
	posted          []func()
	closeAfterFrame bool         // closeWindow waits for a frame that shows the pointer
	gone            bool         // closed: nothing more is laid out
	dead            atomic.Bool  // gone, for the goroutines that post to it
	editorsDirty    atomic.Int32 // editorsUnsaved as the window's last frame left it, for a quit asked in another window
}

// post leaves fn for the window's goroutine, which runs it at its next event, and wakes it.
func (w *deskWindow) post(fn func()) {
	w.postMu.Lock()
	w.posted = append(w.posted, fn)
	w.postMu.Unlock()
	if w.dead.Load() {
		// The window closed and reads no more events: what was meant for it runs here, and finds it gone
		// (a tab that was sent to it goes to another window).
		w.pump()
		return
	}
	w.h.Invalidate()
}

// pump runs what was posted. It is for the window's goroutine.
func (w *deskWindow) pump() {
	for {
		w.postMu.Lock()
		fns := w.posted
		w.posted = nil
		w.postMu.Unlock()
		if len(fns) == 0 {
			return
		}
		for _, fn := range fns {
			fn()
		}
	}
}

// shown is the shown tab, nil for a window without tabs.
func (w *deskWindow) shown() *deskTab {
	if w.active < 0 || w.active >= len(w.tabs) {
		return nil
	}
	return w.tabs[w.active]
}

// theme is what the window draws its strip, its tab menu and its question with: the colours and the weights of
// sh, its shown tab's shell, on the window's own shaper and host. Gio's shaper isn't safe for concurrent use,
// and sh can move to another window, which lays it out on another goroutine, while this one's frame goes on.
func (w *deskWindow) theme(sh *shell.Shell) *kit.Theme {
	of := sh.Theme()
	if w.th == nil {
		w.th = kit.NewTheme(of.Tokens, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
		w.th.Host = &w.host
	}
	w.th.Tokens, w.th.Font, w.th.SmallWeight = of.Tokens, of.Font, of.SmallWeight
	return w.th
}

// shell is the shown tab's shell, made now if the tab wasn't shown before.
func (w *deskWindow) shell() *shell.Shell {
	t := w.shown()
	if t == nil || w.gone {
		return nil // a closed window makes no shell
	}
	if t.isPage() {
		w.shownSh.Store(nil) // a page has no shell: what goes to the shown shell goes nowhere
		return nil
	}
	if w.lastChart != t {
		w.d.mu.Lock() // other windows' goroutines read it under mu (showOnChartTab)
		w.lastChart = t
		w.d.mu.Unlock()
	}
	if t.sh == nil {
		w.d.mu.Lock()
		gen := w.d.customGen
		w.d.mu.Unlock()
		sh := w.d.newShell(t)
		w.d.mu.Lock()
		t.sh = sh
		if w.d.shell == nil {
			w.d.shell = sh
		}
		changed := w.d.customGen != gen
		w.d.mu.Unlock()
		// From here on the shell is told what changes. What changed while it was being made went to the others.
		if changed {
			sh.IndicatorsChanged()
		}
		w.d.showThemeIn(sh)
	}
	if w.shownSh.Load() != t.sh {
		w.shownSh.Store(t.sh)
	}
	w.pageShown.Store(false)
	if w.lastSh.Load() != t.sh {
		w.lastSh.Store(t.sh)
	}
	t.sh.SetHidden(false) // a tab that came from another window, or was hidden when its window last showed it
	return t.sh
}

// show makes tab i the shown one: the tab shown before is hidden, and stops its feeds.
func (w *deskWindow) show(i int) {
	if i < 0 || i >= len(w.tabs) {
		return
	}
	for k, t := range w.tabs {
		if k != i && t.sh != nil {
			t.sh.SetHidden(true)
		}
	}
	w.d.mu.Lock()
	w.active = i
	w.d.mu.Unlock()
	w.shell()
	w.d.saveWindows()
	w.h.Invalidate()
}

// layout lays the window out: what was posted, the tabs' keys and menu, the strip, and the shown tab's shell
// under it.
func (w *deskWindow) layout(gtx layout.Context) {
	w.pump()
	if t := w.shown(); t != nil && t.isPage() && !w.gone {
		w.layoutPageTab(gtx, t)
		return
	}
	if w.shell() == nil {
		return
	}
	w.readKeys(gtx)
	w.tabMenuEvents(gtx)
	w.closeQuestionEvents()
	// A key, the menu or the question may have moved the shown tab to another window, closed it or shown
	// another: the shell is taken now, not before them.
	sh := w.shell()
	if sh == nil {
		w.h.Invalidate() // a page's tab is shown now: its frame is the next
		return
	}
	strip := w.layoutStrip(gtx, w.theme(sh))
	// So may what was done on the strip.
	if sh = w.shell(); sh == nil {
		w.h.Invalidate()
		return
	}
	px := gtx.Metric.PxPerDp
	size := dpSize(gtx.Constraints.Max, px)
	if w.mode != "" && w.d.focused() == w {
		// For a build that knows one window only. The other windows don't write it: with two they would
		// take turns, and each turn starts the wait for the save again.
		sh.SetWindow(size, w.mode)
	}
	if !w.placed && w.mode == modeWindowed && (w.frame.W != size.X || w.frame.H != size.Y) {
		w.d.mu.Lock()
		w.frame.W, w.frame.H = size.X, size.Y
		w.d.mu.Unlock()
		w.d.saveWindows()
	}
	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, max(gtx.Constraints.Max.Y-strip, 0)))
	if w.host.Modal() {
		cgtx = cgtx.Disabled() // under the window's question, as the shell's own content is under its dialogs
	}
	under := offset(gtx, image.Pt(0, strip))
	sh.Layout(cgtx)
	under.Pop()
	w.editorsDirty.Store(int32(w.editorsUnsaved()))
	w.layoutOver(gtx, w.theme(sh))
	t := w.shown()
	if w.gone || t == nil {
		return
	}
	w.showTitle(t)
	if w.closeAfterFrame {
		w.closeAfterFrame = false
		w.closeNow() // the frame has drawn the normal pointer
		return
	}
	if id := sh.LayoutID(); id != t.layout {
		// The tab opened, made or copied another layout, or its own was deleted elsewhere.
		w.d.mu.Lock()
		t.layout = id
		w.d.mu.Unlock()
		w.d.saveWindows()
	}
}

// config is the window's mode ("" for one that isn't remembered: minimised) and whether it has the keyboard.
func (w *deskWindow) config(mode string, focused bool) {
	if focused {
		w.d.setFocus(w)
	} else if t := w.shown(); t != nil && t.sh != nil {
		// The release of a key that is down now goes to another window.
		t.sh.Blur()
	}
	if mode != "" && mode != w.mode {
		w.d.mu.Lock()
		w.mode = mode
		w.d.mu.Unlock()
		w.d.saveWindows()
	}
}

// noteFrame reads the window's frame, and remembers it when the window moved or was resized. A maximised
// or full-screen window keeps the frame it had before, to go back to.
func (w *deskWindow) noteFrame() {
	mini := w.h.Minimized()
	if mini != w.minimized {
		w.d.mu.Lock()
		w.minimized = mini
		w.d.mu.Unlock()
		w.d.pokeQuotes() // a window back on screen has prices to ask for
	}
	r, ok := w.h.Frame()
	// A minimised window has no frame to remember: on Windows it reads as its icon's, far off screen, while
	// Gio still calls the window windowed.
	if !ok || mini || w.mode != modeWindowed || (w.placed && r == w.frame) {
		return
	}
	w.d.mu.Lock()
	w.frame, w.placed = r, true
	w.d.mu.Unlock()
	w.d.saveWindows()
}

// afterEvent is what the window's loop does after every event: what was posted, the frame if it moved, and
// a second launch's raise, which the window that last had the keyboard takes.
func (w *deskWindow) afterEvent() {
	w.pump()
	w.noteFrame()
	if w.d.focused() == w && w.d.raise.Pending() {
		w.h.Perform(system.ActionRaise)
	}
}

// prefs is the window as desktop.json keeps it. The caller holds d.mu.
func (w *deskWindow) prefs() shell.WindowPrefs {
	p := shell.WindowPrefs{
		Frame: [4]int{w.frame.X, w.frame.Y, w.frame.W, w.frame.H}, Mode: w.mode, Active: w.active, Extra: w.extra,
	}
	for _, t := range w.tabs {
		p.Tabs = append(p.Tabs, shell.TabPrefs{Layout: t.layout, Color: t.color, Page: t.page, Extra: t.extra})
	}
	return p
}

// newShell makes a tab's shell on the process's state, data and preferences, bound to the tab's layout.
func (d *desktop) newShell(t *deskTab) *shell.Shell {
	cfg := shell.Config{
		State: d.state, Data: d.data, SharedPrefs: d.prefs, TabPrice: true,
		GOOS: runtime.GOOS, Now: time.Now, OpenURL: server.OpenBrowser,
		Wake: func() {
			if w := t.win.Load(); w != nil {
				w.h.Invalidate()
			}
		},
		Visible: func() bool {
			w := t.win.Load()
			return w != nil && visible.Visible(w.view.Load())
		},
		DataDir:  d.home.DataDir,
		Desktop:  d.hooks(),
		LayoutID: t.layout, LayoutElsewhere: func(id string) bool { return d.shownElsewhere(t, id) },
		Link: d.link, LinkColor: t.color,
	}
	for _, f := range wirings { // stage 4's data and hooks, each from its own file (wiring.go)
		f(&cfg, d, t)
	}
	return shell.New(cfg)
}

// showThemeIn gives sh, a shell that was just made and is in its tab, the theme that ShowTheme told the others:
// the system's appearance, which the windows follow. ShowTheme may be at work on another goroutine, so the
// theme is read again after it was shown, until it is still the same: the last one that sh is told is the
// newest.
func (d *desktop) showThemeIn(sh *shell.Shell) {
	for {
		d.mu.Lock()
		name := d.themeShown
		d.mu.Unlock()
		sh.ShowTheme(name)
		d.mu.Lock()
		same := d.themeShown == name
		d.mu.Unlock()
		if same {
			return
		}
	}
}

// ShowTheme shows the theme called name in every tab, and in those made later; "" goes back to the state's.
// It is the follower's, and may be called on any goroutine, one call at a time.
func (d *desktop) ShowTheme(name string) {
	d.mu.Lock()
	d.themeShown = name
	shells := d.shellsLocked()
	d.mu.Unlock()
	for _, sh := range shells {
		sh.ShowTheme(name)
	}
}

// shellsLocked is every shell made so far. The caller holds d.mu.
func (d *desktop) shellsLocked() []*shell.Shell {
	var out []*shell.Shell
	for _, w := range d.wins {
		for _, t := range w.tabs {
			if t.sh != nil {
				out = append(out, t.sh)
			}
		}
	}
	for t := range d.moving { // on their way to another window
		if t.sh != nil {
			out = append(out, t.sh)
		}
	}
	return out
}

// windows is the open windows.
func (d *desktop) windows() []*deskWindow {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.wins)
}

// setFocus notes the window that has the keyboard. It writes nothing: focus moves no layout (decision 1).
func (d *desktop) setFocus(w *deskWindow) {
	d.mu.Lock()
	d.focus = w
	d.order = append([]*deskWindow{w}, slices.DeleteFunc(d.order, func(x *deskWindow) bool { return x == w })...)
	d.mu.Unlock()
}

// focused is the window that last had the keyboard, or the first one; nil without windows.
func (d *desktop) focused() *deskWindow {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.focus != nil && slices.Contains(d.wins, d.focus) {
		return d.focus
	}
	if len(d.wins) > 0 {
		return d.wins[0]
	}
	return nil
}

// focusedShell is the shown tab's shell of the focused window, which the menu bar's commands go to. It may
// be called on any goroutine.
func (d *desktop) focusedShell() *shell.Shell {
	if w := d.focused(); w != nil {
		return w.shownSh.Load() // nil while a page is shown: a chart tab out of sight takes no command
	}
	return nil
}

// saveWindows writes the windows and their tabs to desktop.json when they differ from what it has. With no
// window left it writes nothing: the last window that closed comes back at the next launch.
//
// Each window's goroutine calls it. One call at a time reads the windows and writes them, so that a list read
// earlier is never written over a newer one.
func (d *desktop) saveWindows() {
	d.saveMu.Lock()
	defer d.saveMu.Unlock()
	d.mu.Lock()
	var ws []shell.WindowPrefs
	for _, w := range d.wins {
		if len(w.tabs) > 0 {
			ws = append(ws, w.prefs())
		}
	}
	d.mu.Unlock()
	if len(ws) == 0 {
		return
	}
	d.prefs.Change(func(p *shell.Prefs) bool {
		if reflect.DeepEqual(p.Windows, ws) {
			return false
		}
		p.Windows = ws
		return true
	})
	d.noteSeenLayoutNow()
}

// savedWindow is a window of desktop.json, ready to be opened.
type savedWindow struct {
	opts   windowOpts
	tabs   []*deskTab
	active int
	extra  map[string]json.RawMessage
}

// savedWindows is the windows desktop.json has, each with its tabs and the frame it opens at. A saved window
// whose frame is on no display opens on the main one at its size (nativewin.Place); without displays
// (Linux) a window comes back at its size and mode only.
func (d *desktop) savedWindows() []savedWindow {
	var saved []shell.WindowPrefs
	d.prefs.View(func(p *shell.Prefs) { saved = slices.Clone(p.Windows) })
	displays := displaysOf()
	var out []savedWindow
	for _, s := range saved {
		if len(s.Tabs) == 0 {
			continue
		}
		w := savedWindow{active: min(max(s.Active, 0), len(s.Tabs)-1), extra: s.Extra}
		for _, t := range s.Tabs {
			if t.Page != "" {
				w.tabs = append(w.tabs, &deskTab{page: t.Page, extra: t.Extra})
				continue
			}
			w.tabs = append(w.tabs, &deskTab{layout: t.Layout, color: t.Color, extra: t.Extra})
		}
		w.opts = windowOpts{Frame: nativewin.Rect{X: s.Frame[0], Y: s.Frame[1], W: s.Frame[2], H: s.Frame[3]}, Mode: s.Mode}
		if w.opts.Frame.Empty() {
			w.opts.Frame.W, w.opts.Frame.H = newSize.X, newSize.Y
		} else {
			w.opts.Frame, w.opts.Placed = nativewin.Place(w.opts.Frame, displays)
		}
		out = append(out, w)
	}
	return out
}

// restoreWindows is the launch: it opens the windows desktop.json has, or one window with the state's open
// layout. A layout that was opened elsewhere since the desktop last ran (the state's layoutId isn't the one
// desktop.json saw last) and that no saved tab shows gets a tab in the first window, shown. A layout whose
// tab was closed doesn't: closing a tab doesn't move layoutId. Each window's shown tab gets its shell now,
// so that its charts load while the window opens. It runs before the windows' loops.
func (d *desktop) restoreWindows() {
	var one image.Point
	var oneMode, seen string
	d.prefs.View(func(p *shell.Prefs) {
		one, oneMode, seen = image.Pt(p.Window.W, p.Window.H), p.Window.Mode, p.SeenLayout
	})
	var open string
	d.state.View(func(st *state.State) { open, _ = st.OpenLayoutID() })
	saved := d.savedWindows()
	shown := false
	for _, s := range saved {
		for _, t := range s.tabs {
			shown = shown || t.layout == open
		}
	}
	if len(saved) > 0 && !shown && open != "" && open != seen {
		saved[0].tabs = append(saved[0].tabs, &deskTab{layout: open})
		saved[0].active = len(saved[0].tabs) - 1
	}
	if len(saved) == 0 {
		// The first launch, or a desktop.json from before tabs: one window at the size it had.
		if one.X <= 0 || one.Y <= 0 {
			one = firstSize
		}
		saved = []savedWindow{{opts: windowOpts{Frame: nativewin.Rect{W: one.X, H: one.Y}, Mode: oneMode}, tabs: []*deskTab{{layout: open}}}}
	}
	for _, s := range saved {
		d.addWindowWith(s.opts, s.tabs, s.active, s.extra)
	}
	d.noteSeenLayout()
	for _, w := range d.windows() {
		w.shell()
	}
	d.firstShell(open)
}

// firstShell makes sure the launch has a shell, which says what the launch has to say and holds the
// desktop's own settings: when every window shows a page, the first chart tab's is made, hidden, and
// with no chart tab at all the first window gets one on the open layout after its pages.
func (d *desktop) firstShell(open string) {
	d.mu.Lock()
	has := d.shell != nil
	wins := slices.Clone(d.wins)
	d.mu.Unlock()
	if has || len(wins) == 0 {
		return
	}
	var tab *deskTab
	for _, w := range wins {
		for _, t := range w.tabs {
			if tab == nil && !t.isPage() {
				tab = t
			}
		}
	}
	if tab == nil {
		tab = &deskTab{layout: open}
		tab.win.Store(wins[0])
		d.mu.Lock()
		wins[0].tabs = append(wins[0].tabs, tab)
		d.mu.Unlock()
	}
	sh := d.newShell(tab)
	sh.SetHidden(true)
	d.mu.Lock()
	tab.sh, d.shell = sh, sh
	d.mu.Unlock()
	d.showThemeIn(sh)
}

// reopenWindow opens the windows desktop.json has, while none is open: a Mac whose last window was closed,
// asked by a second launch or a click on the Dock's icon. The windows' own goroutines make their shells.
// The tabs that come back this way are no longer closed tabs to reopen. It may be called on any goroutine.
func (d *desktop) reopenWindow() {
	d.reopenMu.Lock()
	defer d.reopenMu.Unlock()
	if d.quitting() || len(d.windows()) > 0 {
		return
	}
	saved := d.savedWindows()
	if len(saved) == 0 {
		d.newWindowNow(nil)
		return
	}
	d.mu.Lock()
	for _, s := range saved {
		for _, t := range s.tabs {
			if i := slices.IndexFunc(d.closed, func(c closedTab) bool {
				return c.win == nil && c.tab.layout == t.layout && c.tab.color == t.color
			}); i >= 0 {
				d.closed = slices.Delete(d.closed, i, i+1)
			}
		}
	}
	d.mu.Unlock()
	for _, s := range saved {
		d.addWindowWith(s.opts, s.tabs, s.active, s.extra)
	}
}

// noteSeenLayout keeps the state's open layout in desktop.json as the one the desktop saw last.
func (d *desktop) noteSeenLayout() {
	d.saveMu.Lock()
	defer d.saveMu.Unlock()
	d.noteSeenLayoutNow()
}

// noteSeenLayoutNow is noteSeenLayout for a caller that holds saveMu.
func (d *desktop) noteSeenLayoutNow() {
	var open string
	d.state.View(func(st *state.State) { open, _ = st.OpenLayoutID() })
	// Only a layout that some tab shows counts as seen: one opened in the browser while the desktop runs has
	// no tab, and gets one at the next launch.
	shown := false
	d.mu.Lock()
	for _, w := range d.wins {
		for _, t := range w.tabs {
			shown = shown || t.layout == open
		}
	}
	d.mu.Unlock()
	if !shown {
		return
	}
	d.prefs.Change(func(p *shell.Prefs) bool {
		if p.SeenLayout == open {
			return false
		}
		p.SeenLayout = open
		return true
	})
}

// addWindow makes a window with tabs, the shown one at active, and starts its loop when the others run.
func (d *desktop) addWindow(o windowOpts, tabs []*deskTab, active int) *deskWindow {
	return d.addWindowWith(o, tabs, active, nil)
}

// addWindowWith is addWindow for a window with keys of desktop.json that this build doesn't know.
func (d *desktop) addWindowWith(o windowOpts, tabs []*deskTab, active int, extra map[string]json.RawMessage) *deskWindow {
	switch o.Mode {
	case modeMaximized, modeFullscreen:
	default:
		o.Mode = modeWindowed
	}
	if o.Title == "" {
		o.Title = "TradeCraft"
	}
	w := &deskWindow{d: d, tabs: tabs, active: active, frame: o.Frame, placed: o.Placed, mode: o.Mode, extra: extra}
	// The tabs' shells may ask for a frame on any goroutine as soon as they know the window: it has its handle first.
	w.h = d.maker.New(o)
	for _, t := range tabs {
		t.win.Store(w)
	}
	d.mu.Lock()
	for _, t := range tabs {
		delete(d.moving, t)
	}
	d.wins = append(d.wins, w)
	started := d.started
	d.mu.Unlock()
	if started {
		d.startLoop(w)
	}
	return w
}

// windowClosed is what follows a window that the user closed: its tabs' shells are closed, and the window is
// forgotten. The last window closing quits the app, except on a Mac, where it stays in the Dock as
// TradingView Desktop does; desktop.json keeps that window for the next launch. It is for the window's
// goroutine.
func (d *desktop) windowClosed(w *deskWindow) {
	if w.gone || d.quitting() {
		return
	}
	w.gone = true
	if w.quitQuestionOpen() {
		// The window goes with the quit's question open: the system still waits for the answer, which is no.
		w.endQuestion(closeCancelled)
	}
	d.mu.Lock()
	d.order = slices.DeleteFunc(d.order, func(x *deskWindow) bool { return x == w })
	d.wins = slices.DeleteFunc(d.wins, func(x *deskWindow) bool { return x == w })
	left := len(d.wins)
	tabs := slices.Clone(w.tabs)
	d.mu.Unlock()
	if left == 0 && d.goos != "darwin" {
		// The quit closes the shells with everything else, in order (close).
		d.mu.Lock()
		d.wins = append(d.wins, w)
		d.mu.Unlock()
		d.askToQuit()
		return
	}
	for i, t := range tabs {
		d.closeTabShell(t)
		d.rememberClosed(t, nil, i) // Reopen closed tab brings them back one by one
	}
	w.shownSh.Store(nil)
	w.pageShown.Store(false)
	d.saveWindows()
	w.dead.Store(true)
	w.pump() // what was posted to it before it closed: a tab on its way goes elsewhere
}

// closeTabShell closes a tab's shell, once.
func (d *desktop) closeTabShell(t *deskTab) {
	closePage(t)
	d.mu.Lock()
	sh := t.sh
	t.sh = nil
	if sh != nil && d.shell == sh {
		d.shell = nil
	}
	for _, w := range d.wins {
		if sh != nil && w.lastSh.Load() == sh {
			w.lastSh.Store(nil)
		}
	}
	d.mu.Unlock()
	if sh != nil {
		sh.Close()
	}
}

// gioMaker makes real windows.
type gioMaker struct{}

// gioWindow is a Gio window and the native view it has now.
type gioWindow struct {
	w      *app.Window
	opts   windowOpts
	mu     sync.Mutex
	view   app.ViewEvent
	viewed bool // it had a view once: the saved frame was set
	// destroyed is set by the window's loop at its DestroyEvent: nothing is asked of Gio's window after.
	destroyed atomic.Bool
	title     string // the title it was last given, "" for the one it was made with
	// ex shows the system's file dialog for this window (files.go); the loop gives it every event.
	ex *explorer.Explorer
}

// ChooseFile shows the system's dialog for a file with one of exts, and waits for the choice.
func (g *gioWindow) ChooseFile(exts ...string) (io.ReadCloser, error) {
	return g.ex.ChooseFile(exts...)
}

func (gioMaker) New(o windowOpts) windowHandle {
	w := new(app.Window)
	// A placed frame is in the units of nativewin (pixels on Windows), and a window is made with a size in dp.
	size := image.Pt(o.Frame.W, o.Frame.H)
	if px := nativewin.PxPerDp(); o.Placed && px > 0 {
		size = image.Pt(int(float32(size.X)/px+0.5), int(float32(size.Y)/px+0.5))
	}
	opts := []app.Option{app.Title(o.Title), app.MinSize(unit.Dp(480), unit.Dp(320)), app.Size(unit.Dp(size.X), unit.Dp(size.Y))}
	switch o.Mode {
	case modeMaximized:
		opts = append(opts, app.Maximized.Option())
	case modeFullscreen:
		opts = append(opts, app.Fullscreen.Option())
	}
	w.Option(append(opts, nativewin.Options()...)...)
	return &gioWindow{w: w, opts: o, ex: explorer.NewExplorer(w)}
}

func (g *gioWindow) Invalidate() { g.w.Invalidate() }

// Perform asks Gio from another goroutine: Gio runs an action on the main thread and waits for it, and
// outside a frame, view or stage event that may deadlock with the window's goroutine. On Wayland a raise
// does nothing.
//
// A window that was destroyed is asked nothing: Gio would keep the goroutine waiting for it for good.
func (g *gioWindow) Perform(a system.Action) {
	if g.destroyed.Load() {
		return
	}
	go g.w.Perform(a)
}

// Minimized is whether the window is in the Dock or the task bar. It is for the window's goroutine.
func (g *gioWindow) Minimized() bool {
	g.mu.Lock()
	v := g.view
	g.mu.Unlock()
	return v != nil && nativewin.Minimized(v)
}

func (g *gioWindow) Close() { g.Perform(system.ActionClose) }

// SetTitle gives the window another title. It is for the window's goroutine. On a Mac and on Windows the
// title is set natively and nothing else of the window changes (nativewin.SetTitle); elsewhere Gio sets it,
// asked from another goroutine as Perform is. A window without a view yet gets the title when it has one.
func (g *gioWindow) SetTitle(title string) {
	g.mu.Lock()
	g.title = title
	v := g.view
	g.mu.Unlock()
	if v == nil {
		return
	}
	if !nativewin.SetTitle(v, title) && !g.destroyed.Load() {
		go g.w.Option(app.Title(title))
	}
}

// Front brings the window where the user sees it: natively on a Mac and on Windows, where a minimised or
// hidden window comes back; elsewhere through Gio's raise.
func (g *gioWindow) Front() {
	g.mu.Lock()
	v := g.view
	g.mu.Unlock()
	if v == nil || !nativewin.Front(v) {
		g.Perform(system.ActionRaise)
	}
}

// clearView forgets the native view: Gio has let it go.
func (g *gioWindow) clearView() {
	g.mu.Lock()
	old := g.view
	g.view = nil
	g.mu.Unlock()
	if old != nil {
		nativewin.Forget(old)
	}
}

func (g *gioWindow) native() app.ViewEvent {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.view
}

func (g *gioWindow) Frame() (nativewin.Rect, bool) {
	if v := g.native(); v != nil {
		return nativewin.Frame(v)
	}
	return nativewin.Rect{}, false
}

func (g *gioWindow) SetFrame(r nativewin.Rect) bool {
	if v := g.native(); v != nil {
		return nativewin.SetFrame(v, r)
	}
	return false
}

// setView takes the window's new native view, and puts a window that was saved with a place there the first
// time it has one.
func (g *gioWindow) setView(v app.ViewEvent) {
	g.mu.Lock()
	first := !g.viewed
	g.viewed = true
	if old := g.view; old != nil {
		nativewin.Forget(old)
	}
	g.view = v
	title := g.title
	g.mu.Unlock()
	if title != "" {
		g.SetTitle(title)
	}
	if first && g.opts.Placed && g.opts.Mode == modeWindowed {
		nativewin.SetFrame(v, g.opts.Frame)
	}
}

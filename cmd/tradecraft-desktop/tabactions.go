package main

import (
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/tabs"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// What tabs do (stage 3, PR 11): new, close, reopen, move, drag out and their menu. Everything here runs on
// the goroutine of the window it changes; what concerns another window is posted to it.

// closedTab is a tab that was closed in this run, for Reopen closed tab.
type closedTab struct {
	tab   *deskTab    // without its shell
	win   *deskWindow // where it was
	index int
}

// closedMost is how many closed tabs are remembered (P).
const closedMost = 25

// label is the tab's title and whether its layout has unsaved changes, read from the state when it changed.
// The title is TradingView Desktop's (35.5): the active chart's symbol, then its price and change, then
// "/ " and the layout's name. The symbol is the state's; the price is the desktop's quote of it (tabquotes.go).
func (d *desktop) label(t *deskTab) (string, bool) {
	if t.isPage() {
		// A page's tab has its page's title, and its address until the page is made.
		t.title, t.name, t.sym, t.symFull, t.unsaved = t.page, t.page, "", "", false
		if t.pt.pg != nil {
			t.title = t.pt.pg.Title()
			t.name = t.title
		}
		return t.title, false
	}
	gen := d.stateGen.Load() + 1
	if t.labelGen == gen && t.labelFor == t.layout {
		return t.title, t.unsaved
	}
	was := t.symFull
	d.state.View(func(st *state.State) {
		o := layouts.OpenOf(st, t.layout)
		t.name, t.unsaved = o.Name, o.Unsaved && !o.Autosave
		t.sym, t.symFull = "", activeSymbol(o)
		t.replays = savedReplay(o)
		if t.symFull != "" {
			t.sym = shell.TabSymbol(t.symFull)
		}
		t.title = t.name
		if t.sym != "" {
			t.title = t.sym + " / " + t.name
		}
	})
	t.labelGen, t.labelFor = gen, t.layout
	if t.symFull != was {
		d.pokeQuotes() // the new symbol's price is asked for soon
	}
	return t.title, t.unsaved
}

// savedReplay is whether layout o has a replay saved that cuts its active chart.
func savedReplay(o layouts.Open) bool {
	r := o.Replay
	if r == nil || r.At == nil {
		return false
	}
	chart := 0
	if r.Chart != nil {
		chart = *r.Chart
	}
	return r.Mode != nil && *r.Mode == "all" || chart == o.Active
}

// activeSymbol is the symbol of layout o's active chart, "" for none.
func activeSymbol(o layouts.Open) string {
	if o.Active < len(o.Panes) && o.Panes[o.Active].Symbol != nil {
		return *o.Panes[o.Active].Symbol
	}
	return ""
}

// tabLook is a tab as the strip draws it: the title's parts, with the price the desktop's last quote request
// brought for its symbol (tabquotes.go). In a replay the price is the close of the bar the replay is cut at
// and there is no change, so that the tab shows nothing from after the replay's moment.
func (d *desktop) tabLook(t *deskTab) tabs.Tab {
	title, unsaved := d.label(t)
	if t.isPage() {
		return tabs.Tab{Title: title, Name: title}
	}
	out := tabs.Tab{Title: title, Unsaved: unsaved, Color: tabs.TagColor(t.color), Symbol: t.sym, Name: t.name}
	if t.sh != nil {
		if price, ok := t.sh.TabReplayPrice(); ok {
			out.Price = price
			return out
		}
		if t.sh.InReplay() {
			return out // the cut isn't known yet (loading): the live price would be a lie
		}
	} else if t.replays {
		return out // no shell to say, and the saved replay cuts the chart
	}
	if q := d.tabQuote.Load(); q != nil {
		if p, ok := (*q)[t.symFull]; ok {
			out.Price, out.Change, out.Dir = p.Price, p.Change, p.Dir
		}
	}
	return out
}

// tabMenuColours are the tab menu's row under the pointer and its lines in the dark theme, #2e2e2e and #4a4a4a
// (35.5); zero, the theme's own, in the light theme, which wasn't measured.
func tabMenuColours(th *kit.Theme) (hover, line color.NRGBA) {
	if th.Name == theme.Light.Name {
		return color.NRGBA{}, color.NRGBA{}
	}
	return theme.Hex("#2e2e2e"), theme.Hex("#4a4a4a")
}

// stripTabs is the window's tabs as the strip draws them.
func (w *deskWindow) stripTabs() []tabs.Tab {
	out := make([]tabs.Tab, len(w.tabs))
	for i, t := range w.tabs {
		out[i] = w.d.tabLook(t)
	}
	return out
}

// layoutStrip draws the tab strip across the window's top and does what the user did on it. It returns the
// strip's height in px.
func (w *deskWindow) layoutStrip(gtx layout.Context, th *kit.Theme) int {
	h := gtx.Dp(tabs.Height)
	sgtx := gtx
	sgtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
	in := w.insets
	if w.mode == modeFullscreen {
		in.Left = 0 // the traffic lights are gone
	}
	w.strip.Maximized = w.mode == modeMaximized
	if w.host.Modal() {
		sgtx = sgtx.Disabled() // under the window's question the strip takes no click, as the shell takes none
	}
	w.menu.Hover, w.menu.Line = tabMenuColours(th)
	for _, e := range w.strip.Layout(sgtx, th, w.stripTabs(), w.active, in) {
		w.stripEvent(gtx, e)
	}
	w.stripPx.Store(int32(h))
	return h
}

func (w *deskWindow) stripEvent(gtx layout.Context, e tabs.StripEvent) {
	switch e.Kind {
	case tabs.Select:
		w.show(e.Index)
	case tabs.Close:
		w.closeTab(e.Index)
	case tabs.New:
		w.newTab()
	case tabs.Move:
		w.moveTab(e.Index, e.To)
	case tabs.DragOut:
		w.dragOut(e.Index, e.At, gtx.Metric.PxPerDp)
	case tabs.Menu:
		w.openTabMenu(e.Index, e.At)
	case tabs.Minimize:
		w.h.Perform(system.ActionMinimize)
	case tabs.Maximize:
		if w.mode == modeMaximized {
			w.h.Perform(system.ActionUnmaximize)
		} else {
			w.h.Perform(system.ActionMaximize)
		}
	case tabs.CloseWindow:
		w.requestClose()
	}
}

// setTabs replaces the window's tabs and keeps shown, one of them, the shown tab.
// leaving is the tabs this takes out for another window: they are moving ones from the same moment on, so that
// what is told to every shell meanwhile reaches theirs.
func (w *deskWindow) setTabs(ts []*deskTab, shown *deskTab, leaving ...*deskTab) {
	w.d.mu.Lock()
	for _, t := range leaving {
		w.d.moving[t] = struct{}{}
	}
	w.tabs = ts
	w.active = max(slices.Index(ts, shown), 0)
	w.d.mu.Unlock()
}

// insertTab puts t at place i and shows it.
func (w *deskWindow) insertTab(t *deskTab, i int) {
	if w.gone || w.d.quitting() {
		w.d.rehome(t, w) // the window closed before the tab arrived
		return
	}
	i = min(max(i, 0), len(w.tabs))
	old := w.shown()
	t.win.Store(w)
	w.d.mu.Lock()
	delete(w.d.moving, t)
	w.d.mu.Unlock()
	w.setTabs(slices.Insert(slices.Clone(w.tabs), i, t), old)
	w.show(i)
}

// send posts t to window to, which puts it at place i. Until it arrives it is one of the moving tabs, whose
// shells a quit still closes.
func (d *desktop) send(t *deskTab, to *deskWindow, i int) {
	d.mu.Lock()
	d.moving[t] = struct{}{}
	d.mu.Unlock()
	to.post(func() { to.insertTab(t, i) })
}

// rehome finds a tab whose window closed before it arrived another window: the one that has the keyboard.
// With none, or while the app quits, the tab is closed, and stays among the closed tabs to reopen.
func (d *desktop) rehome(t *deskTab, not *deskWindow) {
	if target := d.focused(); target != nil && target != not && !d.quitting() {
		d.send(t, target, 1<<30)
		return
	}
	if d.quitting() {
		return // close closes the moving tabs' shells with the others
	}
	d.mu.Lock()
	delete(d.moving, t)
	d.mu.Unlock()
	d.closeTabShell(t)
	d.rememberClosed(t, nil, 0)
}

// syncLayout takes tab i's layout from its shell, which a first layout was just made for.
func (w *deskWindow) syncLayout(t *deskTab) {
	if t == nil || t.sh == nil {
		return
	}
	if id := t.sh.LayoutID(); id != t.layout {
		w.d.mu.Lock()
		t.layout = id
		w.d.mu.Unlock()
	}
}

// showTitle gives the window the shown tab's layout's name as its title, when that changed: what the Mac's
// Window menu and the task bar list it by.
func (w *deskWindow) showTitle(t *deskTab) {
	w.d.label(t)
	title := t.name
	if title == "" {
		title = "TradeCraft"
	}
	if title != w.title {
		w.title = title
		w.h.SetTitle(title)
	}
}

// removeTab takes tab i out of the window without closing its shell, and returns it. The tab after it is
// shown when it was the shown one, else the one before (P).
//
// A tab that moves goes to another window, and is one of the moving tabs until it is there (addWindow, insertTab).
// One that doesn't is being closed.
func (w *deskWindow) removeTab(i int, moves bool) *deskTab {
	t := w.tabs[i]
	shown := w.shown()
	rest := slices.Delete(slices.Clone(w.tabs), i, i+1)
	if shown == t && len(rest) > 0 {
		shown = rest[min(i, len(rest)-1)]
	}
	var leaving []*deskTab
	if moves {
		leaving = []*deskTab{t}
	}
	w.setTabs(rest, shown, leaving...)
	t.win.Store(nil)
	if len(rest) > 0 {
		w.show(w.active)
	}
	return t
}

// newTab opens a tab on a new Unnamed layout with one chart of the shown tab's active chart's symbol and
// interval (decision 14), after the last tab: ⌘T and the + button. One update of the state.
func (w *deskWindow) newTab() {
	from := w.shown()
	if from != nil && from.isPage() {
		// From a page's tab: of the last chart tab's symbol, or of the open layout's.
		id := ""
		if sh := w.chartShell(); sh != nil {
			id = sh.NewTabLayout()
			w.syncLayout(w.lastChart)
		} else {
			id = w.d.newLayout()
		}
		w.insertTab(&deskTab{layout: id}, len(w.tabs))
		return
	}
	sh := w.shell()
	if sh == nil {
		return
	}
	id := sh.NewTabLayout()
	w.syncLayout(from) // a state without layouts got one for the tab that was there
	w.insertTab(&deskTab{layout: id}, len(w.tabs))
}

// duplicateTab opens a second tab on tab i's layout, after it, with its colour tag: TradingView Desktop's
// Duplicate tab. Both show the same charts, and each sees the other's changes.
func (w *deskWindow) duplicateTab(i int) {
	if i < 0 || i >= len(w.tabs) {
		return
	}
	t := w.tabs[i]
	if t.isPage() {
		w.insertTab(&deskTab{page: t.page}, i+1)
		return
	}
	if t.layout == "" {
		// A state without layouts: its charts become a layout first, so that the two tabs are on the same
		// one and neither is left to bind to whatever layout is opened next.
		if t.sh == nil {
			return // only a shown tab can be on no layout
		}
		t.sh.EnsureLayout()
		w.syncLayout(t)
	}
	w.insertTab(&deskTab{layout: t.layout, color: t.color}, i+1)
}

// closeTab closes tab i: ⌘W closes the shown one. A tab whose layout has unsaved changes that no other tab
// shows asks first (closequestion.go).
func (w *deskWindow) closeTab(i int) {
	if i < 0 || i >= len(w.tabs) {
		return
	}
	if t := w.tabs[i]; w.d.unsavedAlone(t) {
		w.askClose(t)
		return
	} else if w.asksAboutEditor(t) {
		return
	}
	w.closeTabNow(i)
}

// closeTabNow closes tab i without asking. The window's last tab closes the window.
func (w *deskWindow) closeTabNow(i int) {
	if i < 0 || i >= len(w.tabs) {
		return
	}
	if len(w.tabs) == 1 {
		w.closeWindow()
		return
	}
	t := w.removeTab(i, false)
	w.d.closeTabShell(t)
	w.d.rememberClosed(t, w, i)
	w.d.saveWindows()
}

// closeWindow closes the window with its tabs.
func (w *deskWindow) closeWindow() {
	// A pointer that the charts hid (picking a replay's start, the Dot, the Eraser) is shown again by a frame
	// before the window goes. A window that draws no frame (minimised, covered) goes at once.
	sh := w.shell()
	if sh != nil && !w.closeAfterFrame && !w.h.Minimized() && w.d.visibleView(w.view.Load()) && sh.PrepareClose() {
		w.closeAfterFrame = true
		w.h.Invalidate()
		return
	}
	w.closeNow()
}

// closeNow closes the window without another frame.
func (w *deskWindow) closeNow() {
	w.d.windowClosed(w)
	w.h.Close()
}

// moveTab puts tab from at place to: a drag along the strip.
func (w *deskWindow) moveTab(from, to int) {
	if from < 0 || from >= len(w.tabs) || to < 0 || to >= len(w.tabs) || from == to {
		return
	}
	shown := w.shown()
	ts := slices.Clone(w.tabs)
	t := ts[from]
	ts = slices.Delete(ts, from, from+1)
	ts = slices.Insert(ts, to, t)
	w.setTabs(ts, shown)
	w.d.saveWindows()
}

// detachTab moves tab i to a window of its own, 34 points right of and below this one, as TradingView
// Desktop places a window opened from another (section 22.2).
func (w *deskWindow) detachTab(i int) {
	if i < 0 || i >= len(w.tabs) || len(w.tabs) < 2 {
		return
	}
	t := w.removeTab(i, true)
	w.d.addWindow(w.d.optsBeside(w), []*deskTab{t}, 0)
	w.d.saveWindows()
}

// optsBeside is a new window's frame and mode beside from: its size, one strip's height right of and below
// it; without from, or where windows can't be placed, a window of the default size.
func (d *desktop) optsBeside(from *deskWindow) windowOpts {
	o := windowOpts{Frame: nativewin.Rect{W: newSize.X, H: newSize.Y}}
	if from == nil {
		return o
	}
	if from.frame.W > 0 && from.frame.H > 0 {
		o.Frame.W, o.Frame.H = from.frame.W, from.frame.H
	}
	if from.placed {
		step := d.units(nativewin.StripHeight)
		o.Frame.X, o.Frame.Y, o.Placed = from.frame.X+step, from.frame.Y+step, true
	}
	return o
}

// dragOut is tab i let go at px of the window, outside its strip: on another window's strip it moves there;
// anywhere else it gets a window of its own there, or this window moves there when it is its only tab.
// Where a window's place isn't known (Linux) it gets a window that the system places.
func (w *deskWindow) dragOut(i int, at image.Point, pxPerDp float32) {
	if i < 0 || i >= len(w.tabs) {
		return
	}
	if !w.placed {
		w.detachTab(i)
		return
	}
	scale := pxPerDp
	if w.d.goos == "windows" || scale <= 0 {
		scale = 1 // a frame is in the virtual screen's pixels there
	}
	sx, sy := w.frame.X+int(float32(at.X)/scale), w.frame.Y+int(float32(at.Y)/scale)
	if target := w.d.windowAtStrip(sx, sy, w); target != nil {
		last := len(w.tabs) == 1
		var t *deskTab
		if last {
			t = w.tabs[0]
			w.setTabs(nil, nil, t)
			w.shownSh.Store(nil)
			t.win.Store(nil)
		} else {
			t = w.removeTab(i, true)
		}
		w.d.send(t, target, 1<<30)
		if last {
			w.closeWindow()
		}
		w.d.saveWindows()
		return
	}
	// The tab's strip comes under the pointer.
	frame := nativewin.Rect{X: sx - w.d.units(nativewin.LightsWidth+60), Y: sy - w.d.units(nativewin.StripHeight)/2, W: w.frame.W, H: w.frame.H}
	if len(w.tabs) == 1 {
		w.h.SetFrame(frame)
		return
	}
	t := w.removeTab(i, true)
	w.d.addWindow(windowOpts{Frame: frame, Placed: true}, []*deskTab{t}, 0)
	w.d.saveWindows()
}

// unit is how many of a frame's units a dp is: 1 on a Mac, whose frames are in points, and the system's
// scale on Windows, whose frames are in pixels.
func (d *desktop) unit() float32 {
	if d.goos != "windows" {
		return 1
	}
	return max(nativewin.PxPerDp(), 1)
}

// units is dp in a frame's units.
func (d *desktop) units(dp int) int { return int(float32(dp)*d.unit() + 0.5) }

// windowAtStrip is the window, other than not, whose tab strip the screen point (x, y) is on, as the user
// sees it: a minimised window has no strip to drop on, and a window in front of the point hides what is
// under it. Which window is in front is taken from the order they last had the keyboard in. A point on
// another window's content, or on not, is on no strip.
func (d *desktop) windowAtStrip(x, y int, not *deskWindow) *deskWindow {
	d.mu.Lock()
	defer d.mu.Unlock()
	strip := d.units(nativewin.StripHeight)
	front := slices.Clone(d.order)
	for _, w := range d.wins { // the windows that never had the keyboard are behind the others
		if !slices.Contains(front, w) {
			front = append(front, w)
		}
	}
	for _, w := range front {
		if !w.placed || w.minimized || !slices.Contains(d.wins, w) {
			continue
		}
		if x < w.frame.X || x >= w.frame.X+w.frame.W || y < w.frame.Y || y >= w.frame.Y+w.frame.H {
			continue
		}
		if w != not && y < w.frame.Y+strip {
			return w
		}
		return nil // the front-most window under the point, and the point isn't on its strip
	}
	return nil
}

// rememberClosed keeps a closed tab for Reopen closed tab.
func (d *desktop) rememberClosed(t *deskTab, w *deskWindow, i int) {
	d.mu.Lock()
	d.closed = append(d.closed, closedTab{tab: &deskTab{layout: t.layout, color: t.color, page: t.page, extra: t.extra}, win: w, index: i})
	if len(d.closed) > closedMost {
		d.closed = d.closed[len(d.closed)-closedMost:]
	}
	d.mu.Unlock()
}

// canReopen is whether a tab was closed in this run and not reopened. It may be called on any goroutine.
func (d *desktop) canReopen() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.closed) > 0
}

// reopenTab opens the tab closed last again, on its layout, where it was: in its window at its place while
// that window is open, else at the end of the focused window, else in a window of its own (⇧⌘T). It may be
// called on any goroutine.
func (d *desktop) reopenTab() {
	d.mu.Lock()
	if len(d.closed) == 0 || d.quit.Load() {
		d.mu.Unlock()
		return
	}
	c := d.closed[len(d.closed)-1]
	d.closed = d.closed[:len(d.closed)-1]
	target, index := c.win, c.index
	if !slices.Contains(d.wins, target) {
		target, index = nil, 1<<30
		if d.focus != nil && slices.Contains(d.wins, d.focus) {
			target = d.focus
		} else if len(d.wins) > 0 {
			target = d.wins[0]
		}
	}
	d.mu.Unlock()
	if target == nil {
		d.reopenMu.Lock()
		d.addWindow(d.optsBeside(nil), []*deskTab{c.tab}, 0)
		d.reopenMu.Unlock()
		d.saveWindows()
		return
	}
	d.send(c.tab, target, index)
}

// newWindow opens a window with one new tab (⌘N), beside from. It is for from's goroutine; without windows
// (a Mac whose last window was closed) any goroutine may call it with nil.
func (d *desktop) newWindow(from *deskWindow) {
	if from == nil {
		// With no window open a reopen may be under way (the Dock, a second launch): one at a time.
		d.reopenMu.Lock()
		defer d.reopenMu.Unlock()
	}
	d.newWindowNow(from)
}

// newWindowNow is newWindow for a caller that holds reopenMu when from is nil.
func (d *desktop) newWindowNow(from *deskWindow) {
	if d.quitting() {
		return
	}
	var id string
	if sh := d.shellOf(from); sh != nil {
		id = sh.NewTabLayout()
	} else {
		id = d.newLayout()
	}
	d.addWindow(d.optsBeside(from), []*deskTab{{layout: id}}, 0)
	d.saveWindows()
}

func (d *desktop) shellOf(w *deskWindow) *shell.Shell {
	if w == nil {
		return nil
	}
	return w.shell()
}

// newLayout makes a new tab's layout when no tab is there to make it: an Unnamed layout of one chart of the
// open layout's active chart's symbol and interval. One update.
func (d *desktop) newLayout() string {
	var id string
	now := time.Now()
	d.state.Update(shell.Origin, func(st *state.State) {
		if !st.HasLayouts() {
			layouts.Ensure(st, now)
		}
		var p state.Pane
		if o := layouts.OpenOf(st, ""); o.Active < len(o.Panes) {
			p.Symbol, p.TF = o.Panes[o.Active].Symbol, o.Panes[o.Active].TF
		}
		grid, active := "s", 0
		id = layouts.Create(st, state.Layout{Grid: &grid, Panes: []state.Pane{p}, Active: &active}, "", now)
	})
	return id
}

// The tab menu's rows before its colour tags (TradingView Desktop's, without what TradeCraft hasn't built:
// section 22.2).
const (
	menuDuplicate = iota
	menuDetach
	_ // a line
	menuClose
	menuCloseOthers
	menuCloseRight
	menuLinking // the header "Tab linking"
	menuFirstTag
)

// openTabMenu opens tab i's menu at px of the window.
func (w *deskWindow) openTabMenu(i int, at image.Point) {
	if i < 0 || i >= len(w.tabs) {
		return
	}
	w.menuTab = w.tabs[i]
	w.menu.Context = true
	w.menu.MinWidth = unit.Dp(240)
	w.menu.Items = w.tabMenuItems(i)
	w.menu.OpenAt(&w.host, image.Rectangle{Min: at, Max: at})
}

func (w *deskWindow) tabMenuItems(i int) []kit.MenuItem {
	t := w.tabs[i]
	items := []kit.MenuItem{
		{Label: "Duplicate tab", Keys: kit.Shortcut{Mods: key.ModShortcut, Key: "U"}},
		{Label: "Detach tab", Disabled: len(w.tabs) < 2},
		{},
		{Label: "Close", Keys: kit.Shortcut{Mods: key.ModShortcut, Key: "W"}},
		{Label: "Close other tabs", Disabled: len(w.tabs) < 2},
		{Label: "Close tabs to the right", Disabled: i >= len(w.tabs)-1},
		{Header: "Tab linking"},
	}
	if t.isPage() {
		return items[:6] // a page follows no other tab: no colour tag
	}
	for _, tag := range tabs.Tags {
		items = append(items, kit.MenuItem{Label: tag.Name, Swatch: tag.Color, Checked: t.color == tag.Name})
	}
	return append(items, w.linkSwitchItems(t)...)
}

// tabMenuEvents does what was picked in the tab menu.
func (w *deskWindow) tabMenuEvents(gtx layout.Context) {
	t := w.menuTab
	if row, ok := w.menu.Toggled(gtx); ok && t != nil {
		if i := slices.Index(w.tabs, t); i >= 0 { // else it is another window's by now
			w.toggleLinkSwitch(t, row-menuFirstTag-len(tabs.Tags))
			w.menu.Items = w.tabMenuItems(i)
		}
	}
	row, ok := w.menu.Picked(gtx)
	if !ok || t == nil {
		return
	}
	i := slices.Index(w.tabs, t)
	if i < 0 {
		return
	}
	switch {
	case row == menuDuplicate:
		w.duplicateTab(i)
	case row == menuDetach:
		w.detachTab(i)
	case row == menuClose:
		w.closeTab(i)
	case row == menuCloseOthers:
		w.closeSaved(func(o *deskTab, _ int) bool { return o != t })
	case row == menuCloseRight:
		w.closeSaved(func(_ *deskTab, k int) bool { return k > slices.Index(w.tabs, t) })
	case row >= menuFirstTag && row < menuFirstTag+len(tabs.Tags):
		w.setTabColor(t, tabs.Tags[row-menuFirstTag].Name)
	}
}

// setTabColor gives the tab the colour tag called name, or takes it off when it has that one: a click on a
// tab's own colour unlinks it, as in TradingView Desktop. A colour used for the first time follows the
// symbol and nothing else, its default there (section 22.2).
func (w *deskWindow) setTabColor(t *deskTab, name string) {
	if t.color == name {
		name = ""
	}
	w.d.mu.Lock()
	t.color = name
	w.d.mu.Unlock()
	if name != "" {
		w.d.prefs.Change(func(p *shell.Prefs) bool {
			if _, ok := p.Links[name]; ok {
				return false
			}
			if p.Links == nil {
				p.Links = map[string]shell.LinkPrefs{}
			}
			p.Links[name] = shell.LinkPrefs{Symbol: true}
			return true
		})
	}
	w.d.tabColorChanged(t)
	w.d.saveWindows()
}

// readKeys reads the tabs' keys: ⌘W closes the shown tab and ⌘U duplicates it. Off the Mac, where no menu
// bar has them, Ctrl+T, Ctrl+N and Ctrl+Shift+T are New tab, New window and Reopen closed tab too.
func (w *deskWindow) readKeys(gtx layout.Context) {
	// The handler has an area of its own with nothing in it: one at the window's root would be the root of
	// everything laid out after it.
	area := clip.Rect(image.Rectangle{}).Push(gtx.Ops)
	event.Op(gtx.Ops, w)
	area.Pop()
	fs := []event.Filter{
		key.Filter{Name: "W", Required: key.ModShortcut},
		key.Filter{Name: "U", Required: key.ModShortcut},
	}
	if w.host.Any() {
		// The window's own menu or question is open: Esc is its, not the shell's under it, which reads Esc
		// first otherwise.
		fs = append(fs, key.Filter{Name: key.NameEscape})
	}
	if w.d.goos != "darwin" {
		fs = append(fs,
			key.Filter{Name: "T", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "N", Required: key.ModShortcut})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == key.NameEscape:
			w.host.CloseAll()
		case w.host.Modal():
			// the question is open: the tabs' keys wait
		case e.Name == "W":
			w.closeTab(w.active)
		case e.Name == "U":
			w.duplicateTab(w.active)
		case e.Name == "T" && e.Modifiers.Contain(key.ModShift):
			w.d.reopenTab()
		case e.Name == "T":
			w.newTab()
		case e.Name == "N":
			w.d.newWindow(w)
		}
		if w.gone {
			return
		}
	}
}

// layoutOver draws what is over the window's content: the tab menu.
func (w *deskWindow) layoutOver(gtx layout.Context, th *kit.Theme) {
	over := *th
	over.Host = &w.host
	w.ask.th = &over
	w.host.GOOS = w.d.goos
	w.host.Layout(gtx, &over)
}

// offset is op.Offset pushed, for a deferred Pop.
func offset(gtx layout.Context, p image.Point) op.TransformStack { return op.Offset(p).Push(gtx.Ops) }

// linkSwitches is the four switches of a colour's group, in TradingView Desktop's order (section 22.2).
var linkSwitches = []struct {
	label string
	field func(*shell.LinkPrefs) *bool
}{
	{"Symbol", func(l *shell.LinkPrefs) *bool { return &l.Symbol }},
	{"Interval", func(l *shell.LinkPrefs) *bool { return &l.Interval }},
	{"Time", func(l *shell.LinkPrefs) *bool { return &l.Time }},
	{"Date range", func(l *shell.LinkPrefs) *bool { return &l.DateRange }},
}

// linkSwitchItems is the tab menu's rows after the colours: what the tab's colour's group follows. A tab
// without a tag has none.
func (w *deskWindow) linkSwitchItems(t *deskTab) []kit.MenuItem {
	if t.color == "" {
		return nil
	}
	var on shell.LinkPrefs
	w.d.prefs.View(func(p *shell.Prefs) { on = p.Links[t.color] })
	items := []kit.MenuItem{{}}
	for _, sw := range linkSwitches {
		items = append(items, kit.MenuItem{Label: sw.label, Trailing: kit.TrailingSwitch, On: *sw.field(&on)})
	}
	return items
}

// toggleLinkSwitch turns switch i of the tab's colour's group, counted from the line before them. It is the
// group's: every tab of the colour follows it.
func (w *deskWindow) toggleLinkSwitch(t *deskTab, i int) {
	i-- // the line
	if t.color == "" || i < 0 || i >= len(linkSwitches) {
		return
	}
	w.d.prefs.Change(func(p *shell.Prefs) bool {
		if p.Links == nil {
			p.Links = map[string]shell.LinkPrefs{}
		}
		l := p.Links[t.color]
		f := linkSwitches[i].field(&l)
		*f = !*f
		p.Links[t.color] = l
		return true
	})
}

// tabColorChanged tells the tab's shell its colour tag.
func (d *desktop) tabColorChanged(t *deskTab) {
	if t.sh != nil {
		t.sh.SetLinkColor(t.color)
	}
}

// closeSaved closes the tabs that which names, from the last to the first, but those that would ask before
// they close: a tab with unsaved changes stays, to be closed on its own with its question (P: TradingView
// Desktop asks once for all of them, with "Close all").
func (w *deskWindow) closeSaved(which func(t *deskTab, i int) bool) {
	for i := len(w.tabs) - 1; i >= 0; i-- {
		if i < len(w.tabs) && which(w.tabs[i], i) && !w.d.unsavedAlone(w.tabs[i]) {
			w.closeTabNow(i)
		}
	}
}

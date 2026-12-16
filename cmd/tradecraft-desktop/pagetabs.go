package main

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/server"
	"tradecraft/internal/state"
)

// A tab of the strip holds a layout's charts, with a shell, or a page (internal/desktop/pages): the
// screener, a heatmap, News Flow, a symbol's financials. A page's tab has its address in place of a layout
// id ("page" in desktop.json), the page's title in the strip, no unsaved changes and no colour tag. Its
// page is made when the tab is first shown, and is laid out only while it is shown. The page's market
// source and its theme are the process's. Everything here runs on the goroutine of the tab's window.

// pageTab is what a page's tab keeps beside its address.
type pageTab struct {
	pg   pages.Page
	th   *kit.Theme     // the page's theme, on a shaper and a host of its own: another window may lay out a shell meanwhile
	ops  []pages.EditOp // the Edit menu's commands for the page's next frame (menu.go)
	host kit.Host       // the page's menus and dialogs
}

// isPage is whether t shows a page.
func (t *deskTab) isPage() bool { return t.page != "" }

// openPage opens the page at addr in the window of tab from, which asked: in a new tab after from, shown,
// or in the tab of that window that shows the address already. It may be called on any goroutine.
func (d *desktop) openPage(from *deskTab, addr string) {
	w := from.win.Load()
	if w == nil {
		return
	}
	addr = pages.Clean(addr)
	w.post(func() {
		if w.gone {
			return
		}
		for i, t := range w.tabs {
			if t.page == addr {
				w.show(i)
				return
			}
		}
		at := len(w.tabs)
		for i, t := range w.tabs {
			if t == from {
				at = i + 1
			}
		}
		w.insertTab(&deskTab{page: addr}, at)
	})
}

// themeTokens is the theme the process shows: the one the follower set, else the state's.
func (d *desktop) themeTokens() theme.Tokens {
	d.mu.Lock()
	name := d.themeShown
	d.mu.Unlock()
	if name == "" {
		d.state.View(func(st *state.State) {
			if st.Settings != nil && st.Settings.Theme != nil {
				name = *st.Settings.Theme
			}
		})
	}
	if tk, ok := theme.ByName(name); ok {
		return tk
	}
	return theme.Dark
}

// pageOf is tab t's page, made now if the tab wasn't shown before.
func (w *deskWindow) pageOf(t *deskTab) pages.Page {
	if t.pt.th == nil {
		t.pt.th = kit.NewTheme(w.d.themeTokens(), text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
		t.pt.th.Host = &t.pt.host
	}
	if t.pt.pg == nil {
		t.pt.pg = pages.Open(w.d.pageEnv(t), t.page)
	}
	return t.pt.pg
}

// pageEnv is what tab t's page gets: the process's market source, and the tab's own window for what it opens.
func (d *desktop) pageEnv(t *deskTab) pages.Env {
	env := pages.Env{
		Theme: t.pt.th, Now: time.Now, OpenURL: server.OpenBrowser,
		Open: func(symbol string) { d.showOnChartTab(t, symbol) },
		Go:   func(addr string) { d.pageGo(t, addr) },
		// In the shown chart tab of the window that has the keyboard, when there is one: a tab out of sight
		// would show it when it comes back.
		Notify: func(text string) { d.toastFocused(text, kit.Info) },
		Wake: func() {
			if w := t.win.Load(); w != nil {
				w.h.Invalidate()
			}
		},
		// A page's tab has no shell: what it keeps (the screener's saved screens) is the process's state.
		View:   d.state.View,
		Update: func(fn func(*state.State)) { d.state.Update(shell.Origin, fn) },
	}
	if d.srv != nil {
		env.Market = d.market()
	}
	return env
}

// closePage ends tab t's page, if one was made.
func closePage(t *deskTab) {
	if t.pt.pg != nil {
		t.pt.pg.Close()
		t.pt.pg = nil
	}
}

// pageGo is a page's Env.Go: the chart's address shows the last chart tab used, and another address
// replaces the page in its tab.
func (d *desktop) pageGo(t *deskTab, addr string) {
	w := t.win.Load()
	if w == nil {
		return
	}
	addr = pages.Clean(addr)
	w.post(func() {
		if w.gone {
			return
		}
		if addr == pages.ChartAddr {
			d.showOnChartTab(t, "")
			return
		}
		closePage(t)
		w.d.mu.Lock()
		t.page = addr
		w.d.mu.Unlock()
		w.d.saveWindows()
		w.h.Invalidate()
	})
}

// showOnChartTab shows the last chart tab used, with symbol on its active chart unless it is "": the last
// shown tab with charts of the window of page tab from, else of the window that had the keyboard last,
// else a new tab in from's window. It may be called on any goroutine.
func (d *desktop) showOnChartTab(from *deskTab, symbol string) {
	w := from.win.Load()
	if w == nil {
		return
	}
	w.post(func() {
		if w.gone {
			return
		}
		target, tab := w, w.lastChart
		if tab == nil || !containsTab(w.tabs, tab) {
			target, tab = nil, nil
			d.mu.Lock()
			for _, x := range d.order {
				if x != w && x.lastChart != nil {
					target, tab = x, x.lastChart
					break
				}
			}
			d.mu.Unlock()
		}
		// A new chart tab here: when there is no chart tab anywhere, and when the one that was found has
		// gone from its window by the time that window looks (closed, or moved to another).
		fresh := func() {
			w.post(func() {
				if w.gone {
					return
				}
				w.insertTab(&deskTab{layout: d.newLayout()}, len(w.tabs))
				if sh := w.shell(); sh != nil && symbol != "" {
					sh.ShowSymbol(symbol)
				}
			})
		}
		if tab == nil {
			fresh()
			return
		}
		target.post(func() {
			for i, t := range target.tabs {
				if t != tab {
					continue
				}
				target.show(i)
				if sh := target.shell(); sh != nil && symbol != "" {
					sh.ShowSymbol(symbol)
				}
				target.h.Front()
				return
			}
			fresh()
		})
		target.h.Invalidate()
	})
}

func containsTab(ts []*deskTab, t *deskTab) bool {
	for _, x := range ts {
		if x == t {
			return true
		}
	}
	return false
}

// chartShell is the shell of the window's last shown chart tab, nil when it has none or its tab went: what
// the menu bar's commands and a new tab go by while a page is shown.
func (w *deskWindow) chartShell() *shell.Shell {
	if t := w.lastChart; t != nil && containsTab(w.tabs, t) {
		return t.sh
	}
	return nil
}

// layoutPageTab lays the window out with page tab t shown: the tabs' keys and menu, the strip, and the page
// under it with its own menus over it.
func (w *deskWindow) layoutPageTab(gtx layout.Context, t *deskTab) {
	w.shownSh.Store(nil)
	w.pageShown.Store(true)
	pg := w.pageOf(t)
	th := t.pt.th
	th.Tokens = w.d.themeTokens()
	// The Edit menu's commands that came since the last frame, and which of them the page takes now.
	ed, _ := pg.(pages.Editor)
	ops := t.pt.ops
	t.pt.ops = nil
	can := uint32(0)
	if ed != nil {
		for _, op := range ops {
			if ed.CanEdit(op) {
				ed.Edit(gtx, op)
			}
		}
		for _, op := range pages.EditOps() {
			if ed.CanEdit(op) {
				can |= 1 << op
			}
		}
	}
	w.pageCan.Store(can)
	w.readKeys(gtx)
	w.tabMenuEvents(gtx)
	w.closeQuestionEvents()
	if w.gone || w.shown() != t {
		w.h.Invalidate() // a key or the menu showed another tab, or closed this one
		return
	}
	strip := w.layoutStrip(gtx, w.pageTheme(th))
	if w.gone || w.shown() != t {
		w.h.Invalidate()
		return
	}
	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, max(gtx.Constraints.Max.Y-strip, 0)))
	if w.host.Modal() {
		cgtx = cgtx.Disabled()
	}
	under := offset(gtx, image.Pt(0, strip))
	content := cgtx
	if t.pt.host.Modal() {
		content = content.Disabled()
	}
	pg.Layout(content)
	// A page whose own address changed, a symbol's page that learned its exchange, is kept at the new one.
	if a := pages.Clean(pg.Addr()); a != t.page && pages.Known(a) {
		w.d.mu.Lock()
		t.page = a
		w.d.mu.Unlock()
		w.d.saveWindows()
	}
	t.pt.host.Layout(cgtx, th)
	under.Pop()
	w.layoutOver(gtx, w.pageTheme(th))
	if w.gone || w.shown() != t {
		return
	}
	w.showTitle(t)
	if w.closeAfterFrame {
		w.closeAfterFrame = false
		w.closeNow()
	}
}

// pageTheme is what the window draws its strip and its menu with while a page is shown: the page's colours
// on the window's own shaper and host (theme).
func (w *deskWindow) pageTheme(of *kit.Theme) *kit.Theme {
	if w.th == nil {
		w.th = kit.NewTheme(of.Tokens, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
		w.th.Host = &w.host
	}
	w.th.Tokens = of.Tokens
	return w.th
}

// closePages ends every tab's page at the quit, those of tabs on their way between windows too.
func (d *desktop) closePages() {
	d.mu.Lock()
	var tabs []*deskTab
	for _, w := range d.wins {
		tabs = append(tabs, w.tabs...)
	}
	for t := range d.moving {
		tabs = append(tabs, t)
	}
	d.mu.Unlock()
	for _, t := range tabs {
		closePage(t)
	}
}

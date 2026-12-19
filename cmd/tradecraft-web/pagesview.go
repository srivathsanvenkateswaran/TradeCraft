//go:build js && wasm

package main

import (
	"sync"
	"syscall/js"
	"time"

	"gioui.org/layout"
	giotext "gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
	"tradecraft/internal/state/remote"
	"tradecraft/internal/webclient"
)

// pageView shows the page at the browser's address in place of the chart (internal/desktop/pages):
// /app/screener/ shows the screener's page, and Back returns. Opening a page is the page's first entry in
// the browser's history; the chart's own address changes replace the entry they are on, as before. While a
// page shows, the shell is hidden and asks for nothing.
type pageView struct {
	window js.Value
	router webclient.PageRouter
	client *webclient.Client
	st     *remote.Store
	sh     *shell.Shell
	wake   func()
	title  func(string)

	th    *kit.Theme
	host  kit.Host
	pg    pages.Page
	addr  string // the address pg was made for
	shelf webclient.PageShelf

	mu     sync.Mutex
	posted []func() // for the frames' goroutine
}

func newPageView(window js.Value, client *webclient.Client, path string, wake func(), title func(string)) *pageView {
	v := &pageView{window: window, client: client, wake: wake, title: title}
	v.router.Start(path)
	return v
}

// post leaves fn for the next frame, and asks for it.
func (v *pageView) post(fn func()) {
	v.mu.Lock()
	v.posted = append(v.posted, fn)
	v.mu.Unlock()
	v.wake()
}

// goTo shows the page at addr, or the chart for pages.ChartAddr: Config.OpenPage and a page's Env.Go. It
// may be called on any goroutine.
func (v *pageView) goTo(addr string) {
	v.post(func() {
		path, push := v.router.Go(addr)
		if push {
			v.shelf.Drop(webclient.PageOfPath(webclient.PagePath(addr))) // opened afresh, not by Back
			if h := v.window.Get("history"); h.Type() == js.TypeObject {
				h.Call("pushState", nil, "", path)
			}
		}
	})
}

// popped is the browser's Back or Forward: keepHistory calls it with the address it went to.
func (v *pageView) popped(path string) {
	v.post(func() { v.router.Popped(path) })
}

// chartAddress is the shell's OnAddress: the chart's path is shown while the chart is.
func (v *pageView) chartAddress(path string) {
	if v.router.ChartMoved(path) {
		showAddress(v.window, path)
	}
}

// tokens is the state's theme.
func (v *pageView) tokens() theme.Tokens {
	name := ""
	if v.st != nil {
		v.st.View(func(s *state.State) {
			if s.Settings != nil && s.Settings.Theme != nil {
				name = *s.Settings.Theme
			}
		})
	}
	if tk, ok := theme.ByName(name); ok {
		return tk
	}
	return theme.Dark
}

// layout draws the frame: the page at the router's address, or the shell. It reports whether a page was drawn.
func (v *pageView) layout(gtx layout.Context) bool {
	v.mu.Lock()
	posted := v.posted
	v.posted = nil
	v.mu.Unlock()
	for _, fn := range posted {
		fn()
	}
	addr := v.router.Page()
	if addr != v.addr {
		if v.pg != nil {
			v.shelf.Leave(v.addr, v.pg) // for Back, as it was left, to the chart or to the page before
			v.pg = nil
		}
		v.addr = addr
		v.sh.SetHidden(addr != "")
		if addr == "" && v.title != nil {
			v.title("") // the shell says its own at its next frame
		}
	}
	if addr == "" {
		return false
	}
	if v.th == nil {
		v.th = kit.NewTheme(v.tokens(), giotext.NewShaper(giotext.NoSystemFonts(), giotext.WithCollection(fonts.Collection())))
		v.th.Host = &v.host
	}
	v.th.Tokens = v.tokens()
	if v.pg == nil {
		if p, ok := v.shelf.Take(addr).(pages.Page); ok {
			v.pg = p
			setTitle(v.window, v.pg.Title())
		}
	}
	if v.pg == nil {
		v.pg = pages.Open(pages.Env{
			Theme: v.th, Market: v.client.Market(), Now: time.Now, OpenURL: openURL, Wake: v.wake,
			Go: v.goTo,
			Open: func(symbol string) {
				v.goTo(pages.ChartAddr)
				v.post(func() { v.sh.ShowSymbol(symbol) })
			},
			Notify: func(text string) { v.sh.Toast(text, kit.Info, 0) },
			View:   v.st.View,
			Update: func(fn func(*state.State)) { v.st.Update(shell.Origin, fn) },
		}, addr)
		setTitle(v.window, v.pg.Title())
	}
	content := gtx
	if v.host.Modal() {
		content = content.Disabled()
	}
	v.pg.Layout(content)
	// A page whose own address changed, a symbol's page that learned its exchange, has the new one in the
	// address bar, in the history's entry it is on: Back has no extra step.
	if a := pages.Clean(v.pg.Addr()); a != v.addr && pages.Known(a) {
		v.router.Popped(webclient.PagePath(a))
		v.addr = v.router.Page()
		showAddress(v.window, webclient.PagePath(a))
	}
	v.host.Layout(gtx, v.th)
	return true
}

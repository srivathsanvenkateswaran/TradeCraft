//go:build js && wasm

// Command tradecraft-web is TradeCraft's page for a browser: the desktop app's shell, compiled for
// GOOS=js GOARCH=wasm and drawn by Gio into the page's canvas. The server serves it at /app
// (internal/webapp, which builds it: go generate ./internal/webapp).
//
// Its data is the server's HTTP API (internal/webclient), its state the server's, of which it keeps a
// copy (internal/state/remote), and its preferences are in the browser's localStorage. The files here are
// what touches the browser: fetch.go, events.go, socket.go, prefs.go, page.go, address.go, keys.go,
// clipboard.go and gesture.go. When the page's address asks for it, bench.go measures the page and rects.go
// says where things are in it.
//
// A page runs on one thread. A callback of the browser's returns to it only when no goroutine can run,
// and nothing the browser does for the page (an answer to a fetch, a timer, a message) happens before
// that. So a callback never waits: it starts a goroutine, or sends without blocking.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"syscall/js"
	"time"

	"gioui.org/app"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
	"tradecraft/internal/state/remote"
	"tradecraft/internal/webclient"
)

// loadErrText is what the page says when the state didn't load, for loadErrToast, as today's page does.
const (
	loadErrText  = "Couldn't load your charts, lists and drawings: %v. Reload the page to try again. Changes in this tab aren't saved."
	loadErrToast = time.Minute
	// saveErrToast is how long "Couldn't save, trying again" stays, as on today's page.
	saveErrToast = 8 * time.Second
)

func main() {
	keepUploadBuffer(js.Global())
	go run()
	app.Main()
}

// run is the page: it asks the server for the state, makes the shell and lays it out in every frame.
// The loader page shows until the first chart does.
func run() {
	id := clientID()
	present := webclient.NewPresence(nil, nil)
	client := &webclient.Client{Fetch: fetcher{id: id}, Dial: dial, Now: present.Now, ClientID: id}
	w := new(app.Window)
	nav := js.Global().Get("navigator")
	goos := webclient.PlatformOf(text(nav.Get("platform")), text(nav.Get("userAgent")))
	// The program's own system is "js": text fields take the visitor's editing keys, ⌘Z on a Mac.
	kit.SetPlatform(goos)
	query := pageQuery(js.Global())
	show := func(title string) { setTitle(js.Global(), title) }
	m := newMeasurement(query, client, w.Invalidate)
	if m != nil {
		show = nil // the title is for the result
	}
	pv := newPageView(js.Global(), client, pagePath(js.Global()), w.Invalidate, show)
	sh, st := openWith(client, goos, pagePath(js.Global()), query, show, w.Invalidate, pv)
	shownPages = pv
	m.openPage(pv.goTo) // a panels' measurement shows its page
	// Gio sets the title when its window opens: it is to set the one there is.
	w.Option(app.Title(js.Global().Get("document").Get("title").String()))
	started := sync.OnceFunc(keepHistory(js.Global(), pv.popped))

	if m == nil {
		keepTheme(st)
	}
	watchPresence(present, st)
	watchLeaving(st)
	watchInput(js.Global(), js.Global().Get("document").Call("getElementById", "giowindow"), sh)
	events{
		client: id,
		live:   client,
		origin: "http:" + id,
		state: func(c state.Change) {
			st.RemoteChange(c)
			// The engine's writes of the account that came with no fill: an order placed, moved or
			// cancelled on another surface, a reset.
			if slices.Contains(c.Keys, "paper") {
				client.PaperChanged()
			}
		},
		indicators: sh.IndicatorsChanged,
		sources:    sh.SourcesChanged,
		alert:      client.AlertEvent,
		alertLog:   client.AlertLogEvent,
		paper:      client.PaperEvent,
		// Also the first time: what was changed between the state's answer and the stream's start came
		// with no event. A chart that couldn't load while the server was away loads now.
		opened: func() {
			st.Resync()
			sh.Reconnected()
		},
	}.listen()
	drawFrames(w, sh, m, newRects(js.Global(), query, pixelRatio), started)
}

// drawFrames lays sh out in every frame of w until the window is gone. started is called once w is open, and
// m measures the frames and r keeps where things are in them, if they aren't nil.
func drawFrames(w *app.Window, sh *shell.Shell, m *measurement, r *rects, started func()) {
	ready := false
	var ops op.Ops
	for {
		ev := w.Event()
		started()
		switch e := ev.(type) {
		case app.DestroyEvent:
			sh.Close()
			return
		case app.FrameEvent:
			t0 := time.Now()
			gtx := app.NewContext(&ops, e)
			moved := m.step(gtx, sh)
			page := false
			if pv := shownPages; pv != nil {
				page = pv.layout(gtx) // a page of stage 4 at the address, in the chart's place
			}
			if !page {
				sh.Layout(gtx)
			}
			build := time.Since(t0)
			r.frame(e.Source)
			e.Frame(gtx.Ops)
			takeCaptures() // a chart snapshot asked for in this frame reads the canvas now (snapshot.go)
			total := time.Since(t0)
			if !ready && (sh.Loaded() || page) {
				// The frame with the first chart, or with why there is none, or with the page at the address,
				// is drawn: the loader page goes (boot.js). The chart isn't laid out behind a page, so it
				// doesn't load while one shows.
				ready = true
				if f := js.Global().Get("tcReady"); f.Type() == js.TypeFunction {
					f.Invoke()
				}
			}
			m.frameDone(sh, build, total, moved)
		}
	}
}

// inputUser is what the page's input goes to besides Gio: the shell.
type inputUser interface {
	clipboardUser
	Blur()
	InField() bool
	Pinch(factor float64, x, y float32)
	SetTouch(on bool)
}

// watchInput does what Gio's browser backend leaves out of keys, text fields, the clipboard, the mouse and
// the fingers. canvas is the element that Gio's canvas is in.
func watchInput(window, canvas js.Value, sh inputUser) {
	area := gioTextArea()
	watchFocus(window, area, sh)
	forwardKeys(window, area)
	cancelBrowserUndo(window)
	commitCompositions(window, area)
	watchClipboard(window, sh)
	fingers := countFingers(canvas)
	muteMouse(canvas, fingers)
	keepContextMenu(canvas)
	followPress(window, canvas, area, fingers)
	watchGestures(canvas, fingers, pixelRatio, sh.Pinch)
	watchPointerKind(window, sh.SetTouch)
}

// open asks the server for the state, which it waits for, and makes the shell on it. goos is the
// visitor's system, path and query the page's address, onTitle what is told the page's title, and wake
// the window's Invalidate. When the state didn't load, the shell shows the defaults, or the address's
// chart, and says so, and the store saves nothing.
func open(client *webclient.Client, goos, path, query string, onTitle func(title string), wake func()) (*shell.Shell, *remote.Store) {
	return openWith(client, goos, path, query, onTitle, wake, newPageView(js.Global(), client, path, wake, onTitle))
}

// shownPages is the view that shows stage 4's pages at their addresses in the chart's place, which the
// frames ask before they lay the shell out; nil in a test that draws the shell alone.
var shownPages *pageView

// openWith is open with that view, which gets the shell and the state it is made with.
func openWith(client *webclient.Client, goos, path, query string, onTitle func(title string), wake func(), pv *pageView) (*shell.Shell, *remote.Store) {
	// The shell is made after the store, and a save can't fail before there is a shell to change the
	// state. A message that came early all the same is kept for it.
	var sh *shell.Shell
	var early []string
	say := func(text string) {
		if sh == nil {
			early = append(early, text)
			return
		}
		sh.Toast(text, kit.Failure, saveErrToast)
	}
	st := remote.Open(context.Background(), remote.Options{
		Transport: client,
		OnError:   func(err error) { say(saveErrText(err)) },
	})
	cfg := shell.Config{
		State: st, Data: client, Prefs: localPrefs{}, GOOS: goos,
		Web: true, Now: time.Now, Wake: wake, OpenURL: openURL, DataDir: st.DataDir(),
		Visible: pageVisible, OnTitle: onTitle, CopyText: copyText,
	}
	if benchMode(query) != "" {
		cfg.Prefs = nil // a page that measures has the defaults and its own chart, and keeps nothing
	} else {
		cfg.Initial.Layout, cfg.Initial.Symbol, cfg.Initial.TF = webclient.ParseAddress(path, query)
		shown := &webclient.Address{Opened: path, Query: query}
		cfg.OnAddress = func(path string) { pv.chartAddress(shown.Show(path)) }
	}
	// Stage 4's data and hooks, each from its own file (wiring.go).
	parts := &pageParts{client: client, pages: pv}
	parts.notifier = newPageNotifier(js.Global(), client, func(text string) {
		if sh != nil {
			sh.Toast(text, kit.Info, 0)
		}
	})
	for _, f := range wirings {
		f(&cfg, parts)
	}
	sh = shell.New(cfg)
	pv.sh, pv.st = sh, st
	if err := st.LoadErr(); err != nil {
		sh.Toast(fmt.Sprintf(loadErrText, err), kit.Failure, loadErrToast)
	}
	for _, text := range early {
		sh.Toast(text, kit.Failure, saveErrToast)
	}
	return sh, st
}

// saveErrText is what the page says of an error the store reports. An edit that was dropped, because its
// layout was deleted elsewhere or its charts were moved into layouts, is said in the store's words, which
// name the layout, and isn't tried again. A save that failed is, in
// today's page's words, also when it failed because the server isn't the page's any more. Such a server
// found with nothing to save is no failed save, and the error says what to do, so it is shown as it is,
// with a capital letter.
func saveErrText(err error) string {
	if errors.Is(err, remote.ErrLayoutDeleted) || errors.Is(err, remote.ErrChartsDropped) {
		return err.Error() // an edit that was dropped, in words for the user
	}
	if remote.OtherServer(err) {
		text := err.Error()
		return strings.ToUpper(text[:1]) + text[1:]
	}
	return fmt.Sprintf("Couldn't save, trying again: %v", err)
}

// clientID is the page's id for the server: 8 characters of a-z and 0-9, new for every load.
func clientID() string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 8)
	rand.Read(b) // never fails: the browser's crypto.getRandomValues
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b)
}

// text is a JavaScript value that is a string, or "".
func text(v js.Value) string {
	if v.Type() != js.TypeString {
		return ""
	}
	return v.String()
}

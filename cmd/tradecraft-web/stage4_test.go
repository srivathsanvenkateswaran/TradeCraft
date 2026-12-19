//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"image"
	"regexp"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/webclient"
)

// openPageOn is openPage for the visitor's system goos.
func openPageOn(t *testing.T, goos string) *shell.Shell {
	t.Helper()
	woke := make(chan struct{}, 1)
	sh, _ := open(&webclient.Client{Fetch: fakeServer{}}, goos, "/app", "", nil, func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	})
	t.Cleanup(sh.Close)
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { sh.Layout(gtx) })
	deadline := time.After(30 * time.Second)
	for !sh.Loaded() {
		select {
		case <-woke:
			w.Frame()
		case <-deadline:
			t.Fatal("the first load didn't end")
		}
	}
	return sh
}

// domKey is the browser's keydown for a key of the shell's, on a Mac or elsewhere. A letter with ⌥ types
// something else on a Mac, so its key is a sign there: the place is what counts.
func domKey(k shell.PageKey, mac bool) webclient.Key {
	out := webclient.Key{
		Alt: k.Mods.Contain(key.ModAlt), Shift: k.Mods.Contain(key.ModShift),
		Ctrl: k.Mods.Contain(key.ModCtrl), Meta: k.Mods.Contain(key.ModCommand), Mac: mac,
	}
	switch k.Name {
	case key.NameReturn:
		out.Key, out.Code = "Enter", "Enter"
	case key.NameTab:
		out.Key, out.Code = "Tab", "Tab"
	case key.NameDownArrow:
		out.Key, out.Code = "ArrowDown", "ArrowDown"
	case key.NameRightArrow:
		out.Key, out.Code = "ArrowRight", "ArrowRight"
	case key.NameUpArrow:
		out.Key, out.Code = "ArrowUp", "ArrowUp"
	case key.NameLeftArrow:
		out.Key, out.Code = "ArrowLeft", "ArrowLeft"
	case key.NameDeleteBackward:
		out.Key, out.Code = "Backspace", "Backspace"
	case key.NameDeleteForward:
		out.Key, out.Code = "Delete", "Delete"
	case ".":
		out.Key, out.Code = ".", "Period"
	case "/":
		out.Key, out.Code = "/", "Slash"
	default:
		out.Key, out.Code = strings.ToLower(string(k.Name)), "Key"+string(k.Name)
		if out.Shift {
			out.Key = string(k.Name)
		}
		if out.Alt && mac {
			out.Key = "†"
		}
	}
	return out
}

// gioName is the name Gio's browser window gives a key the page sends it (gioui.org/app's translateKey).
func gioName(name string) key.Name {
	switch name {
	case "Enter":
		return key.NameReturn
	case "Tab":
		return key.NameTab
	case "ArrowDown":
		return key.NameDownArrow
	case "ArrowRight":
		return key.NameRightArrow
	case "ArrowUp":
		return key.NameUpArrow
	case "ArrowLeft":
		return key.NameLeftArrow
	case "Backspace":
		return key.NameDeleteBackward
	case "Delete":
		return key.NameDeleteForward
	}
	return key.Name(strings.ToUpper(name))
}

// Every key that a file of the shell added for the page too reaches the app in a page, and the browser's own
// action for it is cancelled when it has a modifier: ⌥A, ⌥D, ⌥⇧B and ⌥⇧S, ⇧T, ⌥⌘S and ⇧⌘S, ⌥↵, ⌘S and the
// rest stage 4 added. A key added later that the page doesn't forward fails here.
func TestEveryAddedKeyReachesThePage(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		sh := openPageOn(t, goos)
		keys := sh.PageKeys()
		if len(keys) < 15 {
			t.Fatalf("%s: only %d keys added for the page: %v", goos, len(keys), keys)
		}
		for _, k := range keys {
			dom := domKey(k, goos == "darwin")
			name, forward, cancel := webclient.Forward(dom)
			if !forward || gioName(name) != k.Name {
				t.Errorf("%s: %v with %v (%+v) is sent as %q, %v", goos, k.Name, k.Mods, dom, name, forward)
				continue
			}
			if webclient.ForwardShift(name, dom.Shift) != dom.Shift {
				t.Errorf("%s: %v with %v loses its Shift", goos, k.Name, k.Mods)
			}
			if k.Mods&^key.ModShift != 0 && !cancel {
				t.Errorf("%s: %v with %v is left to the browser too", goos, k.Name, k.Mods)
			}
		}
	}
}

// screenPage is a page of a kind the test registers: its filters are what the user set on it.
type screenPage struct {
	env     pages.Env
	addr    string
	filters string
	closed  bool
}

func (p *screenPage) Title() string { return "Fake page" }
func (p *screenPage) Addr() string  { return p.addr }
func (p *screenPage) Layout(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: gtx.Constraints.Max}
}
func (p *screenPage) Close() { p.closed = true }

// historyWindow is a browser window with a history and a title, for the page view.
const historyWindow = `(() => {
	const w = { document: { title: "" }, entries: [], at: 0 };
	w.history = {
		pushState(_, __, p) { w.entries.splice(w.at + 1); w.entries.push(p); w.at = w.entries.length - 1; },
		replaceState(_, __, p) { w.entries[w.at] = p; },
	};
	return w;
})()`

// chartEntry is the history of a page opened at /app/tcpage/screen/ and then the chart's, at its layout's address.
var chartEntry = regexp.MustCompile(`^/app/tcpage/screen/ /app/(chart/[A-Za-z0-9]+/)?$`)

// A page opened at its address, left for the chart by a row's click, is there as it was when Back returns
// to it: its filters kept, and nothing asked again. Forward goes to the chart again, and another page then
// takes its place for good.
func TestPageAddressesAndBack(t *testing.T) {
	var made []*screenPage
	pages.Register("/tcpage/", func(env pages.Env, addr string) pages.Page {
		p := &screenPage{env: env, addr: addr}
		made = append(made, p)
		return p
	})
	t.Cleanup(func() { pages.Unregister("/tcpage/") })
	win := js.Global().Call("eval", historyWindow)
	win.Get("entries").Call("push", "/app/tcpage/screen/")
	client := &webclient.Client{Fetch: fakeServer{}}
	pv := newPageView(win, client, "/app/tcpage/screen/", func() {}, nil)
	sh, _ := openWith(client, "darwin", "/app/tcpage/screen/", "", nil, func() {}, pv)
	t.Cleanup(sh.Close)
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) {
		if !pv.layout(gtx) {
			sh.Layout(gtx)
		}
	})
	history := func() (string, int) {
		var es []string
		for i := range win.Get("entries").Length() {
			es = append(es, win.Get("entries").Index(i).String())
		}
		return strings.Join(es, " "), win.Get("at").Int()
	}
	w.Frame()
	if len(made) != 1 || pv.pg != made[0] || win.Get("document").Get("title").String() != "Fake page" {
		t.Fatalf("the page at the address: %d made, shown %v", len(made), pv.pg)
	}
	screen := made[0]
	screen.filters = "RSI below 30, Market cap above 10B"

	// A row clicked: the chart, in an entry of its own.
	screen.env.Open("US:AAPL")
	w.Frame()
	w.Frame()
	if pv.router.Page() != "" {
		t.Fatalf("a row's click left %q shown", pv.router.Page())
	}
	if h, at := history(); !chartEntry.MatchString(h) || at != 1 {
		t.Errorf("the history is %q at %d", h, at)
	}

	// Back: the screen as it was left.
	pv.popped("/app/tcpage/screen/")
	w.Frame()
	if len(made) != 1 || pv.pg != screen || screen.closed || screen.filters != "RSI below 30, Market cap above 10B" {
		t.Errorf("Back made %d pages; shown %p, the first %p closed %v with filters %q", len(made), pv.pg, screen, screen.closed, screen.filters)
	}

	// Forward to the chart, and then another page: the one left behind is shelved, not closed.
	pv.popped("/app/")
	w.Frame()
	if screen.closed {
		t.Error("the page was closed while it is a Back away")
	}
	pv.goTo("/tcpage/other/")
	w.Frame()
	if len(made) != 2 || pv.pg != made[1] || screen.closed {
		t.Errorf("another page: %d made, the first closed %v", len(made), screen.closed)
	}
	if h, at := history(); !chartEntry.MatchString(strings.TrimSuffix(h, " /app/tcpage/other/")) || !strings.HasSuffix(h, " /app/tcpage/other/") || at != 2 {
		t.Errorf("the history is %q at %d", h, at)
	}
	other := made[1]

	// Back from the other page: the screen as it was left, and the other page shelved in its turn.
	pv.popped("/app/tcpage/screen/")
	w.Frame()
	if len(made) != 2 || pv.pg != screen || screen.closed || other.closed || screen.filters != "RSI below 30, Market cap above 10B" {
		t.Errorf("Back to the screen: %d made, shown %p, screen closed %v with filters %q, other closed %v", len(made), pv.pg, screen.closed, screen.filters, other.closed)
	}

	// The shelf is bounded: pages beyond its four are closed, the oldest first, so that nothing leaks.
	for _, n := range []string{"p1", "p2", "p3"} {
		pv.goTo("/tcpage/" + n + "/")
		w.Frame()
	}
	if other.closed || screen.closed {
		t.Errorf("four pages are on the shelf: other closed %v, screen closed %v", other.closed, screen.closed)
	}
	pv.goTo("/tcpage/p4/")
	w.Frame()
	if !other.closed || screen.closed {
		t.Errorf("a fifth page on the shelf: the oldest closed %v, the next closed %v", other.closed, screen.closed)
	}
	pv.goTo("/tcpage/p5/")
	w.Frame()
	if !screen.closed {
		t.Error("a sixth page: the next oldest stays open")
	}
}

// Stage 4's panels' measurements: ?bench=screener and ?bench=heatmap open their page, let the screener's rows
// through to webbench, and count the frames that the driver's wheel or pointer makes, from idleWait after the
// first frame for panFor. The driver starts once window.tcBenchStarted is true.
func TestThePanelsMeasurements(t *testing.T) {
	wasPan, wasWait := panFor, idleWait
	t.Cleanup(func() { panFor, idleWait = wasPan, wasWait })
	panFor, idleWait = 300*time.Millisecond, 50*time.Millisecond
	for mode, page := range map[string]string{"screener": "/screener/", "heatmap": "/heatmap/stock/"} {
		js.Global().Delete("tcBench")
		js.Global().Delete("tcBenchStarted")
		var paths []string
		srv := fakeServer{"POST /api/screen": `{"columns":[],"rows":[],"total":0}`, "GET /api/heatmap": `{"tiles":[]}`}
		client := &webclient.Client{Fetch: asked{srv, &paths}}
		m := newMeasurement("?bench="+mode, client, func() {})
		if m == nil {
			t.Fatalf("%s isn't a measurement", mode)
		}
		var opened string
		m.openPage(func(addr string) { opened = addr })
		if opened != page {
			t.Errorf("%s opens %q", mode, opened)
		}
		if st, _, err := client.Fetch.Do(context.Background(), webclient.Request{Method: "POST", Path: "/api/screen", Body: []byte(`{}`)}); st != 200 || err != nil || len(paths) != 1 {
			t.Errorf("%s: the screener's rows aren't asked: %d %v %v", mode, st, err, paths)
		}
		deadline := time.Now().Add(5 * time.Second)
		for js.Global().Get("tcBench").IsUndefined() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: no result", mode)
			}
			m.frameDone(nil, time.Millisecond, 2*time.Millisecond, false)
			time.Sleep(10 * time.Millisecond)
		}
		if !js.Global().Get("tcBenchStarted").Truthy() {
			t.Errorf("%s: the driver wasn't told to start", mode)
		}
		var result map[string]any
		json.Unmarshal([]byte(js.Global().Get("JSON").Call("stringify", js.Global().Get("tcBench")).String()), &result)
		if result["bench"] != mode || result["frames"].(float64) < 5 || result["fps"].(float64) <= 0 || resultNumber(t, result, "frame.p99") <= 0 {
			t.Errorf("%s: %v", mode, result)
		}
	}
}

// A page opened at a page's address, /app/screener/ say, takes the loader away once the page is drawn: the
// chart isn't laid out behind it, and never says it has loaded while the page shows. A reload of a page's
// address is that too.
func TestAPageAddressTakesTheLoaderAway(t *testing.T) {
	pages.Register("/tcready/", func(env pages.Env, addr string) pages.Page { return &screenPage{env: env, addr: addr} })
	t.Cleanup(func() { pages.Unregister("/tcready/") })
	browser := js.Global().Call("eval", fakeBrowser)
	defer browser.Call("close")
	doc := js.Global().Get("document")
	size := js.FuncOf(func(js.Value, []js.Value) any { return map[string]any{"width": 1280, "height": 800} })
	doc.Get("constructor").Get("prototype").Set("getBoundingClientRect", size)
	ready := make(chan struct{}, 1)
	js.Global().Set("tcReady", js.FuncOf(func(js.Value, []js.Value) any {
		select {
		case ready <- struct{}{}:
		default:
		}
		return nil
	}))
	t.Cleanup(func() { js.Global().Delete("tcReady") })
	w := new(app.Window)
	w.Option(app.CustomRenderer(true))
	client := &webclient.Client{Fetch: fakeServer{}}
	pv := newPageView(js.Global(), client, "/app/tcready/x/", w.Invalidate, nil)
	sh, _ := openWith(client, "darwin", "/app/tcready/x/", "", nil, w.Invalidate, pv)
	shownPages = pv
	t.Cleanup(func() { shownPages = nil })
	go drawFrames(w, sh, nil, nil, func() {})
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("the loader stays over the page")
	}
	if pv.pg == nil {
		t.Error("no page was drawn")
	}
}

//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"syscall/js"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/op"

	"tradecraft/internal/webclient"
)

// entries is the fake browser's history, and where in it the tab is.
func entries() (urls []string, at int) {
	h := js.Global().Get("history")
	for i := range h.Get("entries").Length() {
		urls = append(urls, h.Get("entries").Index(i).String())
	}
	return urls, h.Get("at").Int()
}

// openedPage is a page of the fake browser's with Gio's window open. With keep false the history is left to Gio.
func openedPage(t *testing.T, keep bool) {
	t.Helper()
	browser := js.Global().Call("eval", fakeBrowser)
	t.Cleanup(func() { browser.Call("close") })
	if got, want := pageQuery(js.Global()), "?symbol=US%3AKO&interval=240"; got != want {
		t.Fatalf("the query is %q", got)
	}
	started := func() {}
	if keep {
		started = keepHistory(js.Global(), nil)
	}
	w := new(app.Window)
	w.Option(app.CustomRenderer(true), app.Size(400, 300)) // no WebGL
	opened := make(chan bool)
	go func() {
		w.Event()
		started()
		opened <- true
		var ops op.Ops
		for {
			if e, ok := w.Event().(app.FrameEvent); ok {
				ops.Reset()
				e.Frame(&ops)
			}
		}
	}()
	select {
	case <-opened:
	case <-time.After(10 * time.Second):
		t.Fatal("the window didn't open")
	}
}

// The address stays as the page was opened, whatever the chart shows since, and the page has one entry in the
// history, so Back leaves it at once.
func TestTheAddressStaysAsItWasOpened(t *testing.T) {
	openedPage(t, true)
	setTitle(js.Global(), "KO 97.05 TradeCraft")
	setTitle(js.Global(), `<b>FTSE</b>`)
	if got := js.Global().Get("document").Get("title").String(); got != "<b>FTSE</b>" {
		t.Errorf("the title is %q", got)
	}
	if urls, at := entries(); at != 1 || !slices.Equal(urls, []string{"http://before/", "/app?symbol=US%3AKO&interval=240"}) {
		t.Errorf("the history is %q, at %d", urls, at)
	}
	js.Global().Get("history").Call("back")
	if _, at := entries(); at != 0 {
		t.Errorf("Back went to %d", at)
	}
}

// Somebody added a # to the address: Back goes back within the page, once. Gio doesn't hear of it, which would
// go back once more.
func TestBackWithinThePage(t *testing.T) {
	openedPage(t, true)
	history := js.Global().Get("history")
	history.Call("pushState", nil, "", "/app?symbol=US%3AKO&interval=240#x") // the browser's own again
	history.Call("back")
	if urls, at := entries(); at != 1 || urls[1] != "/app?symbol=US%3AKO&interval=240" || urls[2] != urls[1]+"#x" {
		t.Errorf("the history is %q, at %d", urls, at)
	}
}

// What keepHistory is for: Gio alone adds an entry. When this fails Gio has changed, and keepHistory may go.
func TestGioAddsAnEntryToTheHistory(t *testing.T) {
	openedPage(t, false)
	if urls, at := entries(); at != 2 || len(urls) != 3 {
		t.Errorf("the history is %q, at %d", urls, at)
	}
}

func TestOpenURL(t *testing.T) {
	browser := js.Global().Call("eval", fakeBrowser)
	t.Cleanup(func() { browser.Call("close") })
	var tabs []string
	was := js.Global().Get("open")
	fake := js.FuncOf(func(_ js.Value, args []js.Value) any {
		tabs = append(tabs, args[0].String()+" "+args[1].String()+" "+args[2].String())
		return nil
	})
	js.Global().Set("open", fake)
	t.Cleanup(func() { js.Global().Set("open", was) })
	openURL("/classic")
	openURL("https://example.com/")
	here := js.Global().Get("location").Get("assigned")
	if here.Length() != 1 || here.Index(0).String() != "/classic" || !slices.Equal(tabs, []string{"https://example.com/ _blank noopener,noreferrer"}) {
		t.Errorf("%d in this tab, and the tabs %q", here.Length(), tabs)
	}
}

// savedBy is a fakeServer that keeps the PATCHes it gets.
type savedBy struct {
	fakeServer
	patches chan string
}

func (s savedBy) Do(ctx context.Context, r webclient.Request) (int, []byte, error) {
	if r.Method == "PATCH" {
		s.patches <- string(r.Body)
		return 200, []byte(`{}`), nil
	}
	return s.fakeServer.Do(ctx, r)
}

// savedCharts is a PATCH's charts as {"panes": …, "settings": {"utc": …}}: the panes of the layout it opens, which
// the page's first edit makes (decision 1), and "" for none.
func savedCharts(t *testing.T, patch string) string {
	t.Helper()
	if patch == "" {
		return ""
	}
	var p struct {
		LayoutID string                                     `json:"layoutId"`
		Layouts  map[string]struct{ Panes json.RawMessage } `json:"layouts"`
		Settings struct{ UTC *bool }                        `json:"settingsChanged"` // the members that the page changed
	}
	if err := json.Unmarshal([]byte(patch), &p); err != nil || p.Settings.UTC == nil {
		t.Fatalf("the patch %s: %v", patch, err)
	}
	return fmt.Sprintf(`{"panes":%s,"settings":{"utc":%v}}`, p.Layouts[p.LayoutID].Panes, *p.Settings.UTC)
}

// An address that asks for another chart than the state's is saved, one that asks for the same isn't, and
// with a state that didn't load nothing is, whatever the address asks for. A state with charts and no zone saves
// the local time with its first change (the shell's update), as today's browser version reads it.
func TestWhatAnAddressSaves(t *testing.T) {
	loaded := fakeServer{
		"GET /api/health": `{"dataDirId":"abc","dataDir":"/data","drawingsBySymbol":true,"drawingsRev":true,"layoutsById":true,"stateChanges":true,"patchNumbers":true}`,
		"GET /api/state":  `{"panes":[{"symbol":"BINANCE:ETHUSDT","tf":"1h"}]}`,
	}
	for _, c := range []struct {
		srv                 fakeServer
		query, title, saved string
	}{
		{loaded, "", "ETHUSDT", ""},
		{loaded, "?symbol=BINANCE%3AETHUSDT&interval=60", "ETHUSDT", ""},
		{loaded, "?symbol=US%3AAAPL&interval=240", "AAPL", `{"panes":[{"symbol":"US:AAPL","tf":"4h"}],"settings":{"utc":false}}`},
		{loaded, "?symbol=%3Cimg%20src%3Dx%3E", "<IMG SRC=X>", `{"panes":[{"symbol":"<IMG SRC=X>","tf":"1h"}],"settings":{"utc":false}}`},
		{fakeServer{}, "?symbol=US%3AAAPL&interval=240", "AAPL", ""},
	} {
		srv := savedBy{c.srv, make(chan string, 10)}
		title := ""
		sh, st := open(&webclient.Client{Fetch: srv}, "darwin", "/app", c.query, func(s string) { title = s }, func() {})
		if title != c.title {
			t.Errorf("%q: the title is %q", c.query, title)
		}
		st.Save()
		got := ""
		select {
		case got = <-srv.patches:
		case <-time.After(700 * time.Millisecond): // longer than the pause after an edit
		}
		if got := savedCharts(t, got); got != c.saved {
			t.Errorf("%q: saved %q", c.query, got)
		}
		sh.Close()
	}
}

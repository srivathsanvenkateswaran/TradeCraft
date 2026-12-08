//go:build js && wasm

package main

import (
	"context"
	"slices"
	"strings"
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

// barPage is a page of the fake browser's with Gio's window open and an addressBar. With keep false the
// history is left to Gio.
func barPage(t *testing.T, keep bool) *addressBar {
	t.Helper()
	browser := js.Global().Call("eval", fakeBrowser)
	t.Cleanup(func() { browser.Call("close") })
	b := &addressBar{window: js.Global()}
	if got, want := b.query(), "?symbol=US%3AKO&interval=240"; got != want {
		t.Fatalf("the query is %q", got)
	}
	started := func() {}
	if keep {
		started = b.keepHistory()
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
	return b
}

func TestTheAddressFollowsTheChart(t *testing.T) {
	b := barPage(t, true)
	b.show("US:KO", "4h", "KO")
	b.show("US:KO", "4h", "KO 97.05 TradeCraft")
	b.show("YAHOO:^FTSE", "1D", `<b>FTSE</b>`)
	if got := js.Global().Get("document").Get("title").String(); got != "<b>FTSE</b>" {
		t.Errorf("the title is %q", got)
	}
	// The page's one entry has the address, so Back leaves the page at once.
	if urls, at := entries(); at != 1 || !slices.Equal(urls, []string{"http://before/", "/app?symbol=YAHOO%3A%5EFTSE&interval=1D"}) {
		t.Errorf("the history is %q, at %d", urls, at)
	}
	js.Global().Get("history").Call("back")
	if _, at := entries(); at != 0 {
		t.Errorf("Back went to %d", at)
	}
}

// Somebody added a # to the address, and the chart changed since: Back goes back within the page, once, and
// the address there is that of the chart on screen.
func TestBackWithinThePage(t *testing.T) {
	b := barPage(t, true)
	b.show("US:KO", "4h", "KO")
	history := js.Global().Get("history")
	history.Call("pushState", nil, "", "/app?symbol=US%3AKO&interval=4h#x") // the browser's own again
	b.show("US:AAPL", "4h", "AAPL")
	history.Call("back")
	if urls, at := entries(); at != 1 || urls[1] != "/app?symbol=US%3AAAPL&interval=4h" {
		t.Errorf("the history is %q, at %d", urls, at)
	}
}

// What keepHistory is for: Gio alone adds an entry. When this fails Gio has changed, and keepHistory may go.
func TestGioAddsAnEntryToTheHistory(t *testing.T) {
	barPage(t, false)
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
	openURL("/")
	openURL("https://example.com/")
	here := js.Global().Get("location").Get("assigned")
	if here.Length() != 1 || here.Index(0).String() != "/" || !slices.Equal(tabs, []string{"https://example.com/ _blank noopener,noreferrer"}) {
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

// An address that asks for another chart than the state's is saved, one that asks for the same isn't, and
// with a state that didn't load nothing is, whatever the address asks for.
func TestWhatAnAddressSaves(t *testing.T) {
	loaded := fakeServer{
		"GET /api/health": `{"dataDirId":"abc","dataDir":"/data","drawingsBySymbol":true}`,
		"GET /api/state":  `{"panes":[{"symbol":"BINANCE:ETHUSDT","tf":"1h"}]}`,
	}
	for _, c := range []struct {
		srv                fakeServer
		query, told, saved string
	}{
		{loaded, "", "BINANCE:ETHUSDT 1h ETHUSDT", ""},
		{loaded, "?symbol=BINANCE%3AETHUSDT&interval=60", "BINANCE:ETHUSDT 1h ETHUSDT", ""},
		{loaded, "?symbol=US%3AAAPL&interval=240", "US:AAPL 4h AAPL", `{"panes":[{"symbol":"US:AAPL","tf":"4h"}]}`},
		{loaded, "?symbol=%3Cimg%20src%3Dx%3E", "<IMG SRC=X> 1h <IMG SRC=X>", `{"panes":[{"symbol":"<IMG SRC=X>","tf":"1h"}]}`},
		{fakeServer{}, "?symbol=US%3AAAPL&interval=240", "US:AAPL 4h AAPL", ""},
	} {
		srv := savedBy{c.srv, make(chan string, 10)}
		told := ""
		sh, st := open(&webclient.Client{Fetch: srv}, "darwin", c.query, func(symbol, tf, title string) {
			told = strings.Join([]string{symbol, tf, title}, " ")
		}, func() {})
		if told != c.told {
			t.Errorf("%q: told %q", c.query, told)
		}
		st.Save()
		got := ""
		select {
		case got = <-srv.patches:
		case <-time.After(700 * time.Millisecond): // longer than the pause after an edit
		}
		if got != c.saved {
			t.Errorf("%q: saved %q", c.query, got)
		}
		sh.Close()
	}
}

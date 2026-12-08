//go:build js && wasm

// These run in Node: GOOS=js GOARCH=wasm go test ./cmd/tradecraft-web, with Go's lib/wasm on the PATH.
// Node has fetch and AbortController but no document, no localStorage and no EventSource, so what is
// tested here is the page's start on a server that is faked, and the fetcher on data: addresses. The
// rest is tried in a browser (Task W12's checks).

package main

import (
	"context"
	"errors"
	"image"
	"regexp"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/webclient"
)

// fakeServer is a webclient.Fetcher that answers the paths it has and fails every other request as a
// browser without a server does.
type fakeServer map[string]string

func (f fakeServer) Do(_ context.Context, r webclient.Request) (int, []byte, error) {
	path, _, _ := strings.Cut(r.Path, "?")
	if body, ok := f[r.Method+" "+path]; ok {
		return 200, []byte(body), nil
	}
	return 0, nil, errors.New("Failed to fetch")
}

// openPage is the page's shell on srv, in a window of the kit's tests, after the frame that shows what its
// first load brought.
func openPage(t *testing.T, srv fakeServer) (*shell.Shell, *kittest.Window) {
	t.Helper()
	woke := make(chan struct{}, 1)
	sh, _ := open(&webclient.Client{Fetch: srv}, "darwin", func() {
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
	return sh, w
}

// A page whose server doesn't answer starts all the same, so a panic at startup in a browser fails CI. It
// says that the state didn't load, and why there is no chart.
func TestThePageStartsWithoutAServer(t *testing.T) {
	_, w := openPage(t, fakeServer{})
	const want = "Couldn't load your charts, lists and drawings: Failed to fetch. Reload the page to try again. Changes in this tab aren't saved."
	if _, ok := w.Find(want); !ok {
		t.Errorf("no toast %q: %v", want, w.Texts())
	}
	w.Advance(59 * time.Second)
	if _, ok := w.Find(want); !ok {
		t.Error("the toast went within its minute")
	}
}

// With the state loaded there is no such message, and the chart's own load says what it couldn't get.
func TestThePageStartsOnAState(t *testing.T) {
	_, w := openPage(t, fakeServer{
		"GET /api/health": `{"dataDirId":"abc","dataDir":"/data","drawingsBySymbol":true}`,
		"GET /api/state":  `{"panes":[{"symbol":"BINANCE:ETHUSDT","tf":"1h"}]}`,
	})
	for _, text := range w.Texts() {
		if strings.Contains(text.Text, "Couldn't load your charts") {
			t.Errorf("the state loaded, and the page says %q", text.Text)
		}
	}
	if _, ok := w.Find("Couldn't load BINANCE:ETHUSDT on 1h."); !ok {
		t.Errorf("the chart area doesn't name the state's symbol: %v", w.Texts())
	}
}

func TestClientID(t *testing.T) {
	ok := regexp.MustCompile(`^[a-z0-9]{8}$`)
	seen := map[string]bool{}
	for range 20 {
		id := clientID()
		if !ok.MatchString(id) {
			t.Fatalf("the id %q", id)
		}
		seen[id] = true
	}
	if len(seen) < 20 {
		t.Errorf("20 ids, %d different", len(seen))
	}
}

// Node's fetch reads data: addresses, which is all of the fetcher that runs without a server: the
// answer's status and bytes, an error for a request that got no answer, and the caller's own end.
func TestTheFetcher(t *testing.T) {
	f := fetcher{id: "abcd1234"}
	status, body, err := f.Do(context.Background(), webclient.Request{Method: "GET", Path: `data:application/json,{"ok":true,"text":"gr%C3%BCn"}`})
	if err != nil || status != 200 || string(body) != `{"ok":true,"text":"grün"}` {
		t.Errorf("a data address: %d %q %v", status, body, err)
	}
	if _, _, err := f.Do(context.Background(), webclient.Request{Method: "GET", Path: "nothing://x"}); err == nil || err.Error() == "" {
		t.Errorf("an address nobody answers: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := f.Do(ctx, webclient.Request{Method: "GET", Path: "nothing://x"}); err == nil {
		t.Error("a request whose caller had gone has no error")
	}
	// Many at once, each with its own answer.
	type got struct {
		want, body string
		err        error
	}
	out := make(chan got, 20)
	for i := range 20 {
		want := strings.Repeat("x", i+1)
		go func() {
			_, body, err := f.Do(context.Background(), webclient.Request{Method: "GET", Path: "data:text/plain," + want})
			out <- got{want, string(body), err}
		}()
	}
	for range 20 {
		if g := <-out; g.err != nil || g.body != g.want {
			t.Errorf("want %q, got %q %v", g.want, g.body, g.err)
		}
	}
}

func TestPrefsWithoutStorage(t *testing.T) {
	// Node 22 has no localStorage, as a browser that refuses it: nothing is kept, and nothing fails. A
	// later Node may have one, which keeps it.
	p := localPrefs{}
	if err := p.Save([]byte(`{"a":1}`)); err != nil {
		t.Errorf("Save: %v", err)
	}
	if b, err := p.Load(); err != nil || (b != nil && string(b) != `{"a":1}`) {
		t.Errorf("Load: %q %v", b, err)
	}
}

// heldFetch replaces the browser's fetch by one that never answers: its promise settles only when the
// request's signal aborts, with the signal's reason, as fetch does. It returns how many requests there
// were so far.
func heldFetch(t *testing.T) (asked func() int) {
	t.Helper()
	real := js.Global().Get("fetch")
	t.Cleanup(func() { js.Global().Set("fetch", real) })
	n := 0
	fake := js.FuncOf(func(_ js.Value, args []js.Value) any {
		n++
		signal := args[1].Get("signal")
		return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, settle []js.Value) any {
			reject := settle[1]
			signal.Call("addEventListener", "abort", js.FuncOf(func(js.Value, []js.Value) any {
				reject.Invoke(signal.Get("reason"))
				return nil
			}))
			return nil
		}))
	})
	js.Global().Set("fetch", fake)
	return func() int { return n }
}

// A request whose caller goes is aborted, and the error is the caller's.
func TestTheFetcherAbortsWhenItsCallerGoes(t *testing.T) {
	asked := heldFetch(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, _, err := fetcher{id: "abcd1234"}.Do(ctx, webclient.Request{Method: "GET", Path: "/api/candles"})
		done <- err
	}()
	for asked() == 0 {
		time.Sleep(time.Millisecond)
	}
	select {
	case err := <-done:
		t.Fatalf("it returned while the server was silent: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the error is %v, want the caller's", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the request wasn't aborted")
	}
}

// A request without a time limit of its own, as the state's are, is aborted after requestLimit, and says
// so. One with a limit keeps it.
func TestTheFetchersTimeLimit(t *testing.T) {
	heldFetch(t)
	old := requestLimit
	requestLimit = 60 * time.Millisecond
	t.Cleanup(func() { requestLimit = old })
	f := fetcher{id: "abcd1234"}
	start := time.Now()
	_, _, err := f.Do(context.Background(), webclient.Request{Method: "PATCH", Path: "/api/state", Body: []byte("{}")})
	if err == nil || err.Error() != "TradeCraft's server didn't answer in 0.06 s" {
		t.Errorf("without a limit of its own: %v", err)
	}
	if took := time.Since(start); took < 60*time.Millisecond || took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, _, err := f.Do(ctx, webclient.Request{Method: "GET", Path: "/api/candles"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("with its own limit: %v", err)
	}
}

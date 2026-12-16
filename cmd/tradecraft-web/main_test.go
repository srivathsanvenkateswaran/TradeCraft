//go:build js && wasm

// These run in Node: GOOS=js GOARCH=wasm go test ./cmd/tradecraft-web, with Go's lib/wasm on the PATH.
// Node has fetch and AbortController but no document, no localStorage and no EventSource, so what is
// tested here is the page's start on a server that is faked, and the fetcher on data: addresses. The
// rest is tried in a browser (Task W12's checks).

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"regexp"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
	"tradecraft/internal/state/remote"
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
	sh, _ := open(&webclient.Client{Fetch: srv}, "darwin", "/app", "", nil, func() {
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
		"GET /api/health": `{"dataDirId":"abc","dataDir":"/data","drawingsBySymbol":true,"drawingsRev":true,"layoutsById":true,"stateChanges":true,"patchNumbers":true}`,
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

// The page's chart draws rectangles as paths. As clip.Rects they are the same picture at half the frames a
// second with a few indicators, which nothing else here would show.
func TestThePagesChartDrawsPaths(t *testing.T) {
	sh, _ := openPage(t, fakeServer{})
	if !sh.Chart().BatchPaths {
		t.Error("BatchPaths is off in the page")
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

// fakeEventSource gives the page an EventSource that the test drives: sources() is every one made so far,
// each with its listeners by event name, its readyState and whether it was closed.
func fakeEventSource(t *testing.T) (sources func() js.Value) {
	t.Helper()
	old := js.Global().Get("EventSource")
	t.Cleanup(func() { js.Global().Set("EventSource", old) })
	js.Global().Get("Function").New(`
		const made = [];
		function EventSource(url) { this.url = url; this.readyState = 0; this.listeners = {}; this.closed = false; made.push(this); }
		EventSource.prototype.addEventListener = function (name, f) { this.listeners[name] = f; };
		EventSource.prototype.close = function () { this.closed = true; this.readyState = 2; };
		EventSource.made = made;
		globalThis.EventSource = EventSource;
	`).Invoke()
	made := js.Global().Get("EventSource").Get("made")
	return func() js.Value { return made }
}

// sinkOf records what the stream tells the page's client of the live prices.
type sinkOf chan string

func (s sinkOf) LiveOpened()        { s <- "live opened" }
func (s sinkOf) LiveClosed()        { s <- "live closed" }
func (s sinkOf) LiveEvent(d []byte) { s <- "live " + string(d) }

// The stream is opened with the page's id, and the client of the live prices hears of its opening, its
// events and its breaking in the order they came.
func TestTheEventStreamCarriesLivePrices(t *testing.T) {
	sources := fakeEventSource(t)
	got := make(sinkOf, 300)
	events{client: "abcd1234", live: got, origin: "http:abcd1234", opened: func() {}}.listen()
	src := sources().Index(0)
	if u := src.Get("url").String(); u != "/api/events?client=abcd1234" {
		t.Fatalf("the stream was opened at %s", u)
	}
	fire := func(name, data string) { src.Get("listeners").Get(name).Invoke(map[string]any{"data": data}) }
	want := []string{"live opened"}
	fire("open", "")
	for i := range 200 {
		d := fmt.Sprintf(`{"n":%d}`, i)
		fire("live", d)
		want = append(want, "live "+d)
	}
	src.Set("readyState", 0)
	fire("error", "")
	fire("open", "")
	want = append(want, "live closed", "live opened")
	for i, w := range want {
		select {
		case g := <-got:
			if g != w {
				t.Fatalf("event %d was %q, want %q", i, g, w)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no %q", w)
		}
	}
}

func TestTheEventStream(t *testing.T) {
	sources := fakeEventSource(t)
	oldRetry := eventsRetry
	eventsRetry = 20 * time.Millisecond
	t.Cleanup(func() { eventsRetry = oldRetry })
	got := make(chan string, 10)
	events{
		origin:     "http:abcd1234",
		state:      func(c state.Change) { got <- "state " + c.Origin + " " + strings.Join(c.Keys, ",") },
		indicators: func() { got <- "indicators" },
		sources:    func() { got <- "sources" },
		opened:     func() { got <- "opened" },
	}.listen()
	if n := sources().Length(); n != 1 || sources().Index(0).Get("url").String() != "/api/events" {
		t.Fatalf("%d streams", n)
	}
	first := sources().Index(0)
	fire := func(src js.Value, name, data string) {
		src.Get("listeners").Get(name).Invoke(map[string]any{"data": data})
	}
	want := func(text string) {
		t.Helper()
		select {
		case g := <-got:
			if g != text {
				t.Fatalf("got %q, want %q", g, text)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no %q", text)
		}
	}
	fire(first, "open", "")
	want("opened")
	fire(first, "state", `{"origin":"http:abcd1234","keys":["layout"]}`) // the page's own: not told
	fire(first, "state", `{"origin":"desktop","keys":["panes","settings"]}`)
	want("state desktop panes,settings")
	fire(first, "indicators", "{}")
	want("indicators")
	fire(first, "sources", "{}") // a key or a daily login changed: Settings › Data reads its rows again
	want("sources")
	// A stream that broke and that the browser opens again itself: the page leaves it alone.
	first.Set("readyState", 0)
	fire(first, "error", "")
	time.Sleep(3 * eventsRetry)
	if n := sources().Length(); n != 1 || first.Get("closed").Bool() {
		t.Fatalf("the browser was trying again, and the page made %d streams", n)
	}
	// One that the browser gave up: the page opens a new one, and nothing of the old one is left.
	listeners := first.Get("listeners")
	first.Set("readyState", 2)
	fire(first, "error", "")
	deadline := time.Now().Add(5 * time.Second)
	for sources().Length() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("no new stream")
		}
		time.Sleep(time.Millisecond)
	}
	if !first.Get("closed").Bool() {
		t.Error("the old stream wasn't closed")
	}
	fire(sources().Index(1), "open", "")
	want("opened")
	// Go's loader says so on the console when a released function is called, and calls nothing.
	console := js.Global().Get("console")
	realError := console.Get("error")
	var said []string
	console.Set("error", js.FuncOf(func(_ js.Value, args []js.Value) any {
		said = append(said, args[0].String())
		return nil
	}))
	for _, name := range []string{"open", "state", "indicators", "error"} {
		listeners.Get(name).Invoke(map[string]any{"data": `{"origin":"desktop","keys":["panes"]}`})
	}
	console.Set("error", realError)
	if len(said) != 4 {
		t.Errorf("%d of the old stream's 4 callbacks were released: %v", len(said), said)
	}
	select {
	case g := <-got:
		t.Errorf("the old stream still told %q", g)
	case <-time.After(50 * time.Millisecond):
	}
	if n := sources().Length(); n != 2 {
		t.Errorf("%d streams", n)
	}
}

// The store reports two kinds of error. Only a save that failed is "Couldn't save, trying again".
func TestWhatThePageSaysOfTheStoresErrors(t *testing.T) {
	srv := fakeServer{
		"GET /api/health": `{"dataDirId":"abc","dataDir":"/data","drawingsBySymbol":true,"drawingsRev":true,"layoutsById":true,"stateChanges":true,"patchNumbers":true}`,
		"GET /api/state":  `{}`,
	}
	woke := make(chan struct{}, 1)
	sh, st := open(&webclient.Client{Fetch: srv}, "darwin", "/app", "", nil, func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	})
	t.Cleanup(sh.Close)
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { sh.Layout(gtx) })
	find := func(text string) bool {
		deadline := time.After(10 * time.Second)
		for {
			if _, ok := w.Find(text); ok {
				return true
			}
			select {
			case <-woke:
				w.Frame()
			case <-deadline:
				return false
			}
		}
	}
	// TradeCraft was started again on another folder, and the page had nothing to save.
	srv["GET /api/health"] = `{"dataDirId":"other","dataDir":"/elsewhere","drawingsBySymbol":true,"drawingsRev":true,"layoutsById":true,"stateChanges":true,"patchNumbers":true}`
	st.Resync()
	if !find("TradeCraft now uses another data folder, /elsewhere. Reload the page to see it") {
		t.Errorf("another server: %v", w.Texts())
	}
	for _, text := range w.Texts() {
		if strings.Contains(text.Text, "Couldn't save") {
			t.Errorf("nothing was being saved, and the page says %q", text.Text)
		}
	}
	if got := saveErrText(errors.New("Failed to fetch")); got != "Couldn't save, trying again: Failed to fetch" {
		t.Errorf("a save that failed: %q", got)
	}
	// An edit that the store dropped is said in the store's words, without "trying again".
	for _, err := range []error{remote.ErrLayoutDeleted, remote.ErrChartsDropped} {
		if got := saveErrText(err); got != err.Error() {
			t.Errorf("an edit that was dropped: %q", got)
		}
	}
}

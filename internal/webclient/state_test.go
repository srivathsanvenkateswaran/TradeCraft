package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/state"
	"tradecraft/internal/state/remote"
)

// recorder is a Fetcher that keeps the requests it passes on.
type recorder struct {
	Fetcher
	mu   sync.Mutex
	seen []Request
}

func (r *recorder) Do(ctx context.Context, req Request) (int, []byte, error) {
	r.mu.Lock()
	r.seen = append(r.seen, req)
	r.mu.Unlock()
	return r.Fetcher.Do(ctx, req)
}

func (r *recorder) requests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, req := range r.seen {
		line := req.Method + " " + req.Path
		if req.Keepalive {
			line += " keepalive"
		}
		out = append(out, line)
	}
	return out
}

func TestTheStatesTransport(t *testing.T) {
	c, srv := clientAndServer(t, nil)
	rec := &recorder{Fetcher: c.Fetch}
	c.Fetch = rec
	ctx := context.Background()
	var _ remote.Transport = c

	n := numbers.Load()
	h, err := c.Health(ctx)
	if err != nil || h.DataDirID == "" || h.DataDir == "" || !h.DrawingsBySymbol || !h.PatchNumbers {
		t.Fatalf("%+v, %v", h, err)
	}
	if err := send(c, ctx, []byte(`{"layout":"2","mine,yours":1,"a b&c":[1],"drawings":{"US:AAPL":[{"id":"a"}]}}`), false, ""); err != nil {
		t.Fatal(err)
	}
	if err := send(c, ctx, []byte(`{"drawings":{"FX:EURUSD":[]}}`), true, ""); err != nil {
		t.Fatal(err)
	}
	for want, keys := range map[string][]string{
		`{"layout":"2","drawings":{"US:AAPL":[{"id":"a"}],"FX:EURUSD":[]},"a b&c":[1],"mine,yours":1}`: nil,
		`{"layout":"2","a b&c":[1]}`: {"a b&c", "nothing", "layout"},
		`{}`:                         {},
	} {
		got, err := c.State(ctx, keys, nil)
		if err != nil || string(got) != want {
			t.Errorf("%q: %s, %v", keys, got, err)
		}
	}
	if got := string(srv.State().Raw()); !strings.Contains(got, `"FX:EURUSD":[]`) {
		t.Errorf("the server has %s", got)
	}
	if got, want := rec.requests(), []string{
		"GET /api/health", fmt.Sprint("PATCH /api/state?n=", n+1), fmt.Sprint("PATCH /api/state?n=", n+2, " keepalive"),
		"GET /api/state", "GET /api/state?keys=a+b%26c,nothing,layout", "GET /api/state?keys=",
	}; !sameSet(got, want) {
		t.Errorf("requests %q", got)
	}

	// What the server refuses is an error with its text.
	if err := send(c, ctx, []byte(`[1]`), false, ""); err == nil || err.Error() == "" {
		t.Errorf("a patch that is no object: %v", err)
	}
}

// sameSet compares without the order, which a map's range doesn't keep.
func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func TestTheStatesErrors(t *testing.T) {
	c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		io.WriteString(w, `{"error":"The state can't be read"}`)
	})
	ctx := context.Background()
	if _, err := c.Health(ctx); err == nil || err.Error() != "The state can't be read" {
		t.Errorf("%v", err)
	}
	if _, err := c.State(ctx, nil, nil); err == nil || err.Error() != "The state can't be read" {
		t.Errorf("%v", err)
	}
	if err := send(c, ctx, []byte(`{}`), false, ""); err == nil || err.Error() != "The state can't be read" {
		t.Errorf("%v", err)
	}
	gone := errors.New("Failed to fetch")
	c = &Client{Fetch: failing{gone}}
	if err := send(c, ctx, []byte(`{}`), true, ""); err != gone {
		t.Errorf("%v", err)
	}
}

// A page's state on TradeCraft's own server: what the page changes arrives, and what the desktop app
// changes is taken in. The clock never moves: leaving sends, and the events are the test's.
func TestAPagesStateOnTheServer(t *testing.T) {
	c, srv := clientAndServer(t, nil)
	ctx := context.Background()
	if err := send(c, ctx, []byte(`{"layout":"1","watchlists":{"Main":["US:AAPL"]},"drawings":{"US:AAPL":[{"id":"a"}],"US:MSFT":[]}}`), false, ""); err != nil {
		t.Fatal(err)
	}
	onServer := make(chan state.Change, 8)
	srv.State().Subscribe(func(c state.Change) { onServer <- c })
	wait := func(ch chan state.Change, origin string, keys ...string) {
		t.Helper()
		select {
		case got := <-ch:
			if got.Origin != origin || !slices.Equal(got.Keys, keys) {
				t.Fatalf("%+v; want %s %q", got, origin, keys)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no change of %q by %s", keys, origin)
		}
	}

	own := *c
	own.Fetch = httpFetcher{c.Fetch.(httpFetcher).base, "page"} // the page numbers its PATCHes from 1
	page := remote.Open(ctx, remote.Options{Transport: &own, After: func(time.Duration, func()) func() { return func() {} }})
	if err := page.LoadErr(); err != nil {
		t.Fatal(err)
	}
	inPage := make(chan state.Change, 8)
	page.Subscribe(func(c state.Change) { inPage <- c })

	page.Update("page", func(st *state.State) {
		st.Layout = ptr("2")
		st.Drawings.Set("US:MSFT", []state.Drawing{{ID: ptr("b")}})
		st.Drawings.Delete("US:AAPL")
	})
	wait(inPage, "page", "drawings", "layout")
	if !page.Leave() {
		t.Fatal("a small PATCH with keepalive arrives")
	}
	wait(onServer, "http:page", "drawings", "layout")

	srv.State().Update("desktop", func(st *state.State) {
		st.Watchlists.Set("Main", []string{"US:AAPL", "US:MSFT"})
		st.Drawings.Set("FX:EURUSD", []state.Drawing{})
		st.Layout = nil
	})
	wait(onServer, "desktop", "drawings", "layout", "watchlists")
	// The PATCH's answer may still be on its way to the page. What the page is told then of the keys that
	// the PATCH had isn't taken, and is asked for again after the answer: one change or two.
	page.Remote("desktop", []string{"drawings", "layout", "watchlists"})
	var got []byte
	for told := 0; ; told++ {
		page.View(func(st *state.State) { got, _ = st.Marshal() })
		if same, err := state.SameJSON(got, srv.State().Raw()); err != nil {
			t.Fatal(err)
		} else if same {
			break
		}
		select {
		case c := <-inPage:
			if c.Origin != "desktop" || told > 1 {
				t.Fatalf("change %d: %+v", told, c)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the page has %s, the server %s", got, srv.State().Raw())
		}
	}
	var in map[string]json.RawMessage
	if err := json.Unmarshal(got, &in); err != nil || in["layout"] != nil || string(in["drawings"]) == "" {
		t.Errorf("%s", got)
	}
	if !page.Leave() {
		t.Error("the page has nothing to send")
	}
}

func ptr[T any](v T) *T { return &v }

// gate is a Fetcher that holds the PATCHes back until open is closed, and says when one has come.
type gate struct {
	Fetcher
	open     chan struct{}
	came     chan string // the paths of the PATCHes
	mu       sync.Mutex
	statuses []int // of the PATCHes that were answered
}

func (g *gate) Do(ctx context.Context, req Request) (int, []byte, error) {
	if req.Method != "PATCH" {
		return g.Fetcher.Do(ctx, req)
	}
	g.came <- req.Path
	<-g.open
	status, body, err := g.Fetcher.Do(ctx, req)
	g.mu.Lock()
	g.statuses = append(g.statuses, status)
	g.mu.Unlock()
	return status, body, err
}

// Two pages have read the same list of a symbol and each adds a drawing to it. Whichever PATCH reaches
// the server second was made from a list that the first has replaced: the server refuses it, the page
// reads the drawings again, merges and sends, and both drawings stay. Both orders, on TradeCraft's own
// server.
func TestTwoPagesDrawingsOnTheServer(t *testing.T) {
	for _, late := range []string{"x", "y"} {
		c, srv := clientAndServer(t, nil)
		ctx := context.Background()
		if err := send(c, ctx, []byte(`{"drawings":{"S":[{"id":"a"}],"T":[]}}`), false, ""); err != nil {
			t.Fatal(err)
		}
		never := func(time.Duration, func()) func() { return func() {} } // a save is the test's Save
		gates, pages := map[string]*gate{}, map[string]*remote.Store{}
		var said []string
		var mu sync.Mutex
		for _, id := range []string{"x", "y"} {
			g := &gate{Fetcher: httpFetcher{c.Fetch.(httpFetcher).base, "page" + id}, open: make(chan struct{}), came: make(chan string, 8)}
			own := *c
			own.Fetch = g
			gates[id] = g
			pages[id] = remote.Open(ctx, remote.Options{Transport: &own, After: never, OnError: func(err error) {
				mu.Lock()
				said = append(said, err.Error())
				mu.Unlock()
			}})
			if err := pages[id].LoadErr(); err != nil {
				t.Fatal(err)
			}
			pages[id].Update("page", func(st *state.State) {
				list, _ := st.Drawings.Get("S")
				st.Drawings.Set("S", append(slices.Clone(list), state.Drawing{ID: ptr(id)}))
			})
		}
		first := map[string]string{"x": "y", "y": "x"}[late]
		came := func(id string) string {
			t.Helper()
			select {
			case path := <-gates[id].came:
				return path
			case <-time.After(10 * time.Second):
				t.Fatalf("late %s: no PATCH of page %s", late, id)
				return ""
			}
		}
		stored := func(want string) {
			t.Helper()
			var got []byte
			for range 1000 {
				_, got = srv.State().Drawings()
				if same, _ := state.SameJSON(got, []byte(want)); same {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatalf("late %s: the server has %s; want %s", late, got, want)
		}
		// The late page reads [a] and sends, and its PATCH is on its way while the other page saves.
		pages[late].Save()
		if path := came(late); !strings.HasPrefix(path, "/api/state?n=1&drawingsRev=") {
			t.Fatalf("late %s: the PATCH went to %s", late, path)
		}
		close(gates[first].open)
		pages[first].Save()
		came(first)
		stored(`{"S":[{"id":"a"},{"id":"` + first + `"}],"T":[]}`)
		// It arrives now, and is refused. The page's next one is for the list with the other's drawing.
		close(gates[late].open)
		came(late)
		stored(`{"S":[{"id":"a"},{"id":"` + first + `"},{"id":"` + late + `"}],"T":[]}`)
		// The server has the list before the page has its answer, and Leave doesn't wait for a PATCH of
		// drawings: wait for the answer itself.
		for range 1000 {
			gates[late].mu.Lock()
			n := len(gates[late].statuses)
			gates[late].mu.Unlock()
			if n >= 2 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		for range 1000 {
			if pages[late].Leave() {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		var shown []byte
		pages[late].View(func(st *state.State) { shown, _ = st.Marshal() })
		if same, _ := state.SameJSON(shown, srv.State().Raw()); !same {
			t.Errorf("late %s: the page shows %s, the server has %s", late, shown, srv.State().Raw())
		}
		gates[late].mu.Lock()
		if !slices.Equal(gates[late].statuses, []int{409, 200}) {
			t.Errorf("late %s: its PATCHes were answered with %v", late, gates[late].statuses)
		}
		gates[late].mu.Unlock()
		mu.Lock()
		if len(said) != 0 {
			t.Errorf("late %s: said %q", late, said)
		}
		mu.Unlock()
	}
}

// The transport's read of the drawings, and what a PATCH for an older revision comes back as.
func TestTheDrawingsRevisionOnTheServer(t *testing.T) {
	c, _ := clientAndServer(t, nil)
	ctx := context.Background()
	if h, err := c.Health(ctx); err != nil || !h.DrawingsRev {
		t.Fatalf("%+v, %v", h, err)
	}
	rev, drawings, err := c.Drawings(ctx)
	if err != nil || rev == "" || string(drawings) != "{}" {
		t.Fatalf("%q %s %v", rev, drawings, err)
	}
	if err := send(c, ctx, []byte(`{"drawings":{"S":[{"id":"a"}]}}`), false, rev); err != nil {
		t.Fatal(err)
	}
	err = send(c, ctx, []byte(`{"layout":"2","drawings":{"S":[]}}`), false, rev)
	if !errors.Is(err, remote.ErrDrawingsChanged) || err.Error() != "the drawings changed since this page read them" {
		t.Fatalf("a PATCH for the revision before: %v", err)
	}
	next, drawings, err := c.Drawings(ctx)
	if err != nil || next == rev || string(drawings) != `{"S":[{"id":"a"}]}` {
		t.Fatalf("%q after %q: %s %v", next, rev, drawings, err)
	}
	// Without a revision a 409 is an error like any other.
	if err := send(c, ctx, []byte(`[1]`), false, ""); err == nil || errors.Is(err, remote.ErrDrawingsChanged) {
		t.Fatalf("%v", err)
	}
}

// The layouts go by id in both directions, and the refusal of a patch of the top-level charts is one that
// the page's state knows.
func TestTheStatesTransportWithLayouts(t *testing.T) {
	c, srv := clientAndServer(t, nil)
	rec := &recorder{Fetcher: c.Fetch}
	c.Fetch = rec
	ctx := context.Background()
	if h, err := c.Health(ctx); err != nil || !h.LayoutsByID {
		t.Fatalf("%+v, %v", h, err)
	}
	if err := send(c, ctx, []byte(`{"layoutId":"A","layouts":{"A":{"name":"a","panes":[{"symbol":"X"}]},"B":{"name":"b"},"é, ü&id=A":{"name":"odd"}}}`), false, ""); err != nil {
		t.Fatal(err)
	}
	if err := send(c, ctx, []byte(`{"layouts":{"B":{"name":"changed"}}}`), false, ""); err != nil {
		t.Fatal(err)
	}
	for want, ids := range map[string][]string{
		`{"layoutId":"A","layouts":{"A":{"name":"a","panes":[{"symbol":"X"}]},"B":{"name":"changed"},"é, ü&id=A":{"name":"odd"}}}`: nil,
		`{"layoutId":"A","layouts":{"B":{"name":"changed"}}}`:                                                                      {"B", "gone"},
		`{"layoutId":"A","layouts":{"é, ü&id=A":{"name":"odd"}}}`:                                                                  {"é, ü&id=A"},
		`{"layoutId":"A","layouts":{"A":{"name":"a","panes":[{"symbol":"X"}]},"B":{"name":"changed"}}}`:                            {"B", "A"},
	} {
		got, err := c.State(ctx, []string{"layouts", "layoutId"}, ids)
		if same, _ := state.SameJSON(got, []byte(want)); err != nil || !same {
			t.Errorf("%q: %s, %v", ids, got, err)
		}
	}
	if got := rec.requests(); !slices.Contains(got, "GET /api/state?keys=layouts,layoutId&id=B&id=gone") {
		t.Errorf("the requests were %q", got)
	}

	// A patch of the top-level charts is refused once the server has layouts.
	before := string(srv.State().Raw())
	err := send(c, ctx, []byte(`{"panes":[{"symbol":"Z"}]}`), false, "")
	if !errors.Is(err, remote.ErrStaleLayout) || errors.Is(err, remote.ErrDrawingsChanged) || !strings.Contains(err.Error(), "reload") {
		t.Errorf("the refusal is %v", err)
	}
	if err := send(c, ctx, []byte(`{"drawings":{"S":[]}}`), false, "none"); !errors.Is(err, remote.ErrDrawingsChanged) || errors.Is(err, remote.ErrStaleLayout) {
		t.Errorf("the refusal of other drawings is %v", err)
	}
	// A patch that the server can't read is refused, which is not "it may have arrived": the page adds no
	// copy of a layout for it. A failure of the server's is no refusal.
	err = send(c, ctx, []byte(`{"layouts":[]}`), false, "")
	if !errors.Is(err, remote.ErrRefused) || errors.Is(err, remote.ErrStaleLayout) || errors.Is(err, remote.ErrDrawingsChanged) {
		t.Errorf("the refusal of a wrong shape is %v", err)
	}
	if got := string(srv.State().Raw()); got != before {
		t.Errorf("a refused patch changed the state: %s", got)
	}
	failing := serveFunc(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	if err := send(failing, ctx, []byte(`{}`), false, ""); err == nil || errors.Is(err, remote.ErrRefused) {
		t.Errorf("a 500 is %v", err)
	}
}

// numbers has the number of the last PATCH that a test's page sent.
var numbers atomic.Uint64

// send is Patch with the next number.
func send(c *Client, ctx context.Context, patch []byte, keepalive bool, rev string) error {
	_, err := c.Patch(ctx, patch, keepalive, rev, numbers.Add(1))
	return err
}

// A page numbers its PATCHes. The answer says which of them the server took, a number that comes after a
// later one is refused as late, and an empty body asks.
func TestPatchesAreNumbered(t *testing.T) {
	c, srv := clientAndServer(t, nil)
	rec := &recorder{Fetcher: c.Fetch}
	c.Fetch = rec
	ctx := context.Background()
	const from = 1 << 40 // above the other tests' numbers: the page's id is the same
	taken, err := c.Patch(ctx, []byte(`{"layout":"2"}`), false, "", from+1)
	if took, known := taken.Took(from + 1); err != nil || !took || !known {
		t.Fatalf("%+v, %v", taken, err)
	}
	taken, err = c.Patch(ctx, []byte(`{"layout":"4","after":{"`+strconv.Itoa(from+1)+`":{"layout":"8"}}}`), true, "", from+3)
	if took, _ := taken.Took(from + 3); err != nil || !took {
		t.Fatalf("%+v, %v", taken, err)
	}
	if got := string(srv.State().Get("layout")); got != `"8"` {
		t.Errorf("the layout is %s", got)
	}
	taken, err = c.Patch(ctx, []byte(`{"layout":"late"}`), false, "", from+2)
	if !errors.Is(err, remote.ErrLate) || errors.Is(err, remote.ErrRefused) {
		t.Errorf("the late PATCH: %v", err)
	}
	// The refusal says what the server knows too, so that a page whose numbers are behind can go on
	// after the highest.
	if took, known := taken.Took(from + 2); taken.Top != from+3 || len(taken.Patches) != 2 || took || !known {
		t.Errorf("with the refusal the server says %+v", taken)
	}
	taken, err = c.Patch(ctx, []byte(`{}`), false, "", from+4)
	if err != nil || len(taken.Patches) != 2 || taken.Top != from+4 {
		t.Errorf("the question: %+v, %v", taken, err)
	}
	if took, known := taken.Took(from + 2); took || !known {
		t.Errorf("of the late one the server says taken %v, known %v", took, known)
	}
	if got := rec.requests(); len(got) != 4 || got[0] != "PATCH /api/state?n="+strconv.Itoa(from+1) || got[1] != "PATCH /api/state?n="+strconv.Itoa(from+3)+" keepalive" {
		t.Errorf("requests %q", got)
	}
	// A server that doesn't say what it took is one from before the numbers: nothing counts as sent.
	old := serveFunc(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"ok":true}`) })
	if _, err := old.Patch(ctx, []byte(`{"layout":"2"}`), false, "", 1); err == nil {
		t.Error("an answer without the taken numbers is no answer")
	}
}

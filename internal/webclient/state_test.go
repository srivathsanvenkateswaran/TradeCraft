package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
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

	h, err := c.Health(ctx)
	if err != nil || h.DataDirID == "" || h.DataDir == "" || !h.DrawingsBySymbol {
		t.Fatalf("%+v, %v", h, err)
	}
	if err := c.Patch(ctx, []byte(`{"layout":"2","mine,yours":1,"a b&c":[1],"drawings":{"US:AAPL":[{"id":"a"}]}}`), false); err != nil {
		t.Fatal(err)
	}
	if err := c.Patch(ctx, []byte(`{"drawings":{"FX:EURUSD":[]}}`), true); err != nil {
		t.Fatal(err)
	}
	for want, keys := range map[string][]string{
		`{"layout":"2","drawings":{"US:AAPL":[{"id":"a"}],"FX:EURUSD":[]},"a b&c":[1],"mine,yours":1}`: nil,
		`{"layout":"2","a b&c":[1]}`: {"a b&c", "nothing", "layout"},
		`{}`:                         {},
	} {
		got, err := c.State(ctx, keys)
		if err != nil || string(got) != want {
			t.Errorf("%q: %s, %v", keys, got, err)
		}
	}
	if got := string(srv.State().Raw()); !strings.Contains(got, `"FX:EURUSD":[]`) {
		t.Errorf("the server has %s", got)
	}
	if got, want := rec.requests(), []string{
		"GET /api/health", "PATCH /api/state", "PATCH /api/state keepalive",
		"GET /api/state", "GET /api/state?keys=a+b%26c,nothing,layout", "GET /api/state?keys=",
	}; !sameSet(got, want) {
		t.Errorf("requests %q", got)
	}

	// What the server refuses is an error with its text.
	if err := c.Patch(ctx, []byte(`[1]`), false); err == nil || err.Error() == "" {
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
	if _, err := c.State(ctx, nil); err == nil || err.Error() != "The state can't be read" {
		t.Errorf("%v", err)
	}
	if err := c.Patch(ctx, []byte(`{}`), false); err == nil || err.Error() != "The state can't be read" {
		t.Errorf("%v", err)
	}
	gone := errors.New("Failed to fetch")
	c = &Client{Fetch: failing{gone}}
	if err := c.Patch(ctx, []byte(`{}`), true); err != gone {
		t.Errorf("%v", err)
	}
}

// A page's state on TradeCraft's own server: what the page changes arrives, and what the desktop app
// changes is taken in. The clock never moves: leaving sends, and the events are the test's.
func TestAPagesStateOnTheServer(t *testing.T) {
	c, srv := clientAndServer(t, nil)
	ctx := context.Background()
	if err := c.Patch(ctx, []byte(`{"layout":"1","watchlists":{"Main":["US:AAPL"]},"drawings":{"US:AAPL":[{"id":"a"}],"US:MSFT":[]}}`), false); err != nil {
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

	page := remote.Open(ctx, remote.Options{Transport: c, After: func(time.Duration, func()) func() { return func() {} }})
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
	wait(onServer, "http", "drawings", "layout")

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

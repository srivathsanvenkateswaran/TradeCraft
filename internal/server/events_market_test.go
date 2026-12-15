package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub"
	"tradecraft/internal/series"
)

// gateWriter is a client that reads only while it is let: a Write waits while hold is set.
type gateWriter struct {
	mu     sync.Mutex
	hold   chan struct{} // nil: writes go through
	events []string      // "state 12", "live k1 …"
	header http.Header
}

func (w *gateWriter) Header() http.Header { return w.header }
func (w *gateWriter) WriteHeader(int)     {}
func (w *gateWriter) Flush()              {}

func (w *gateWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	hold := w.hold
	w.mu.Unlock()
	if hold != nil {
		<-hold
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if s := string(b); strings.HasPrefix(s, "event: ") {
		w.events = append(w.events, strings.TrimSpace(strings.Replace(strings.TrimPrefix(s, "event: "), "\ndata: ", " ", 1)))
	}
	return len(b), nil
}

func (w *gateWriter) stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.hold = make(chan struct{})
}

func (w *gateWriter) letGo() {
	w.mu.Lock()
	defer w.mu.Unlock()
	close(w.hold)
	w.hold = nil
}

func (w *gateWriter) got() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.events...)
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("waited 5 s for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// A page that doesn't read: of each live stream only a few updates wait for it however many come, with the
// newest price last; its state events all arrive; its stream stays open. Only when it is 256 state events
// behind does the stream end, by stage 1c's rule.
func TestSlowPageLosesDataNotState(t *testing.T) {
	e := NewEvents()
	w := &gateWriter{header: http.Header{}}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		e.ServeHTTP(w, httptest.NewRequest("GET", "/api/events?client=page1", nil))
	}()
	waitFor(t, "the stream", func() bool { return e.current("page1") != 0 })
	gen := e.current("page1")
	// One event is written and waits in the client; from then on nothing is read.
	w.stop()
	e.Broadcast("state", "first")
	var resyncs [2]int
	var mu sync.Mutex
	const ticks = 2000
	for i := range ticks {
		for k := range 2 {
			u := hub.Update{State: live.Streaming, Bars: []series.Candle{{Time: int64(60 * i), Close: float64(i)}}}
			e.send("page1", gen, fmt.Sprint("k", k), u, func() { mu.Lock(); resyncs[k]++; mu.Unlock() })
		}
	}
	e.mu.Lock()
	var c *eventStream
	for c = range e.clients {
	}
	waiting := 0
	for _, q := range c.pending {
		waiting += len(q.ups)
	}
	e.mu.Unlock()
	if waiting > 2*marketWaiting {
		t.Errorf("%d updates of two live streams wait for a page that doesn't read, over %d", waiting, 2*marketWaiting)
	}
	// A stream that didn't lose anything keeps the newest price of its bar.
	for i := range 3 {
		e.send("page1", gen, "k2", hub.Update{State: live.Streaming, Bars: []series.Candle{{Time: 60, Close: 4240 + float64(i)}}}, nil)
	}
	for i := range streamQueue - 1 {
		e.Broadcast("state", i)
	}
	if e.current("page1") == 0 {
		t.Fatalf("the stream ended for %d live updates and %d state events", 2*ticks, streamQueue)
	}
	w.letGo()
	waitFor(t, "the events", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return resyncs == [2]int{1, 1}
	})
	// The resyncs are called while the stream is still writing: what was written is counted once all of it is
	// there, or after a second if it never is.
	for until := time.Now().Add(time.Second); time.Now().Before(until); time.Sleep(time.Millisecond) {
		n := 0
		for _, ev := range w.got() {
			if strings.HasPrefix(ev, "live") || strings.HasPrefix(ev, "state ") {
				n++
			}
		}
		if n >= 3+streamQueue {
			break
		}
	}
	lives := 0
	for _, ev := range w.got() {
		if strings.HasPrefix(ev, "live") {
			lives++
			if strings.Contains(ev, "bars") && !strings.Contains(ev, `"close":4242`) {
				t.Errorf("a bar arrived that isn't the newest of its stream: %s", ev)
			}
		}
	}
	if lives != 3 {
		t.Errorf("%d live events arrived, want the state of the two streams that lost updates and the third's newest price", lives)
	}
	states := 0
	for _, ev := range w.got() {
		if strings.HasPrefix(ev, "state ") {
			if states > 0 && ev != fmt.Sprint("state ", states-1) {
				t.Fatalf("state event %d is %q", states, ev)
			}
			states++
		}
	}
	if states != streamQueue {
		t.Errorf("%d of %d state events arrived", states, streamQueue)
	}
	// Too far behind in state events: the stream ends, as before.
	w.stop()
	for i := range streamQueue + 50 {
		e.Broadcast("state", i)
	}
	w.letGo()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream of a page 300 state events behind didn't end")
	}
	if e.current("page1") != 0 {
		t.Error("the ended stream still has the client's id")
	}
}

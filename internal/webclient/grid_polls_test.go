package webclient

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
)

// poolFetcher is the browser's fetch with the browser's limit for HTTP/1.1: six connections to a host, in
// Chrome, Firefox and Safari alike. Every request of the page shares them, its event stream too.
type poolFetcher struct {
	base   string
	client *http.Client
}

func newPoolFetcher(t *testing.T, base string) poolFetcher {
	c := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 6, MaxIdleConnsPerHost: 6}}
	t.Cleanup(c.CloseIdleConnections)
	return poolFetcher{base, c}
}

func (f poolFetcher) Do(ctx context.Context, r Request) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, r.Method, f.base+r.Path, bytes.NewReader(r.Body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("x-qt", "1")
	res, err := f.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, b, err
}

// A page with 16 charts that poll through the server (no socket: a source without one, or a page that has
// none) shares the browser's six connections with its event stream and the request that follows an event.
// The 16 polls come due together, as they do when a grid's charts load together or a hidden page's held
// timers fire at once. A change that somebody else made then reaches the page, with the changed keys,
// within a second, and every chart's price is at most one poll period late.
func TestSixteenPollingChartsKeepTheEventStream(t *testing.T) {
	c, _ := clientAndServer(t, nil)
	srv := c.Fetch.(httpFetcher).base
	f := newPoolFetcher(t, srv)
	page := &Client{Fetch: f}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })

	// The event stream, open first, as the page opens it before its charts load.
	req, _ := http.NewRequestWithContext(ctx, "GET", srv+"/api/events", nil)
	res, err := f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan string, 16)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if name, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				select {
				case events <- name:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	// Sixteen charts, started together. A BINANCE symbol without a socket polls every 3 s (live.PlanFor),
	// the first time one period after the start. Each run has symbols of its own: the server keeps bars it
	// was given, and these must come from the slow network.
	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	start := time.Now()
	var polled [16]atomic.Int64 // when each chart had its first poll's bars, after start
	for i := range 16 {
		feed := page.Live("BINANCE:SLOW"+strings.ToUpper(run)+strconv.Itoa(i)+"USDT", "", "1h", func(u live.Update) {
			if u.Poll {
				polled[i].CompareAndSwap(0, int64(time.Since(start)))
			}
		})
		t.Cleanup(feed.Stop)
	}
	if p := live.PlanFor("BINANCE:SLOWUSDT", "", "1h"); p.Kind != live.Poll || p.Every != 3*time.Second {
		t.Fatalf("the plan is %+v", p)
	}

	// Somebody else changes the state just after the polls came due, when most of them wait for a
	// connection.
	time.Sleep(time.Until(start.Add(3*time.Second + 50*time.Millisecond)))
	changed := time.Now()
	other := &http.Client{}
	patch, _ := http.NewRequest("PATCH", srv+"/api/state", strings.NewReader(`{"settings":{"theme":"light"}}`))
	patch.Header.Set("x-qt", "1")
	if res, err := other.Do(patch); err != nil || res.StatusCode != 200 {
		t.Fatalf("PATCH: %v %v", res, err)
	} else {
		res.Body.Close()
	}
	select {
	case name := <-events:
		if name != "state" {
			t.Fatalf("event %q", name)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event in 5 s")
	}
	// The page asks for the keys that changed, as its state does on an event.
	if _, err := page.State(ctx, []string{"settings"}, nil); err != nil {
		t.Fatal(err)
	}
	took := time.Since(changed)
	t.Logf("the change reached the page after %v", took.Round(time.Millisecond))
	if took > time.Second {
		t.Errorf("the change reached the page after %v, over a second", took.Round(time.Millisecond))
	}

	// Each chart has its first poll's bars within a poll period of when the poll came due.
	time.Sleep(time.Until(start.Add(6*time.Second + 500*time.Millisecond)))
	for i := range polled {
		at := time.Duration(polled[i].Load())
		if at == 0 || at > 6*time.Second {
			t.Errorf("chart %d had its first poll's bars %v after the start, more than a poll period late", i, at.Round(time.Millisecond))
		}
	}
}

// quietConn is a socket that opens and says nothing.
type quietConn struct{}

func (quietConn) Read(ctx context.Context) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() }
func (quietConn) Close()                                   {}

// A socket that has just opened is repaired with one poll of the last bars, which has 10 s to answer before the
// socket is read (live.Feed.repair). It doesn't wait for a turn among the polls: with every turn taken by a slow
// source's polls, the chart still gets its last bars at once.
func TestARepairPollGoesAheadOfThePolls(t *testing.T) {
	c, _ := clientAndServer(t, nil)
	for range maxPolls {
		pollTurns <- struct{}{}
	}
	t.Cleanup(func() {
		for range maxPolls {
			<-pollTurns
		}
	})
	c.Dial = func(context.Context, string) (live.Conn, error) { return quietConn{}, nil }
	got := make(chan time.Duration, 1)
	start := time.Now()
	feed := c.Live("BINANCE:REPAIRUSDT", "Binance", "1h", func(u live.Update) {
		if u.Poll {
			select {
			case got <- time.Since(start):
			default:
			}
		}
	})
	t.Cleanup(feed.Stop)
	select {
	case d := <-got:
		t.Logf("the repair's bars came after %v", d.Round(time.Millisecond))
	case <-time.After(3 * time.Second):
		t.Fatal("no repair in 3 s while the polls' turns were taken")
	}
}

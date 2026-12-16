package webclient

import (
	"bufio"
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/market"
)

// Stage 4's panels on top of a grid's polls (PR 16's T71, Review Focus "six HTTP connections per host"): the
// browser's six connections carry the event stream, 16 polling charts, a screener that pages down its rows
// and the alerts page reading the list and the log, over and over. A state change somebody else made still
// reaches the page within a second.
func TestPanelsAndChartsKeepTheEventStream(t *testing.T) {
	c, _ := clientAndServer(t, nil)
	srv := c.Fetch.(httpFetcher).base
	f := newPoolFetcher(t, srv)
	page := &Client{Fetch: f}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })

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

	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	start := time.Now()
	for i := range 16 {
		feed := page.Live("BINANCE:SLOW"+strings.ToUpper(run)+"P"+strconv.Itoa(i)+"USDT", "", "1h", func(live.Update) {})
		t.Cleanup(feed.Stop)
	}
	// The screener pages down its rows as fast as a wheel asks, and the alerts page reads its list and log, from
	// before the polls come due until the end.
	var screens, alertReads atomic.Int64
	busy := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				fn()
				time.Sleep(10 * time.Millisecond)
			}
		}()
	}
	for _, m := range []string{"crypto-pairs", "us"} {
		busy(func() {
			for off := 0; off < 500 && ctx.Err() == nil; off += 50 {
				page.Market().Screen(ctx, market.ScreenQuery{Market: m, Offset: off, Limit: 50, Sort: "change", Desc: true})
				screens.Add(1)
			}
		})
	}
	busy(func() {
		page.Alerts().List(ctx)
		page.Alerts().Log(ctx)
		alertReads.Add(1)
	})

	time.Sleep(time.Until(start.Add(3*time.Second + 50*time.Millisecond))) // the polls come due together
	changed := time.Now()
	patch, _ := http.NewRequest("PATCH", srv+"/api/state", strings.NewReader(`{"settings":{"theme":"light"}}`))
	patch.Header.Set("x-qt", "1")
	if res, err := (&http.Client{}).Do(patch); err != nil || res.StatusCode != 200 {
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
	if _, err := page.State(ctx, []string{"settings"}, nil); err != nil {
		t.Fatal(err)
	}
	took := time.Since(changed)
	t.Logf("the change reached the page after %v, with %d screener pages and %d alert reads meanwhile", took.Round(time.Millisecond), screens.Load(), alertReads.Load())
	if took > time.Second {
		t.Errorf("the change reached the page after %v, over a second", took.Round(time.Millisecond))
	}
	if screens.Load() == 0 || alertReads.Load() == 0 {
		t.Errorf("the panels asked nothing: %d screener pages, %d alert reads", screens.Load(), alertReads.Load())
	}
}

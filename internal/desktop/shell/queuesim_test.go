package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
)

// queueSymbols is how many symbols the charts of the queue's simulation choose from.
const queueSymbols = 12

// queueBase is around what symbol sym trades at: far enough from the others' for a mixed-up bar to show.
func queueBase(sym string) float64 {
	n, _ := strconv.Atoi(strings.TrimPrefix(sym, "X:Q"))
	return float64(n+1) * 10000
}

// queueAnswer is an answer that the source keeps for a while, and that later requests join while it is under way.
type queueAnswer struct {
	at   time.Time
	bars []series.Candle
	done chan struct{}
}

// queueSource is the market and the source of the queue's simulation. As providers.LoadCandles does, it answers
// from what it answered a moment ago, or joins a request under way, so that a reload's bars can be older than
// those the feed has brought since it was asked for.
type queueSource struct {
	mu            sync.Mutex
	bars          map[string][]series.Candle
	k             int
	gated         bool // answers wait for land
	waiting       []chan error
	running, most int
	entries       map[string]*queueAnswer
	deaf          bool // requests ignore their context, as providers' do
}

func (w *queueSource) snap(sym string, n int) []series.Candle {
	w.mu.Lock()
	defer w.mu.Unlock()
	b := w.bars[sym]
	return slices.Clone(b[max(0, len(b)-n):])
}

func (w *queueSource) answer(ctx context.Context, sym, _ string, n int) ([]series.Candle, bool, error) {
	w.mu.Lock()
	w.running++
	w.most = max(w.most, w.running)
	e := w.entries[sym]
	if e != nil {
		w.mu.Unlock()
		<-e.done
		w.mu.Lock()
		if e.bars != nil && time.Since(e.at) < 15*time.Second {
			w.running--
			w.mu.Unlock()
			return slices.Clone(e.bars), false, nil
		}
	}
	e = &queueAnswer{done: make(chan struct{})}
	w.entries[sym] = e
	var g chan error
	if w.gated {
		g = make(chan error, 1)
		w.waiting = append(w.waiting, g)
	}
	deaf := w.deaf
	w.mu.Unlock()
	b := w.snap(sym, 500)
	var err error
	if g != nil {
		if deaf {
			err = <-g
		} else {
			select {
			case err = <-g:
			case <-ctx.Done():
				err = ctx.Err()
			}
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running--
	if err == nil {
		e.bars, e.at = b, time.Now()
	} else if w.entries[sym] == e {
		delete(w.entries, sym)
	}
	close(e.done)
	if err != nil {
		return nil, false, err
	}
	return slices.Clone(b), false, nil
}

func (w *queueSource) land(r *rand.Rand, fail bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var rest []chan error
	for _, g := range w.waiting {
		if r == nil || r.Intn(2) == 0 {
			if fail {
				g <- errors.New("the source failed")
			} else {
				g <- nil
			}
		} else {
			rest = append(rest, g)
		}
	}
	w.waiting = rest
}

func (w *queueSource) move(bar bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.k++
	for s, b := range w.bars {
		c := b[len(b)-1]
		if bar {
			c.Time += 3600
		}
		c.Close = queueBase(s) + 100 + float64(w.k%800)
		if bar {
			w.bars[s] = append(b, c)
		} else {
			b[len(b)-1] = c
		}
	}
}

// Charts that are hidden, shown, given other symbols, maximized, replayed and fed while their loads, reloads and
// compares wait for each other end with exactly the source's bars, and no more than maxLoads requests ever run
// at once. A short run does a few seeds; TRADECRAFT_QUEUE_SEEDS=250 does that many, and
// TRADECRAFT_QUEUE_FIRST=1001 starts at that one.
func TestLoadQueueSimulation(t *testing.T) {
	n, first := 5, 0
	if testing.Short() { // seed 2 lost a close before the feed counted for a waiting reload
		n = 3
	}
	if v, err := strconv.Atoi(os.Getenv("TRADECRAFT_QUEUE_SEEDS")); err == nil {
		n = v
	}
	if v, err := strconv.Atoi(os.Getenv("TRADECRAFT_QUEUE_FIRST")); err == nil {
		first = v
	}
	for seed := first; seed < first+n; seed++ {
		var msg string
		synctest.Test(t, func(t *testing.T) { msg = simulateQueue(t, int64(seed)) })
		if msg != "" {
			t.Errorf("seed %d: %s", seed, msg)
		}
	}
}

// simulateQueue does what seed says to a window of eight charts, and says what went wrong, "" for nothing.
func simulateQueue(t *testing.T, seed int64) string {
	quiet(t)
	r := rand.New(rand.NewSource(seed))
	w := &queueSource{bars: map[string][]series.Candle{}, entries: map[string]*queueAnswer{}, deaf: r.Intn(2) == 0}
	for i := range queueSymbols {
		s := fmt.Sprintf("X:Q%d", i)
		bs := slices.Clone(openBars)
		for j := range bs {
			c := queueBase(s) + float64(j%20)
			bs[j].Open, bs[j].High, bs[j].Low, bs[j].Close = c, c+1, c-1, c
		}
		w.bars[s] = bs
	}
	var p []string
	for i := range 8 {
		cmp := ""
		if i%3 == 0 {
			cmp = fmt.Sprintf(`,"compare":["X:Q%d"]`, (i+8)%queueSymbols)
		}
		p = append(p, fmt.Sprintf(`{"symbol":"X:Q%d","tf":"1h"%s}`, i%7, cmp)) // two charts have X:Q0
	}
	js := `{"layout":"8c","panes":[` + strings.Join(p, ",") + `]}`
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = w.answer
		f.older = func(_ context.Context, sym, tf string, end int64, n int) (series.Chart, error) {
			return series.Chart{Symbol: sym, Tf: tf, Provider: "Test", Candles: barsBefore(w.snap(sym, 1<<20), end, n)}, nil
		}
	})
	waitCompares(t, ts)
	w.mu.Lock()
	w.gated = true
	w.mu.Unlock()
	up := map[*fakeFeed]int{} // 1: to open; 0: open
	feeds := func(fn func(f *fakeFeed)) {
		for _, f := range ts.data.liveFeeds() {
			if f.stopped() {
				continue
			}
			if _, ok := up[f]; !ok {
				up[f] = r.Intn(2)
				if up[f] == 0 {
					f.out(live.Update{Bars: w.snap(f.symbol, 5), State: live.Streaming, Poll: true})
				}
			}
			fn(f)
		}
	}
	push := func() {
		feeds(func(f *fakeFeed) {
			if up[f] == 0 {
				f.tick(w.snap(f.symbol, 1)[0])
			}
		})
	}
	var trace []string
	tail := func() string { return strings.Join(trace[max(0, len(trace)-40):], " ") }
	each := func(fn func(name, sym string, bars []series.Candle) string) string {
		for i, sl := range ts.slots {
			d := sl.chart.Data()
			if d != nil && len(d.Bars) > 0 {
				if m := fn(fmt.Sprintf("chart %d %s", i, d.Symbol), d.Symbol, d.Bars); m != "" {
					return m
				}
			}
			for _, c := range sl.chart.Compares() {
				if len(c.Bars) == 0 {
					continue
				}
				if m := fn(fmt.Sprintf("chart %d's compare %s", i, c.Symbol), c.Symbol, c.Bars); m != "" {
					return m
				}
			}
		}
		return ""
	}
	check := func() string {
		if w.most > maxLoads {
			return fmt.Sprintf("%d requests at once", w.most)
		}
		return each(func(name, sym string, b []series.Candle) string {
			for i := range b {
				if i > 0 && b[i].Time != b[i-1].Time+3600 {
					return fmt.Sprintf("%s: a hole or a repeat at bar %d of %d", name, i, len(b))
				}
				if b[i].Close < queueBase(sym)-1 || b[i].Close > queueBase(sym)+1000 {
					return fmt.Sprintf("%s has the price %v", name, b[i].Close)
				}
			}
			return ""
		})
	}
	step := func() {
		switch x := r.Intn(44); {
		case x < 8:
			w.move(false)
			push()
			trace = append(trace, "tick")
		case x < 14:
			w.move(true)
			push()
			trace = append(trace, "bar")
		case x < 18:
			feeds(func(f *fakeFeed) {
				if up[f] > 0 {
					up[f] = 0
					f.out(live.Update{Bars: w.snap(f.symbol, 5), State: live.Streaming, Poll: true})
				}
			})
			trace = append(trace, "open")
		case x < 20:
			feeds(func(f *fakeFeed) {
				if r.Intn(2) == 0 {
					up[f] = 1
				}
			})
			trace = append(trace, "drop")
		case x < 23:
			ts.SetHidden(true)
			trace = append(trace, "hide")
		case x < 27:
			ts.SetHidden(false)
			trace = append(trace, "show")
		case x < 29:
			i, s := r.Intn(len(ts.slots)), fmt.Sprintf("X:Q%d", r.Intn(queueSymbols))
			ts.within(ts.slots[i], func() { ts.setSymbol(s) })
			trace = append(trace, fmt.Sprintf("sym%d=%s", i, s))
		case x < 31:
			i := r.Intn(len(ts.slots))
			ts.activate(ts.slots[i])
			trace = append(trace, fmt.Sprintf("active%d", i))
		case x < 32:
			g := []string{"s", "4", "8c", "8c"}[r.Intn(4)]
			ts.setGrid(g)
			trace = append(trace, "grid"+g)
		case x < 33:
			ts.toggleMaximize(ts.cur())
			trace = append(trace, "max")
		case x < 34:
			if ts.rp.has {
				ts.stopReplay()
				trace = append(trace, "unreplay")
			} else if d := ts.chart.Data(); d != nil && len(d.Bars) > 450 && !ts.loadComing() {
				ts.startReplay()
				ts.rp.sess.All = r.Intn(2) == 0
				ts.replayFrom(d.Bars[400].Time+3600, ts.active)
				trace = append(trace, "replay")
			}
		case x < 36:
			w.land(r, true)
			trace = append(trace, "fail")
		case x < 40:
			w.land(r, false)
			trace = append(trace, "land")
		default:
			d := []time.Duration{50 * time.Millisecond, time.Second, 5 * time.Second, 35 * time.Second, 95 * time.Second}[r.Intn(5)]
			time.Sleep(d)
			ts.w.Advance(d)
			trace = append(trace, d.String())
		}
		synctest.Wait()
	}
	for range 60 {
		step()
		if r.Intn(4) != 0 && !ts.Hidden() {
			ts.w.Frame()
			synctest.Wait()
			if m := check(); m != "" {
				return m + " after " + tail()
			}
		}
	}
	ts.SetHidden(false)
	if ts.maximized != nil {
		ts.toggleMaximize(ts.maximized)
	}
	if ts.rp.has || ts.rp.on {
		ts.stopReplay()
	}
	for range 14 {
		w.mu.Lock()
		w.gated = false
		w.mu.Unlock()
		w.land(nil, false)
		ts.Reconnected()
		for range 12 {
			ts.w.Frame()
			synctest.Wait()
		}
		feeds(func(f *fakeFeed) {
			if up[f] > 0 {
				up[f] = 0
				f.out(live.Update{Bars: w.snap(f.symbol, 5), State: live.Streaming, Poll: true})
			}
		})
		push()
		time.Sleep(8 * time.Second)
		ts.w.Advance(8 * time.Second)
		synctest.Wait()
	}
	someFrames(ts, 5)
	push()
	someFrames(ts, 3)
	if n := ts.queue.inFlight(); n != 0 || ts.queue.waitsAny() {
		return fmt.Sprintf("%d in flight, waits %v at the end; %s", n, ts.queue.waitsAny(), tail())
	}
	if m := check(); m != "" {
		return "at the end " + m + "; " + tail()
	}
	for i, sl := range ts.slots {
		if d := sl.chart.Data(); d == nil || len(d.Bars) == 0 || d.Symbol != sl.shown.Symbol || sl.live.feed == nil {
			return fmt.Sprintf("chart %d has no bars, feed or the wrong symbol; %s", i, tail())
		}
	}
	return each(func(name, sym string, got []series.Candle) string {
		truth := w.snap(sym, 1<<20)
		by := map[int64]float64{}
		for _, b := range truth {
			by[b.Time] = b.Close
		}
		last := got[len(got)-1].Time
		if last != truth[len(truth)-1].Time {
			return fmt.Sprintf("%s ends %d bars too early; %s", name, (truth[len(truth)-1].Time-last)/3600, tail())
		}
		for _, b := range got {
			if by[b.Time] != b.Close {
				return fmt.Sprintf("%s: the bar %d before the last closes at %v, the source says %v; %s", name, (last-b.Time)/3600, b.Close, by[b.Time], tail())
			}
		}
		return ""
	})
}

//go:build !js

package shell

import (
	"context"
	"fmt"
	"image"
	"maps"
	"math/rand"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/series"
)

// A random run of a chart and its compare on the real hub, with a fake Binance and a fake clock: the
// connection drops, Binance goes away and the hub polls, the tab is hidden and shown, the symbol changes,
// reloads land late, and another source stands in for Binance and gives way again. After every step the
// chart's bars are one source's, one hour apart and none twice; at the end they are the source's own, to
// the last tick.

// simSymbols are the run's symbols with their prices' floor: a symbol's prices stay within 1,000 of it,
// and a stand-in's are ten times as high, so that no two series' prices can be taken for each other's.
var simSymbols = map[string]float64{"BINANCE:AAAUSDT": 1000, "BINANCE:BBBUSDT": 3000, "BINANCE:CCCUSDT": 5000}

const simStandIn = "Kraken"

// simWorld is what the sources say.
type simWorld struct {
	mu      sync.Mutex
	bars    map[string][]series.Candle // Binance's, by symbol
	standIn bool                       // the stand-in answers the requests for bars; Binance's stream goes on
	gated   bool                       // a chart's load waits until the run lets it land
	late    bool                       // a load that waited answers with the bars of when it landed
	waiting []chan struct{}
	moves   int
}

// of is the last n bars of symbol as provider has them.
func (w *simWorld) of(symbol, provider string, n int) []series.Candle {
	w.mu.Lock()
	defer w.mu.Unlock()
	b := w.bars[symbol]
	b = slices.Clone(b[max(0, len(b)-n):])
	if provider == simStandIn {
		for i := range b {
			b[i].Close *= 10
			b[i].High = b[i].Close
		}
	}
	return b
}

func (w *simWorld) answerer() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.standIn {
		return simStandIn
	}
	return "Binance"
}

// load is a chart's request for bars: it may wait to land, and then answers with the bars of when it was
// asked or of when it landed.
func (w *simWorld) load(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	provider := w.answerer()
	bars := w.of(symbol, provider, limit)
	w.mu.Lock()
	var gate chan struct{}
	if w.gated {
		gate = make(chan struct{})
		w.waiting = append(w.waiting, gate)
	}
	w.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return series.Chart{}, ctx.Err()
		}
		w.mu.Lock()
		late := w.late
		w.mu.Unlock()
		if late {
			provider = w.answerer()
			bars = w.of(symbol, provider, limit)
		}
	}
	return series.Chart{Symbol: symbol, Tf: tf, Provider: provider, Candles: bars, Notes: []string{}}, nil
}

// poll is the hub's request for a stream's last bars.
func (w *simWorld) poll(_ context.Context, symbol, tf string, limit int) (series.Chart, error) {
	provider := w.answerer()
	return series.Chart{Symbol: symbol, Tf: tf, Provider: provider, Candles: w.of(symbol, provider, limit), Notes: []string{}}, nil
}

// land lets the waiting loads through: each with chance one in two, or all of them.
func (w *simWorld) land(r *rand.Rand) {
	w.mu.Lock()
	defer w.mu.Unlock()
	rest := w.waiting[:0]
	for _, g := range w.waiting {
		if r == nil || r.Intn(2) == 0 {
			close(g)
		} else {
			rest = append(rest, g)
		}
	}
	w.waiting = rest
}

// simData is the fake data with the world's bars and the hub's live feeds, as the desktop's data has them.
type simData struct {
	*fakeData
	world *simWorld
	hub   *hub.Hub
}

func (d simData) Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	return d.world.load(ctx, symbol, tf, limit)
}

func (d simData) Live(symbol, provider, tf string, out func(live.Update)) Feed {
	sub := d.hub.Subscribe(hub.Sub{Symbol: symbol, TF: tf, Provider: provider}, 0, func(u hub.Update) {
		out(live.Update{Bars: u.Bars, State: u.State, Poll: u.Poll, Source: u.Source, Gap: u.Gap})
	})
	return &simFeed{sub: sub, done: make(chan struct{})}
}

type simFeed struct {
	sub  *hub.Subscription
	once sync.Once
	done chan struct{}
}

func (f *simFeed) Stop()                 { f.once.Do(func() { f.sub.Cancel(); close(f.done) }) }
func (f *simFeed) Done() <-chan struct{} { return f.done }

// simSeeds is how many seeds a plain run takes; the race detector's run takes 8 (livesim_race_test.go).
var simSeeds = 40

// TestLiveSimulation runs simSeeds seeds, or TRADECRAFT_SIM_SEEDS of them, each on a clock of its own.
func TestLiveSimulation(t *testing.T) {
	n := simSeeds
	if v, err := strconv.Atoi(os.Getenv("TRADECRAFT_SIM_SEEDS")); err == nil {
		n = v
	}
	first := 0
	if v, err := strconv.Atoi(os.Getenv("TRADECRAFT_SIM_FIRST")); err == nil {
		first = v
	}
	bad := 0
	for seed := first; seed < first+n; seed++ {
		var msg string
		synctest.Test(t, func(t *testing.T) { msg = simulate(t, int64(seed)) })
		if msg != "" {
			if bad++; bad <= 5 {
				t.Errorf("seed %d: %s", seed, msg)
			}
		}
	}
	if bad > 5 {
		t.Errorf("%d of %d seeds failed", bad, n)
	}
}

func simulate(t *testing.T, seed int64) string {
	quiet(t)
	r := rand.New(rand.NewSource(seed))
	world := &simWorld{bars: map[string][]series.Candle{}}
	for sym, floor := range simSymbols {
		bars := make([]series.Candle, len(openBars))
		for i, b := range openBars {
			bars[i] = hubtest.Bar(b.Time, floor+float64(i%20))
		}
		world.bars[sym] = bars
	}
	binance := hubtest.NewBinance()
	h := hub.New(hub.Options{Candles: world.poll, Dial: func(ctx context.Context, url string, hd http.Header) (hub.Conn, error) {
		c, err := binance.Dial(ctx, url, hd)
		if err != nil {
			return nil, err
		}
		return c, nil
	}})
	const start = `{"panes":[{"symbol":"BINANCE:AAAUSDT","tf":"1h","compare":["BINANCE:BBBUSDT"]}]}`
	ts := openTestShellWith(t, start, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		cfg.Data = simData{f, world, h}
	})
	waitCompares(t, ts)

	var trace []string
	said := func(format string, args ...any) { trace = append(trace, fmt.Sprintf(format, args...)) }
	tail := func() string { return strings.Join(trace[max(0, len(trace)-30):], " ") }
	// pass lets d go by on the hub's clock and the window's.
	pass := func(d time.Duration) {
		time.Sleep(d)
		ts.w.Advance(d)
		synctest.Wait()
	}
	// push sends each symbol's last bar down Binance's streams, to whoever is subscribed.
	push := func() {
		world.mu.Lock()
		world.moves++
		e := int64(world.moves) * 1000
		last := map[string]series.Candle{}
		for sym, b := range world.bars {
			last[sym] = b[len(b)-1]
		}
		world.mu.Unlock()
		for _, sym := range slices.Sorted(maps.Keys(last)) {
			b := last[sym]
			binance.Push(strings.ToLower(strings.TrimPrefix(sym, "BINANCE:"))+"@kline_1h", b.Time, b.Close, e)
		}
		synctest.Wait()
	}
	// series is what the chart shows: its own bars and its compares'.
	shown := func() map[string][]series.Candle {
		out := map[string][]series.Candle{}
		if d := ts.chart.Data(); d != nil {
			out[d.Symbol] = d.Bars
		}
		for _, c := range ts.chart.Compares() {
			out[c.Symbol+" (compare)"] = c.Bars
		}
		return out
	}
	// check is what holds after every frame: each series is one symbol's from one source, an hour apart.
	check := func() string {
		all := shown()
		for _, name := range slices.Sorted(maps.Keys(all)) {
			bars := all[name]
			floor := simSymbols[strings.TrimSuffix(name, " (compare)")]
			if len(bars) == 0 {
				continue
			}
			top := floor + 1000
			if bars[0].Close >= floor*10 {
				floor, top = floor*10, top*10
			}
			for i, b := range bars {
				if i > 0 && b.Time != bars[i-1].Time+3600 {
					return fmt.Sprintf("%s: bar %d opens at %d after one at %d", name, i, b.Time, bars[i-1].Time)
				}
				if b.Close < floor || b.Close >= top {
					return fmt.Sprintf("%s: bar %d of %d closes at %v, which isn't its source's (from %v)", name, i, len(bars), b.Close, floor)
				}
			}
		}
		return ""
	}
	step := func() {
		switch x := r.Intn(40); {
		case x < 9: // the last bar moves
			world.mu.Lock()
			for sym, b := range world.bars {
				b[len(b)-1].Close = simSymbols[sym] + 100 + float64(world.moves%800)
				b[len(b)-1].High = b[len(b)-1].Close
			}
			world.mu.Unlock()
			push()
			said("tick")
		case x < 14: // a new bar opens
			world.mu.Lock()
			for sym, b := range world.bars {
				world.bars[sym] = append(b, hubtest.Bar(b[len(b)-1].Time+3600, simSymbols[sym]+100+float64(world.moves%800)))
			}
			world.mu.Unlock()
			push()
			said("bar")
		case x < 17: // the connection drops
			for _, c := range binance.Open() {
				c.Close()
			}
			said("drop")
		case x < 19: // Binance can't be reached, or can again
			down := r.Intn(2) == 0
			binance.Do(func() { binance.Down["*"] = down })
			if down {
				for _, c := range binance.Open() {
					c.Close()
				}
			}
			said("down=%v", down)
		case x < 21:
			ts.SetHidden(true)
			said("hide")
		case x < 24:
			ts.SetHidden(false)
			said("show")
		case x < 26:
			sym := []string{"BINANCE:AAAUSDT", "BINANCE:CCCUSDT"}[r.Intn(2)]
			ts.setSymbol(sym)
			said("symbol=%s", sym[8:11])
		case x < 28: // loads wait from now on, or don't
			world.mu.Lock()
			world.gated, world.late = r.Intn(3) != 0, r.Intn(2) == 0
			world.mu.Unlock()
			said("gated")
		case x < 32:
			world.land(r)
			said("land")
		case x < 33: // another source answers for Binance, or Binance again
			world.mu.Lock()
			world.standIn = !world.standIn
			world.mu.Unlock()
			said("standin")
		default:
			d := []time.Duration{10 * time.Millisecond, 300 * time.Millisecond, time.Second, 4 * time.Second, 11 * time.Second, 35 * time.Second}[r.Intn(6)]
			pass(d)
			said("%v", d)
		}
		synctest.Wait()
	}
	fail := ""
	for range 60 {
		step()
		if r.Intn(4) != 0 && !ts.Hidden() {
			ts.w.Frame()
			synctest.Wait()
			if fail = check(); fail != "" {
				fail += " after " + tail()
				break
			}
		}
	}
	if fail == "" {
		// Everything settles: Binance is back, the loads land, a load that failed because it waited too long
		// is tried again (the Retry button, or the page's stream opening), and the 30 s between two reloads
		// pass.
		binance.Do(func() { binance.Down["*"] = false })
		world.mu.Lock()
		world.gated = false
		world.mu.Unlock()
		world.land(nil)
		ts.SetHidden(false)
		for range 16 {
			ts.Reconnected()
			ts.w.Frame()
			pass(5 * time.Second)
			push()
		}
		waitCompares(t, ts)
		push()
		pass(time.Second)
		someFrames(ts, 3)
		if fail = check(); fail != "" {
			fail = "at the end, " + fail
		}
	}
	if fail == "" {
		all := shown()
		for _, name := range slices.Sorted(maps.Keys(all)) {
			got := all[name]
			sym := strings.TrimSuffix(name, " (compare)")
			provider := "Binance"
			if len(got) > 0 && got[0].Close >= simSymbols[sym]*10 {
				provider = simStandIn
			}
			want := world.of(sym, provider, len(got))
			if len(got) == 0 {
				fail = fmt.Sprintf("%s has no bars (%s, loaded %v, err %v); %s", name, simDebug(ts), ts.loaded, ts.loadErr, tail())
				break
			}
			if got[len(got)-1].Time != want[len(want)-1].Time {
				fail = fmt.Sprintf("%s doesn't end at the source's last bar (%d bars behind, %s, hub %+v, provider %s); %s", name, (want[len(want)-1].Time-got[len(got)-1].Time)/3600, simDebug(ts), h.Stats(), provider, tail())
				break
			}
			for i := range got {
				if got[i] != want[i] {
					fail = fmt.Sprintf("%s from %s: the bar %d before the last is %+v, the source says %+v; %s", name, provider, len(got)-1-i, got[i], want[i], tail())
					break
				}
			}
		}
		if len(shown()) != 2 {
			fail = fmt.Sprintf("the chart shows %d series, want its own and one compare; %s", len(shown()), tail())
		}
		if st := h.Stats(); fail == "" && (st.Subscribers != 2 || st.Sockets["binance"].Connections > 1) {
			fail = fmt.Sprintf("a chart and a compare are %d subscribers on %d connections; %s", st.Subscribers, st.Sockets["binance"].Connections, tail())
		}
	}
	// Nothing of the hub is left once the shell has closed, without the hub being told to stop.
	ts.Close()
	time.Sleep(time.Minute)
	synctest.Wait()
	if st := h.Stats(); fail == "" && (st.Subscribers != 0 || h.Tasks() != 0 || len(binance.Open()) != 0) {
		fail = fmt.Sprintf("after the shell closed: %d subscribers, %d goroutines of the hub, %d open connections; %s", st.Subscribers, h.Tasks(), len(binance.Open()), tail())
	}
	if fail == "" {
		before := t.Failed()
		binance.CheckLimits(t)
		if t.Failed() && !before {
			fail = "Binance's limits were broken; " + tail()
		}
	}
	h.Close()
	world.land(nil)
	<-h.Done()
	return fail
}

func simDebug(ts *testShell) string {
	l := &ts.live
	out := fmt.Sprintf("feed %v gen %d state %v moved %v reloading %v reloaded %v ago, hidden %v, queued %d missing %d during %d", l.feed != nil, l.gen, l.state, l.moved, l.reloads.Busy(), ts.w.Now().Sub(l.reloaded), ts.Hidden(), len(l.queue), len(l.missing), len(l.during))
	for _, it := range ts.compare.items {
		out += fmt.Sprintf("; compare %s: %d bars from %q, loaded %v, err %v, refreshing %v, resume %v, moved %v, feed %v, busy %v, key %+v, now %+v", it.sym, len(it.bars), it.provider, it.loaded, it.err, it.refreshing, it.resume, it.moved, it.feed != nil, it.load.Busy(), it.key, ts.compareKey())
	}
	return out
}

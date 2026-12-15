package main

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/hub"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/series"
)

// hubData is data whose charts Binance served, from memory, with the desktop's own live feeds: the hub's.
type hubData struct {
	offlineData
	p *providerData
}

func newHubData() hubData { return hubData{p: &providerData{}} }

func (hubData) Candles(_ context.Context, symbol, tf string, limit int) (series.Chart, error) {
	bars := make([]series.Candle, 50)
	for i := range bars {
		bars[i] = series.Candle{Time: int64(3600 * (i + 1)), Open: 10, High: 12, Low: 9, Close: 11, Volume: 5}
	}
	return series.Chart{Symbol: symbol, Tf: tf, Provider: "Binance", Candles: bars, Notes: []string{}}, nil
}

func (d hubData) useHub(h *hub.Hub) { d.p.useHub(h) }

func (d hubData) Live(symbol, provider, tf string, out func(live.Update)) shell.Feed {
	return d.p.Live(symbol, provider, tf, out)
}

// fakeLive has the desktop's hub talk to a fake Binance and a fake source of bars until the test ends.
func fakeLive(t *testing.T) (*hubtest.Binance, *hubtest.Candles) {
	t.Helper()
	f, c := hubtest.NewBinance(), hubtest.NewCandles()
	old := liveOptions
	liveOptions = &hub.Options{Candles: c.Load, Dial: func(ctx context.Context, url string, h http.Header) (hub.Conn, error) {
		conn, err := f.Dial(ctx, url, h)
		if err != nil {
			return nil, err
		}
		return conn, nil
	}}
	t.Cleanup(func() { liveOptions = old })
	return f, c
}

// framesUntil draws frames until ok, for at most 10 s.
func framesUntil(t *testing.T, what string, screens []*kittest.Window, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		for _, s := range screens {
			s.Frame()
		}
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 10 s for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// streamsOf is the streams of the fake's open connections.
func streamsOf(f *hubtest.Binance) []string {
	var out []string
	for _, c := range f.Open() {
		out = append(out, c.Streams()...)
	}
	slices.Sort(out)
	return out
}

const oneBinanceTab = `{"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"opened":9}}}`

// The desktop's charts get their live bars from the hub: one stream on the hub's connection, no socket of
// the chart's own, and the stream's bar on the chart.
func TestTheDesktopUsesTheHub(t *testing.T) {
	f, c := fakeLive(t)
	c.Set("BINANCE:BTCUSDT", hubtest.Bar(3600*50, 11))
	var own atomic.Int32
	oldClient := live.HTTPClient
	live.HTTPClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		own.Add(1)
		return nil, http.ErrHandlerTimeout
	})}
	t.Cleanup(func() { live.HTTPClient = oldClient })
	d, _, _ := deskOn(t, oneBinanceTab, "", newHubData(), mainScreen)
	screens := []*kittest.Window{screenOf(t, d.wins[0])}
	framesUntil(t, "the stream", screens, func() bool { return slices.Equal(streamsOf(f), []string{"btcusdt@kline_1h"}) })
	sh := d.wins[0].shown().sh
	framesUntil(t, "the stream's bar on the chart", screens, func() bool {
		f.Push("btcusdt@kline_1h", 3600*50, 4242, time.Now().UnixMilli())
		bars := sh.Chart().Data().Bars
		return bars[len(bars)-1].Close == 4242
	})
	if n := own.Load(); n != 0 {
		t.Errorf("the chart dialled %d sockets of its own", n)
	}
	if st := d.srv.Hub().Stats(); st.Subscribers != 1 || st.Sockets["binance"].Connections != 1 || f.DialCount() != 1 {
		t.Errorf("the hub counts %+v after %d dials", st, f.DialCount())
	}
	f.CheckLimits(t)
}

type roundTrip func(*http.Request) (*http.Response, error)

func (r roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

// Layout A has one chart; layout B has the same symbol and a compare.
const hubLayouts = `{"layoutId":"B","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"BINANCE:SOLUSDT","tf":"1h"}],"active":0,"opened":5},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","compare":["BINANCE:ETHUSDT"]}],"active":0,"opened":9}}}`

// Two windows whose shown tabs have the same chart: one upstream stream for both shells.
func TestTwoTabsShareOneStream(t *testing.T) {
	f, _ := fakeLive(t)
	d, _, _ := deskOn(t, hubLayouts, twoWindows, newHubData(), mainScreen, sideScreen)
	screens := []*kittest.Window{screenOf(t, d.wins[0]), screenOf(t, d.wins[1])}
	want := []string{"btcusdt@kline_1h", "ethusdt@kline_1h"}
	framesUntil(t, "both windows' streams", screens, func() bool {
		return slices.Equal(streamsOf(f), want) && d.srv.Hub().Stats().Subscribers == 4
	})
	if st := d.srv.Hub().Stats(); st.Streams != 2 || st.Sockets["binance"].Connections != 1 || len(f.All()) != 1 {
		t.Errorf("two shells on one chart and its compare: the hub counts %+v, and %d connections were opened", st, len(f.All()))
	}
	// Closing one window leaves the other's streams; the last one's close drops them and the connection.
	d.windowClosed(d.wins[1])
	framesUntil(t, "the closed window's subscriptions to end", screens[:1], func() bool { return d.srv.Hub().Stats().Subscribers == 2 })
	if !slices.Equal(streamsOf(f), want) {
		t.Errorf("with one window left the connection carries %v", streamsOf(f))
	}
	f.CheckLimits(t)
}

// A hidden tab asks the hub for nothing: its chart's and its compare's subscriptions end, and come back
// when it is shown. Closing the app leaves nothing of the hub behind.
func TestAHiddenTabLeavesTheHub(t *testing.T) {
	f, _ := fakeLive(t)
	const prefs = `{"windows":[{"frame":[100,80,1000,700],"mode":"windowed","tabs":[{"layout":"A"},{"layout":"B"}],"active":1}]}`
	d, _, _ := deskOn(t, hubLayouts, prefs, newHubData(), mainScreen)
	w := d.wins[0]
	screens := []*kittest.Window{screenOf(t, w)}
	shown := []string{"btcusdt@kline_1h", "ethusdt@kline_1h"}
	framesUntil(t, "tab B's streams", screens, func() bool { return slices.Equal(streamsOf(f), shown) })
	w.show(0)
	framesUntil(t, "tab A's stream alone", screens, func() bool { return slices.Equal(streamsOf(f), []string{"solusdt@kline_1h"}) })
	if st := d.srv.Hub().Stats(); st.Subscribers != 1 {
		t.Errorf("with tab B hidden the hub counts %+v", st)
	}
	w.show(1)
	framesUntil(t, "tab B's streams again", screens, func() bool { return slices.Equal(streamsOf(f), shown) })
	if n := len(f.All()); n != 1 {
		t.Errorf("%d connections were opened for three tab changes, want 1", n)
	}
	f.CheckLimits(t)
	h := d.srv.Hub()
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.Done():
	case <-time.After(5 * time.Second):
		t.Fatalf("%d goroutines of the hub are left after the app closed", h.Tasks())
	}
	if n := len(f.Open()); n != 0 {
		t.Errorf("%d connections are open after the app closed", n)
	}
}

// Closing the app never waits on the network: with a dial that hangs and a source that doesn't answer,
// the app has stopped long before either would give up.
func TestClosingTheAppDoesntWaitForTheNetwork(t *testing.T) {
	f, c := fakeLive(t)
	f.Do(func() { f.Hang = true })
	c.Block = make(chan struct{})
	d, _, _ := deskOn(t, oneBinanceTab, "", newHubData(), mainScreen)
	screens := []*kittest.Window{screenOf(t, d.wins[0])}
	framesUntil(t, "the dial", screens, func() bool { return f.DialCount() == 1 })
	h := d.srv.Hub()
	start := time.Now()
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("closing took %v with a dial under way", took)
	}
	select {
	case <-h.Done():
	case <-time.After(5 * time.Second):
		t.Fatalf("%d goroutines of the hub are left", h.Tasks())
	}
}

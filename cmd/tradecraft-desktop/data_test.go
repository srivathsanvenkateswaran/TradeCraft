package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
)

var _ shell.Data = providerData{}

func TestDataConvertsProviderTypes(t *testing.T) {
	syms := symbolsOf([]providers.SearchResult{
		{Symbol: "BINANCE:ETHUSDT", Name: "Ethereum", Type: "crypto", Exchange: "Binance"},
		{Symbol: "US:AAPL", Name: "Apple Inc.", Type: "stock", Exchange: "Nasdaq"},
	})
	want := []shell.Symbol{
		{ID: "BINANCE:ETHUSDT", Name: "Ethereum", Type: "crypto", Exchange: "Binance"},
		{ID: "US:AAPL", Name: "Apple Inc.", Type: "stock", Exchange: "Nasdaq"},
	}
	if !reflect.DeepEqual(syms, want) {
		t.Errorf("symbols %+v", syms)
	}
	if s := symbolsOf([]providers.SearchResult{}); s == nil || len(s) != 0 {
		t.Errorf("no results are %#v, want an empty list", s)
	}

	quotes := quotesOf(map[string]providers.Quote{
		"US:AAPL":  {Price: 184.88, ChangePct: -0.5, Volume: 1e6, Status: json.RawMessage(`"open"`)},
		"US:NOPE":  {Error: "no such symbol"},
		"FX:EURUS": {Price: 1.08},
	})
	wantQ := map[string]shell.Quote{
		"US:AAPL":  {Price: 184.88, ChangePct: -0.5},
		"US:NOPE":  {Err: "no such symbol"},
		"FX:EURUS": {Price: 1.08},
	}
	if !reflect.DeepEqual(quotes, wantQ) {
		t.Errorf("quotes %+v", quotes)
	}

	sources := sourcesOf(map[string]providers.HealthEntry{
		"Binance": {OK: true, At: "2026-12-07T16:00:00Z"},
		"Yahoo":   {OK: false, At: "2026-12-07T16:00:00Z", Error: "HTTP 429"},
	})
	wantS := map[string]shell.Source{"Binance": {OK: true}, "Yahoo": {OK: false, Error: "HTTP 429"}}
	if !reflect.DeepEqual(sources, wantS) {
		t.Errorf("sources %+v", sources)
	}
}

// The shell's types read the JSON of the routes they stand for, which is what the web version gets.
func TestShellTypesReadTheRoutesJSON(t *testing.T) {
	b, _ := json.Marshal(providers.SearchResult{Symbol: "BINANCE:ETHUSDT", Name: "Ethereum", Type: "crypto", Exchange: "Binance"})
	var s shell.Symbol
	if err := json.Unmarshal(b, &s); err != nil || s != (shell.Symbol{ID: "BINANCE:ETHUSDT", Name: "Ethereum", Type: "crypto", Exchange: "Binance"}) {
		t.Errorf("%s read as %+v, %v", b, s, err)
	}
	for _, tc := range []struct {
		q    providers.Quote
		want shell.Quote
	}{
		{providers.Quote{Price: 2, ChangePct: 1.5, Volume: 3}, shell.Quote{Price: 2, ChangePct: 1.5}},
		{providers.Quote{Error: "bad"}, shell.Quote{Err: "bad"}},
	} {
		b, _ := json.Marshal(tc.q)
		var q shell.Quote
		if err := json.Unmarshal(b, &q); err != nil || q != tc.want {
			t.Errorf("%s read as %+v, %v", b, q, err)
		}
	}
	b, _ = json.Marshal(providers.HealthEntry{OK: false, At: "x", Error: "down"})
	var src shell.Source
	if err := json.Unmarshal(b, &src); err != nil || src != (shell.Source{Error: "down"}) {
		t.Errorf("%s read as %+v, %v", b, src, err)
	}
}

// Live follows live.PlanFor: Binance's own BTCUSDT on 1h dials the spot host's kline stream. The dial waits
// until the feed is stopped, so nothing reaches the network.
func TestLiveUsesThePlan(t *testing.T) {
	urls := make(chan string, 1)
	dial := func(ctx context.Context, url string) (live.Conn, error) {
		urls <- url
		<-ctx.Done()
		return nil, ctx.Err()
	}
	f := providerData{dial: dial}.Live("BINANCE:BTCUSDT", "Binance", "1h", func(live.Update) {})
	defer func() {
		f.Stop()
		select {
		case <-f.Done():
		case <-time.After(5 * time.Second):
			t.Error("the feed didn't end")
		}
	}()
	select {
	case got := <-urls:
		if want := "wss://stream.binance.com:9443/ws/btcusdt@kline_1h"; got != want {
			t.Errorf("dialled %s, want %s", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was dialled")
	}
}

// The desktop asks the providers in this process for older bars: the offline fixture's here, and Kraken,
// which can't take an end time, says so as the shell's ErrNoHistory.
func TestProviderDataBefore(t *testing.T) {
	httpx.Offline = true
	oldDir := providers.FixtureDir
	providers.FixtureDir = filepath.Join("..", "..", "quant-terminal", "test", "fixtures")
	t.Cleanup(func() { httpx.Offline, providers.FixtureDir = false, oldDir })
	ctx := context.Background()
	all, err := providerData{}.Candles(ctx, "BINANCE:BTCUSDT", "1D", 1000)
	if err != nil {
		t.Fatal(err)
	}
	end := all.Candles[len(all.Candles)-10].Time
	ch, err := providerData{}.CandlesBefore(ctx, "BINANCE:BTCUSDT", "1D", end, 50)
	if err != nil || len(ch.Candles) != 50 || ch.Candles[49] != all.Candles[len(all.Candles)-11] {
		t.Fatalf("%d bars, %v", len(ch.Candles), err)
	}

	httpx.Offline = false
	oldNet := httpx.Client.Transport
	httpx.Client.Transport = noNetwork{} // Kraken's answer comes before any request; this makes sure
	t.Cleanup(func() { httpx.Client.Transport = oldNet })
	if _, err := (providerData{}).CandlesBefore(ctx, "KRAKEN:XBTUSD", "1D", end, 50); !errors.Is(err, shell.ErrNoHistory) {
		t.Errorf("Kraken: %v, want shell.ErrNoHistory", err)
	}
}

// noNetwork refuses every request.
type noNetwork struct{}

func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no network in tests")
}

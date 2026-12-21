package providers

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

func TestEveryProviderDeclares(t *testing.T) {
	seen := map[string]bool{}
	all := All()
	if len(all) < 15 {
		t.Fatalf("%d providers registered", len(all))
	}
	for _, p := range all {
		id := p.ID()
		if id == "" || seen[id] {
			t.Errorf("provider id %q is empty or repeated", id)
		}
		seen[id] = true
		d := p.Declare(nil)
		if d.Name == "" {
			t.Errorf("%s has no name", id)
		}
		if len(d.Serves) == 0 {
			t.Errorf("%s serves nothing", id)
		}
		if len(d.Limits) == 0 {
			t.Errorf("%s has no limit", id)
		}
		for _, l := range d.Limits {
			if l.N <= 0 || l.Per <= 0 {
				t.Errorf("%s has a limit of %d per %s", id, l.N, l.Per)
			}
		}
	}
	for _, id := range []string{"binance", "binance-futures", "bybit", "blofin", "coinbase", "kraken", "yahoo", "nasdaq",
		"deriv", "alpaca", "massive", "oanda", "coingecko", "forexfactory", "rss", "csv"} {
		if !seen[id] {
			t.Errorf("no provider %q", id)
		}
	}
}

func ids(ps []Provider) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID()
	}
	return out
}

func TestChainForFollowsRankAndKeys(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	cases := []struct {
		class AssetClass
		kind  Kind
		tf    string
		want  []string
	}{
		{Crypto, Bars, "1D", []string{"binance", "coinbase", "kraken"}},
		{CryptoPerp, Bars, "1D", []string{"binance-futures", "bybit", "blofin"}},
		{USStock, Bars, "1D", []string{"nasdaq", "yahoo"}},
		{USStock, Bars, "5m", []string{"yahoo", "nasdaq"}},
		{Forex, Bars, "1D", []string{"deriv", "yahoo", "binance", "coinbase", "kraken"}},
		{CMEFutures, Bars, "1D", []string{"yahoo"}},
		{Synthetic, Bars, "1D", []string{"deriv"}},
		{CSV, Bars, "1D", []string{"csv"}},
		{Global, Bars, "1D", []string{"yahoo"}},
	}
	for _, c := range cases {
		if got := ids(ChainForTf(c.class, c.kind, c.tf, true)); !slices.Equal(got, c.want) {
			t.Errorf("%s %s %s: %q, want %q", c.class, c.kind, c.tf, got, c.want)
		}
	}
	writeFeeds(t, alpacaAndOanda)
	defer writeFeeds(t, nil)
	if got := ids(ChainForTf(USStock, Bars, "1D", true)); !slices.Equal(got, []string{"alpaca", "nasdaq", "yahoo"}) {
		t.Errorf("US stocks with an Alpaca key: %q", got)
	}
	if got := ids(ChainFor(Forex, Bars, true)); got[0] != "oanda" {
		t.Errorf("forex with an OANDA token: %q", got)
	}
}

func TestMassiveNeverServesAChart(t *testing.T) {
	resetState()
	writeFeeds(t, map[string]any{"polygon": map[string]string{"apiKey": feedKeys["apiKey"], "plan": "stocks-basic"}})
	defer writeFeeds(t, nil)
	if got := ids(ChainForTf(USStock, Bars, "1D", true)); slices.Contains(got, "massive") {
		t.Fatalf("the interactive bars chain has Massive on its free plan: %q", got)
	}
	if got := ids(ChainForTf(USStock, Bars, "1D", false)); !slices.Contains(got, "massive") {
		t.Fatalf("the background chain lacks Massive: %q", got)
	}
	ch, err := loadCandles(context.Background(), sym("US", "AAPL"), "1D", 10, 0)
	if err == nil && ch.Provider == "Polygon" {
		t.Fatal("Polygon served a chart on the free plan")
	}
	for _, c := range callList() {
		if c.host == "api.massive.com" {
			t.Fatalf("a chart asked Massive: %s", c.url)
		}
	}
}

func TestAStandInSaysSo(t *testing.T) {
	resetState()
	setHandler(baseHandler)
	setMode(binanceBlocked)
	defer setMode(map[string]any{})
	ch := candles(t, "BINANCE:BTCUSDT", "1D", 100)
	if ch.Provider != "Coinbase" {
		t.Fatalf("provider %q", ch.Provider)
	}
	if !slices.Equal(ch.Notes, []string{"Binance isn't answering right now, so this chart uses Coinbase."}) {
		t.Errorf("notes %q", ch.Notes)
	}
	f := ch.Freshness
	if f.Kind != series.StandIn || f.Source != "Coinbase" || !strings.Contains(f.Reason, "BTC-USD") {
		t.Errorf("freshness %+v", f)
	}
}

func TestBinanceServesLive(t *testing.T) {
	resetState()
	setHandler(binanceKlines(1500000000, 86400))
	ch := candles(t, "BINANCE:BTCUSDT", "1D", 10)
	if ch.Provider != "Binance" || ch.Freshness != (series.Freshness{Kind: series.Live, Source: "Binance"}) {
		t.Fatalf("provider %q, freshness %+v", ch.Provider, ch.Freshness)
	}
}

func TestYahooFuturesAreDelayedTen(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	setHandler(yahooChartAnswer(time.Now().Unix()-1000*86400, 86400))
	ch := candles(t, "CME:NQ1!", "1D", 10)
	if ch.Provider != "Yahoo (delayed)" {
		t.Fatalf("provider %q", ch.Provider)
	}
	f := ch.Freshness
	if f.Kind != series.Delayed || f.DelayMin != 10 || f.Source != "Yahoo" || f.Reason == "" || f.Fix != "massive" {
		t.Fatalf("freshness %+v", f)
	}
	// Yahoo's stocks wait for the measurements (stage 4's TM5): unknown until then.
	stock := candles(t, "YAHOO:^FTSE", "1D", 10)
	if stock.Freshness.Kind != series.UnknownDelay {
		t.Fatalf("Yahoo's ^FTSE freshness %+v", stock.Freshness)
	}
}

func TestQuotesUseTheChain(t *testing.T) {
	if got := ids(ChainFor(Crypto, Quotes, true)); !slices.Equal(got, []string{"binance"}) {
		t.Errorf("crypto quotes: %q", got)
	}
	if got := ids(ChainFor(USStock, Quotes, true)); !slices.Equal(got, []string{"nasdaq"}) {
		t.Errorf("US quotes: %q", got)
	}
	resetState()
	setHandler(failEverything)
	GetQuotes(context.Background(), []string{"BINANCE:BTCUSDT", "US:AAPL"})
	// Today's order: Binance's batch, then Nasdaq's, then each symbol's own chart.
	var hosts []string
	for _, c := range callList() {
		if len(hosts) == 0 || hosts[len(hosts)-1] != c.host {
			hosts = append(hosts, c.host)
		}
	}
	firstNasdaq := slices.Index(hosts, "api.nasdaq.com")
	firstBinance := slices.IndexFunc(hosts, func(h string) bool { return strings.Contains(h, "binance") })
	if firstBinance < 0 || firstNasdaq < 0 || firstBinance > firstNasdaq {
		t.Fatalf("hosts asked %q", hosts)
	}
}

func TestScreenerAndSearchUseTheChain(t *testing.T) {
	if got := ids(ChainFor(Crypto, Screener, true)); !slices.Equal(got, []string{"binance", "kraken"}) {
		t.Errorf("crypto screener: %q", got)
	}
	if got := ids(ChainFor(USStock, Screener, true)); !slices.Equal(got, []string{"nasdaq"}) {
		t.Errorf("US screener: %q", got)
	}
	if got := ids(ChainFor(USStock, Catalogue, true)); !slices.Equal(got, []string{"nasdaq", "yahoo"}) {
		t.Errorf("search: %q", got)
	}
}

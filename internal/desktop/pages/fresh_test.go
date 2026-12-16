package pages

import (
	"strings"
	"testing"

	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// One case per kind: the letter the watchlist shows after the symbol, and the legend's word.
func TestTheLettersByKind(t *testing.T) {
	for _, c := range []struct {
		f      series.Freshness
		letter string
		show   bool
		pill   string
	}{
		{series.Freshness{}, "", false, ""},
		{series.Freshness{Kind: series.Live}, "", false, ""},
		{series.Freshness{Kind: series.LivePartial, Venue: "IEX"}, "", false, ""},
		{series.Freshness{Kind: series.Delayed, DelayMin: 10}, "D", true, "10 min delayed"},
		{series.Freshness{Kind: series.EndOfDay}, "D", true, "End of day"},
		{series.Freshness{Kind: series.UnknownDelay}, "D", true, "Delayed"},
		{series.Freshness{Kind: series.StandIn}, "S", true, "Stand-in"},
		{series.Freshness{Kind: series.Indicative}, "I", true, "Indicative data"},
		{series.Freshness{Kind: series.NotExchange}, "I", true, "Not exchange data"},
		{series.Freshness{Kind: "a kind of a later version"}, "", false, ""},
	} {
		letter, show := FreshMark(c.f)
		if letter != c.letter || show != c.show {
			t.Errorf("%q: the letter is %q, shown %v; want %q, %v", c.f.Kind, letter, show, c.letter, c.show)
		}
		if got := FreshPill(c.f); got != c.pill {
			t.Errorf("%q: the legend's word is %q, want %q", c.f.Kind, got, c.pill)
		}
		if tip := FreshTip(c.f); (tip != "") != c.show {
			t.Errorf("%q: the tooltip is %q, and the mark shows: %v", c.f.Kind, tip, c.show)
		}
	}
}

// The tooltip is our sentence: what the data is, who sent it, why, and whose key would make it better.
func TestTheTooltipNamesSourceReasonAndFix(t *testing.T) {
	for _, c := range []struct {
		f    series.Freshness
		want string
	}{
		{series.Freshness{Kind: series.Delayed, DelayMin: 10, Source: "Yahoo", Reason: "CME charges for live futures data", Fix: "massive"},
			"Delayed 10 minutes, from Yahoo: CME charges for live futures data. A key from Massive makes it live."},
		{series.Freshness{Kind: series.Delayed, DelayMin: 1, Source: "Yahoo"}, "Delayed 1 minute, from Yahoo."},
		{series.Freshness{Kind: series.Delayed, DelayMin: 10, Reason: "CME charges for live futures data", Fix: "massive"},
			"Delayed 10 minutes: CME charges for live futures data. A key from Massive makes it live."},
		{series.Freshness{Kind: series.UnknownDelay, Source: "Yahoo", Fix: "upstox"},
			"Delayed by a time nobody has measured, from Yahoo. A key from Upstox makes it live."},
		{series.Freshness{Kind: series.EndOfDay, Source: "Tiingo"}, "The last close only, from Tiingo."},
		{series.Freshness{Kind: series.StandIn, Source: "Coinbase", Reason: "Coinbase's BTC-USD stands in for BTCUSDT"},
			"Another instrument's prices, from Coinbase: Coinbase's BTC-USD stands in for BTCUSDT."},
		{series.Freshness{Kind: series.NotExchange, Source: "OANDA", Reason: "OANDA's own prices, not an exchange's"},
			"Not exchange data, from OANDA: OANDA's own prices, not an exchange's."},
		{series.Freshness{Kind: series.Indicative, Source: "Alpaca"}, "Indicative prices, from Alpaca."},
		{series.Freshness{Kind: series.Delayed, DelayMin: 15, Fix: "a source of a later version"},
			"Delayed 15 minutes. A key from a source of a later version makes it live."},
	} {
		if got := FreshTip(c.f); got != c.want {
			t.Errorf("%+v:\n got %q\nwant %q", c.f, got, c.want)
		}
	}
}

// The watchlist's tooltip for a delay is TradingView's words (measurements 32.8); any other kind has ours.
func TestTheQuotesTooltip(t *testing.T) {
	if got := QuoteTip(series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Yahoo"}); got != "Quotes are delayed by 15 min" {
		t.Errorf("a delay: %q", got)
	}
	eod := series.Freshness{Kind: series.EndOfDay, Source: "Tiingo"}
	if got := QuoteTip(eod); got != FreshTip(eod) {
		t.Errorf("end of day: %q, want the sentence %q", got, FreshTip(eod))
	}
	if got := QuoteTip(series.Freshness{Kind: series.Live}); got != "" {
		t.Errorf("live: %q", got)
	}
}

// Live data, one venue's live data and an answer nobody said anything about have no mark and no tooltip.
func TestLiveShowsNothing(t *testing.T) {
	for _, f := range []series.Freshness{{}, {Kind: series.Live, Source: "Binance"}, {Kind: series.LivePartial, Venue: "IEX", Source: "Alpaca"}} {
		if letter, show := FreshMark(f); show || letter != "" {
			t.Errorf("%q has the letter %q", f.Kind, letter)
		}
		if FreshPill(f) != "" || FreshTip(f) != "" || QuoteTip(f) != "" {
			t.Errorf("%q has a word or a tooltip: %q, %q, %q", f.Kind, FreshPill(f), FreshTip(f), QuoteTip(f))
		}
	}
}

// A FRED chart's tooltip carries the notice FRED's terms ask for, in the words the provider declares.
func TestFREDNoticeOnAFREDChart(t *testing.T) {
	f := providers.FreshnessOf("fred", providers.Economic, providers.Bars)
	if f.Source != "FRED" {
		t.Fatalf("FRED's bars say they are from %q", f.Source)
	}
	var notice string
	for _, p := range providers.All() {
		if p.ID() == "fred" {
			notice = p.Declare(nil).Terms.Attribution
		}
	}
	if notice == "" {
		t.Fatal("FRED declares no notice")
	}
	tip := FreshTip(f)
	if !strings.HasSuffix(tip, " "+notice) {
		t.Errorf("the tooltip %q doesn't end with FRED's notice %q", tip, notice)
	}
	if !strings.HasPrefix(tip, "The last close only, from FRED: FRED publishes each figure on its release day.") {
		t.Errorf("the tooltip %q doesn't start with what the data is", tip)
	}
	if other := FreshTip(series.Freshness{Kind: series.EndOfDay, Source: "Tiingo"}); strings.Contains(other, "FRED") {
		t.Errorf("Tiingo's tooltip has FRED's notice: %q", other)
	}
}

// The names and notices pages keeps are the providers' own: pages can't import them (the page links pages).
func TestTheProvidersNamesAreTheDeclaredOnes(t *testing.T) {
	for _, p := range providers.All() {
		d := p.Declare(nil)
		if got := ProviderName(p.ID()); got != d.Name {
			t.Errorf("%s is called %q here, and declares %q", p.ID(), got, d.Name)
		}
		if p.ID() == "fred" && sourceNotices[d.Name] != d.Terms.Attribution {
			t.Errorf("FRED's notice here is %q, declared %q", sourceNotices[d.Name], d.Terms.Attribution)
		}
	}
	if got := ProviderName("nobody"); got != "" {
		t.Errorf("a provider nobody knows is called %q", got)
	}
}

// The sources a failed load tried, as the chart's card lists them.
func TestTheTriedSourcesInWords(t *testing.T) {
	got := TriedText([]series.Tried{{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true}, {Source: "Yahoo", ID: "yahoo", Why: "no such symbol"}, {Source: "Nasdaq"}})
	if want := "Upstox (not set), Yahoo (no such symbol), Nasdaq"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := KeyLink("upstox"); got != "Add a key for Upstox in Settings" {
		t.Errorf("the link says %q", got)
	}
}

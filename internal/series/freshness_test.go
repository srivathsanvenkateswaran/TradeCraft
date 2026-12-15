package series

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWorseIsTheLessCurrent(t *testing.T) {
	live := Freshness{Kind: Live, Source: "Binance"}
	d10 := Freshness{Kind: Delayed, DelayMin: 10, Source: "Yahoo"}
	d15 := Freshness{Kind: Delayed, DelayMin: 15, Source: "Other"}
	stand := Freshness{Kind: StandIn, Source: "Coinbase", Reason: "BTC-USD"}
	cases := []struct{ a, b, want Freshness }{
		{live, d10, d10},
		{d10, live, d10},
		{d10, d15, d15},
		{d15, d10, d15},
		{live, stand, stand},
		{stand, live, stand},
		{Freshness{}, live, live},
		{live, Freshness{}, live},
		{Freshness{Kind: EndOfDay}, d15, Freshness{Kind: EndOfDay}},
		{Freshness{Kind: UnknownDelay}, d15, Freshness{Kind: UnknownDelay}},
		{Freshness{Kind: LivePartial, Venue: "IEX"}, live, Freshness{Kind: LivePartial, Venue: "IEX"}},
	}
	for _, c := range cases {
		if got := Worse(c.a, c.b); got != c.want {
			t.Errorf("Worse(%+v, %+v) = %+v, want %+v", c.a, c.b, got, c.want)
		}
	}
}

func TestZeroFreshnessIsOmitted(t *testing.T) {
	ch := Chart{Symbol: "BINANCE:BTCUSDT", Tf: "1D", Provider: "Binance", Candles: []Candle{}, Notes: []string{}}
	b, err := json.Marshal(ch)
	if err != nil {
		t.Fatal(err)
	}
	const before = `{"symbol":"BINANCE:BTCUSDT","tf":"1D","provider":"Binance","candles":[],"notes":[]}`
	if string(b) != before {
		t.Fatalf("a chart without freshness marshals as %s, want %s", b, before)
	}
	ch.Freshness = Freshness{Kind: Delayed, DelayMin: 10, Source: "Yahoo"}
	b, _ = json.Marshal(ch)
	if !strings.HasSuffix(string(b), `"freshness":{"kind":"delayed","delayMin":10,"source":"Yahoo"}}`) {
		t.Fatalf("a delayed chart marshals as %s", b)
	}
}

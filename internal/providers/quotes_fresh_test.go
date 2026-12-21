package providers

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// A quote says how current it is, as its source declares it: the batch source's for a symbol a batch quoted,
// and the chart's own for one whose quote is its daily chart's last bar.
func TestQuotesCarryTheirSourcesFreshness(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	yahoo := yahooChartAnswer(time.Now().Unix()-1000*86400, 86400)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.binance.com" && r.URL.Path == "/api/v3/ticker/24hr" {
			return jsonResp(r, 200, []map[string]string{{"symbol": "BTCUSDT", "lastPrice": "64000", "priceChangePercent": "1.5", "quoteVolume": "10"}}), nil
		}
		return yahoo(r)
	})
	got := GetQuotes(context.Background(), []string{"BINANCE:BTCUSDT", "CME:NQ1!"})
	if f := got["BINANCE:BTCUSDT"].Fresh; f != (series.Freshness{Kind: series.Live, Source: "Binance"}) {
		t.Errorf("Binance's quote: %+v, %+v", got["BINANCE:BTCUSDT"], f)
	}
	f := got["CME:NQ1!"].Fresh
	if f.Kind != series.Delayed || f.DelayMin != 10 || f.Source != "Yahoo" || f.Fix != "massive" {
		t.Errorf("the future's quote, which is its chart's last bar: %+v, %+v", got["CME:NQ1!"], f)
	}
}

// The answer of /api/quotes keeps its shape: "fresh" is there only when the source said something, and an
// error has nothing beside it. Today's browser version reads price, changePct and volume and ignores the rest.
func TestAQuotesJSON(t *testing.T) {
	for _, c := range []struct {
		q    Quote
		want string
	}{
		{Quote{Price: 1.5, ChangePct: -2, Volume: 3}, `{"price":1.5,"changePct":-2,"volume":3}`},
		{Quote{Price: 1.5, ChangePct: -2, Volume: 3, PrevClose: 1.53}, `{"price":1.5,"changePct":-2,"volume":3,"prevClose":1.53}`},
		{Quote{Price: 1.5, ChangePct: math.NaN(), Volume: 3}, `{"price":1.5,"changePct":null,"volume":3}`},
		{Quote{Price: 1.5, ChangePct: -2, Volume: 3, Status: json.RawMessage(`"Open"`)}, `{"price":1.5,"changePct":-2,"volume":3,"status":"Open"}`},
		{Quote{Price: 1.5, ChangePct: -2, Volume: 3, Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 10, Source: "Yahoo", Reason: "CME charges for live futures data", Fix: "massive"}},
			`{"price":1.5,"changePct":-2,"volume":3,"fresh":{"kind":"delayed","delayMin":10,"source":"Yahoo","reason":"CME charges for live futures data","fix":"massive"}}`},
		{Quote{Error: "no such symbol", Fresh: series.Freshness{Kind: series.Live}}, `{"error":"no such symbol"}`},
	} {
		b, err := json.Marshal(c.q)
		if err != nil || string(b) != c.want {
			t.Errorf("%+v:\n got %s (%v)\nwant %s", c.q, b, err, c.want)
		}
		if !strings.HasPrefix(string(b), `{"price":`) && c.q.Error == "" {
			t.Errorf("%s doesn't start with the price", b)
		}
	}
}

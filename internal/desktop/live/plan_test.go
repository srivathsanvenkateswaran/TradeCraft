package live

import (
	"reflect"
	"testing"
	"time"

	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

func TestPlanFor(t *testing.T) {
	spot := []string{"wss://stream.binance.com:9443/ws/", "wss://data-stream.binance.vision/ws/"}
	futures := []string{"wss://fstream.binance.com/market/ws/"}
	for _, c := range []struct {
		symbol, provider, tf string
		want                 Plan
	}{
		{"BINANCE:BTCUSDT", "Binance", "1h", Plan{Socket, spot, "btcusdt@kline_1h", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "1D", Plan{Socket, spot, "btcusdt@kline_1d", 3 * time.Second}},
		// Binance's 3d bars open on other days than TradingView's: a 3D chart streams the days and folds them.
		{"BINANCE:BTCUSDT", "Binance", "3D", Plan{Socket, spot, "btcusdt@kline_1d", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "5D", Plan{Socket, spot, "btcusdt@kline_1d", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "1W", Plan{Socket, spot, "btcusdt@kline_1w", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "1M", Plan{Socket, spot, "btcusdt@kline_1M", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "1s", Plan{Socket, spot, "btcusdt@kline_1s", 3 * time.Second}},
		{"BINANCE:ETHUSDT", "Binance", "12h", Plan{Socket, spot, "ethusdt@kline_12h", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "7m", Plan{Kind: Poll, Every: 3 * time.Second}},  // not a streamed timeframe
		{"BINANCE:BTCUSDT", "Binance", "1d", Plan{Kind: Poll, Every: 3 * time.Second}},  // timeframes are written 1D
		{"BINANCE:BTCUSDT", "Coinbase", "1h", Plan{Kind: Poll, Every: 3 * time.Second}}, // a fallback served it
		{"BINANCE:BTCUSDT.P", "Binance futures", "4h", Plan{Socket, futures, "btcusdt@kline_4h", 3 * time.Second}},
		{"BINANCE:BTCUSDT.P", "Binance futures", "1M", Plan{Socket, futures, "btcusdt@kline_1M", 3 * time.Second}},
		{"BINANCE:BTCUSDT.P", "Binance futures", "1s", Plan{Kind: Poll, Every: 3 * time.Second}},
		{"COINBASE:BTCUSD", "Binance", "1h", Plan{Kind: Poll, Every: 3 * time.Second}}, // only BINANCE symbols stream
		{"KRAKEN:XBTUSD", "Kraken", "1h", Plan{Kind: Poll, Every: 3 * time.Second}},
		{"BYBIT:BTCUSDT", "Bybit", "1h", Plan{Kind: Poll, Every: 3 * time.Second}},
		{"BLOFIN:BTCUSDT", "BloFin", "1h", Plan{Kind: Poll, Every: 3 * time.Second}},
		{"US:AAPL", "Nasdaq", "1D", Plan{Kind: Poll, Every: 10 * time.Second}},
		{"FX:EURUSD", "Frankfurter", "1h", Plan{Kind: Poll, Every: 10 * time.Second}},
		{"SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT", "Binance", "1h", Plan{Kind: Poll, Every: 10 * time.Second}},
		{"", "", "", Plan{Kind: Poll, Every: 10 * time.Second}},
	} {
		if got := PlanFor(c.symbol, c.provider, c.tf); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s from %s on %s: %+v, want %+v", c.symbol, c.provider, c.tf, got, c.want)
		}
	}
}

// The hosts of one plan are its own: changing them doesn't change the next plan.
func TestPlansDontShareHosts(t *testing.T) {
	a := PlanFor("BINANCE:BTCUSDT", "Binance", "1h")
	a.Hosts[0] = "wss://example.invalid/"
	if b := PlanFor("BINANCE:BTCUSDT", "Binance", "1h"); b.Hosts[0] != "wss://stream.binance.com:9443/ws/" {
		t.Errorf("the second plan has %v", b.Hosts)
	}
}

func TestCryptoExchangesMatchProviders(t *testing.T) {
	if !reflect.DeepEqual(cryptoExchanges, providers.CryptoExchanges) {
		t.Errorf("live has %v, providers has %v", cryptoExchanges, providers.CryptoExchanges)
	}
}

func TestParseKline(t *testing.T) {
	msg := `{"e":"kline","E":1717200001000,"s":"BTCUSDT","k":{"t":1717200000000,"T":1717203599999,"s":"BTCUSDT","i":"1h",` +
		`"f":100,"L":200,"o":"67000.5","c":"67050.25","h":"67100","l":"66900","v":"12.5","n":100,"x":false,` +
		`"q":"838000.1","V":"6.1","Q":"409000.2","B":"0"}}`
	// A whole message as Binance sends it: T, L and V are other fields than t, l and v.
	got, ok := ParseKline([]byte(msg))
	if want := (series.Candle{Time: 1717200000, Open: 67000.5, High: 67100, Low: 66900, Close: 67050.25, Volume: 12.5}); !ok || got != want {
		t.Errorf("ParseKline = %+v, %v; want %+v", got, ok, want)
	}

	// The browser reads the fields with +k.o and k.t / 1000, which take a JSON number as well as a string.
	got, ok = ParseKline([]byte(`{"k":{"t":1717200000000,"o":1,"h":2,"l":0.5,"c":1.5,"v":0}}`))
	if want := (series.Candle{Time: 1717200000, Open: 1, High: 2, Low: 0.5, Close: 1.5}); !ok || got != want {
		t.Errorf("numbers: ParseKline = %+v, %v; want %+v", got, ok, want)
	}

	for _, bad := range []string{
		`{"result":null,"id":1}`,
		`{"k":null}`,
		`{"k":{}}`,
		`{"k":{"o":"1","h":"2","l":"0.5","c":"1.5","v":"3"}}`,                     // no time
		`{"k":{"t":1717200000000,"o":"1","h":"2","l":"0.5","c":"1.5"}}`,           // no volume
		`{"k":{"t":1717200000000,"o":"x","h":"2","l":"0.5","c":"1.5","v":"3"}}`,   // a price that isn't a number
		`{"k":{"t":1717200000000,"o":"1","h":"2","l":"0.5","c":"NaN","v":"3"}}`,   // NaN
		`{"k":{"t":1717200000000,"o":"1","h":"Inf","l":"0.5","c":"1.5","v":"3"}}`, // infinite
		`{"k":{"t":1717200000000,"o":"","h":"2","l":"0.5","c":"1.5","v":"3"}}`,    // empty
		`{"k":{"t":1717200000000,"o":true,"h":"2","l":"0.5","c":"1.5","v":"3"}}`,  // a price that is a boolean
		`{"k":{"t":1717200000000,"o":"1","h":"2","l":"0.5","c":"1.5","v":"3"}`,    // broken JSON
		`[1,2,3]`,
		``,
	} {
		if c, ok := ParseKline([]byte(bad)); ok {
			t.Errorf("ParseKline(%s) = %+v, true", bad, c)
		}
	}
}

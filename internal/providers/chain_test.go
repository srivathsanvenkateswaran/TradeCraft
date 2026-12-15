package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// tried is the sources loadCandles asked for s, in order, read from the 502 a chain whose every source fails
// gives: each source's name before its reason.
func tried(t *testing.T, s Symbol, tf string, end int64) []string {
	t.Helper()
	_, err := loadCandles(context.Background(), s, tf, 10, end)
	if errors.Is(err, ErrNoHistory) {
		return nil
	}
	const lead = "No source could load this chart. "
	if err == nil || !strings.HasPrefix(err.Error(), lead) {
		t.Fatalf("%s %s: %v, want a 502 naming every source", s.ID, tf, err)
	}
	var names []string
	for _, part := range strings.Split(strings.TrimPrefix(err.Error(), lead), " | ") {
		name, _, _ := strings.Cut(part, ":")
		names = append(names, name)
	}
	return names
}

func failEverything(r *http.Request) (*http.Response, error) { return status(r, 500, "{}"), nil }

var (
	alpacaAndOanda = map[string]any{
		"alpaca": map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]},
		"oanda":  map[string]string{"token": feedKeys["token"]},
	}
	polygonOnly = map[string]any{"polygon": map[string]string{"apiKey": feedKeys["apiKey"]}}
)

// TestChainsAreTodays pins each symbol's sources, in order, to the lists today's hand-written loadCandles
// asked (recorded on main at a8492458, before the registry).
func TestChainsAreTodays(t *testing.T) {
	cases := []struct {
		s    Symbol
		tf   string
		end  int64
		keys any
		want []string
	}{
		{sym("BINANCE", "BTCUSDT"), "1D", 0, nil, []string{"Binance", "Coinbase", "Kraken"}},
		{sym("BINANCE", "BTCUSDT"), "1h", 1700000000, nil, []string{"Binance"}},
		{sym("BINANCE", "ETHBTC"), "1D", 0, nil, []string{"Binance"}},
		{sym("BINANCE", "BTCUSDT.P"), "1D", 0, nil, []string{"Binance futures", "Bybit"}},
		{sym("BYBIT", "BTCUSDT.P"), "1D", 0, nil, []string{"Bybit"}},
		{sym("BLOFIN", "BTCUSDT.P"), "1D", 0, nil, []string{"BloFin"}},
		{sym("COINBASE", "BTC-USD"), "1D", 0, nil, []string{"Coinbase"}},
		{sym("KRAKEN", "XBTUSD"), "1D", 0, nil, []string{"Kraken"}},
		{sym("US", "AAPL"), "1D", 0, nil, []string{"Nasdaq", "Yahoo"}},
		{sym("US", "AAPL"), "5m", 0, nil, []string{"Yahoo", "Nasdaq"}},
		{sym("US", "AAPL"), "1D", 0, alpacaAndOanda, []string{"Alpaca (IEX)", "Nasdaq", "Yahoo"}},
		{sym("US", "AAPL"), "5m", 0, alpacaAndOanda, []string{"Alpaca (IEX)", "Yahoo", "Nasdaq"}},
		{sym("US", "AAPL"), "1D", 0, polygonOnly, []string{"Polygon", "Nasdaq", "Yahoo"}},
		{sym("YAHOO", "RELIANCE.NS"), "1D", 0, nil, []string{"Yahoo"}},
		{sym("YAHOO", "^FTSE"), "1D", 0, nil, []string{"Yahoo"}},
		{sym("FX", "EURUSD"), "1D", 0, nil, []string{"Yahoo", "Kraken"}},
		{sym("FX", "EURUSD"), "1D", 0, alpacaAndOanda, []string{"OANDA", "Yahoo", "Kraken"}},
		{sym("OANDA", "EUR_USD"), "1D", 0, alpacaAndOanda, []string{"OANDA"}},
		{sym("FX", "XAUUSD"), "1D", 0, nil, []string{"Yahoo", "Binance", "Coinbase"}},
		{sym("FX", "XAUUSD"), "1D", 0, alpacaAndOanda, []string{"OANDA", "Yahoo", "Binance", "Coinbase"}},
		{sym("FX", "XAGUSD"), "1D", 0, nil, []string{"Yahoo"}},
		{sym("CME", "NQ1!"), "1D", 0, nil, []string{"Yahoo (delayed)"}},
		{sym("CME", "NQ1!"), "1D", 0, polygonOnly, []string{"Polygon " + frontContract("NQ", time.Now()), "Yahoo (delayed)"}},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s/%s/%d/%v", c.s.ID, c.tf, c.end, c.keys != nil), func(t *testing.T) {
			resetState()
			setHandler(failEverything)
			writeFeeds(t, c.keys)
			defer writeFeeds(t, nil)
			if got := tried(t, c.s, c.tf, c.end); !slices.Equal(got, c.want) {
				t.Fatalf("tried %q, want %q", got, c.want)
			}
		})
	}
}

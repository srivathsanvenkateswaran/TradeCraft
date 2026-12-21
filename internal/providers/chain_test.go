package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
	polygonOnly      = map[string]any{"polygon": map[string]string{"apiKey": feedKeys["apiKey"]}}
	alpacaAndPolygon = map[string]any{
		"alpaca":  map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]},
		"polygon": map[string]string{"apiKey": feedKeys["apiKey"]},
	}
)

// TestEveryChainIsMains asks 23 symbols on 8 sets of keys, on 1D and 5m, without and with an end, and
// compares each answer with what main gave before the registry (testdata/chains-main.txt, recorded at
// a8492458 by the review's probe): the sources asked in order, or the source that served. Since 21 Dec 2026
// a forex pair Deriv lists asks Deriv after an OANDA token and before Yahoo, whose forex is wrong
// (declare_deriv.go): FX:EURUSD's lines have Deriv added, and its older days no Yahoo: they end at Deriv's
// first, or OANDA's, and an end before Deriv's year (1700000000, Nov 2023) is a chart without bars. Since
// then too, a key source that fails before a source with nothing before the end (Alpaca, then Yahoo's 60 days
// of 5m; OANDA, then Deriv's year) is a 502 naming both, not an empty chart that says it reached the first
// bar: the key's history goes further back.
func TestEveryChainIsMains(t *testing.T) {
	want := mainChains(t, time.Now())
	ak := map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]}
	aks := map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"], "feed": "sip"}
	pk := map[string]string{"apiKey": feedKeys["apiKey"]}
	ok := map[string]string{"token": feedKeys["token"]}
	keysets := []struct {
		name string
		keys any
	}{
		{"none", nil}, {"alpaca", map[string]any{"alpaca": ak}}, {"alpacaSip", map[string]any{"alpaca": aks}},
		{"polygon", map[string]any{"polygon": pk}}, {"massiveAlias", map[string]any{"massive": pk}},
		{"alpaca+polygon", map[string]any{"alpaca": ak, "polygon": pk}}, {"oanda", map[string]any{"oanda": ok}},
		{"all", map[string]any{"alpaca": ak, "polygon": pk, "oanda": ok}},
	}
	syms := []Symbol{sym("BINANCE", "BTCUSDT"), sym("BINANCE", "BTCUSD"), sym("BINANCE", "BTCEUR"), sym("BINANCE", "BTCUSDT.P"),
		sym("BYBIT", "BTCUSDT.P"), sym("BYBIT", "BTCUSDT"), sym("BLOFIN", "BTCUSDT.P"), sym("BLOFIN", "BTCUSDT"),
		sym("COINBASE", "BTC-USD"), sym("COINBASE", "BTC-USD.P"), sym("KRAKEN", "XBTUSD"),
		sym("US", "AAPL"), sym("YAHOO", "RELIANCE.NS"), sym("YAHOO", "^GSPC"), sym("TVC", "DXY"),
		sym("FX", "EURUSD"), sym("FX", "XAUUSD"), sym("FX", "XAGUSD"), sym("FX", "XPTUSD"), sym("OANDA", "EUR_USD"),
		sym("CME", "NQ1!"), sym("CME", "ES1!"), sym("CME", "FOO")}
	defer writeFeeds(t, nil)
	defer SetLimiter(ActiveLimiter())
	n := 0
	for _, ks := range keysets {
		for _, s := range syms {
			for _, tf := range []string{"1D", "5m"} {
				for _, end := range []int64{0, 1700000000} {
					resetState()
					SetLimiter(NewLimiter(nil)) // 736 loads in a row would wait on the real buckets; the order is the point here
					setHandler(failEverything)
					writeFeeds(t, ks.keys)
					k := fmt.Sprintf("%s %s %s %d", ks.name, s.ID, tf, end)
					if got := triedOrServed(s, tf, end); got != want[k] {
						t.Errorf("%s: %s, main %s", k, got, want[k])
					}
					n++
				}
			}
		}
	}
	if n != len(want) {
		t.Fatalf("asked %d cases, main has %d", n, len(want))
	}
}

// mainChains reads testdata/chains-main.txt: each case's answer on main. The file says {front NQ} where the
// answer names the front contract, which is another one after each roll: now's is put in its place.
func mainChains(t *testing.T, now time.Time) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "chains-main.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for root := range Futures {
		text = strings.ReplaceAll(text, "{front "+root+"}", frontContract(root, now))
	}
	want := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		k, v, _ := strings.Cut(strings.TrimPrefix(line, "PROBE "), " => ")
		want[k] = v
	}
	return want
}

// The recorded chains follow the front contract past its roll on 11 March 2027.
func TestMainsChainsFollowTheRoll(t *testing.T) {
	want := mainChains(t, time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC))
	for root, contract := range map[string]string{"NQ": "NQM7", "ES": "ESM7"} {
		if got := want["polygon CME:"+root+"1! 1D 0"]; got != "Polygon "+contract+",Yahoo (delayed)" {
			t.Errorf("%s on 1 April 2027: %s, want %s", root, got, contract)
		}
	}
}

// triedOrServed is tried as the probe wrote it: the names joined, "OK <source>" for a chart that loaded (a
// source that answered without bars before a time), or NO-HISTORY.
func triedOrServed(s Symbol, tf string, end int64) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ch, err := loadCandles(ctx, s, tf, 10, end)
	if errors.Is(err, ErrNoHistory) {
		return "NO-HISTORY"
	}
	if err == nil {
		return "OK " + ch.Provider
	}
	const lead = "No source could load this chart. "
	if !strings.HasPrefix(err.Error(), lead) {
		return "ERR " + err.Error()
	}
	var names []string
	for _, part := range strings.Split(strings.TrimPrefix(err.Error(), lead), " | ") {
		name, _, _ := strings.Cut(part, ":")
		names = append(names, name)
	}
	return strings.Join(names, ",")
}

// TestChainsAreTodays pins each symbol's sources, in order, to the lists today's hand-written loadCandles
// asked (recorded on main at a8492458, before the registry), with Deriv added for a forex pair it lists.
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
		{sym("FX", "EURUSD"), "1D", 0, nil, []string{"Deriv", "Yahoo", "Kraken"}},
		{sym("FX", "EURUSD"), "1D", 0, alpacaAndOanda, []string{"OANDA", "Deriv", "Yahoo", "Kraken"}},
		{sym("OANDA", "EUR_USD"), "1D", 0, alpacaAndOanda, []string{"OANDA"}},
		{sym("FX", "XAUUSD"), "1D", 0, nil, []string{"Yahoo", "Binance", "Coinbase"}},
		{sym("FX", "XAUUSD"), "1D", 0, alpacaAndOanda, []string{"OANDA", "Yahoo", "Binance", "Coinbase"}},
		{sym("FX", "XAGUSD"), "1D", 0, nil, []string{"Yahoo"}},
		{sym("BINANCE", "BTCEUR"), "1D", 0, nil, []string{"Binance"}},
		{sym("DERIV", "R_75"), "1D", 0, nil, []string{"Deriv"}},
		{sym("US", "AAPL"), "1D", 0, alpacaAndPolygon, []string{"Alpaca (IEX)", "Polygon", "Nasdaq", "Yahoo"}},
		{sym("US", "AAPL"), "5m", 0, alpacaAndPolygon, []string{"Alpaca (IEX)", "Polygon", "Yahoo", "Nasdaq"}},
		{sym("US", "AAPL"), "1D", 1700000000, alpacaAndPolygon, []string{"Alpaca (IEX)", "Yahoo"}},
		{sym("FX", "EURUSD"), "1D", time.Now().Unix() - 30*86400, alpacaAndOanda, []string{"OANDA", "Deriv"}}, // inside Deriv's year
		{sym("FX", "XAUUSD"), "1D", 1700000000, alpacaAndOanda, []string{"OANDA"}},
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

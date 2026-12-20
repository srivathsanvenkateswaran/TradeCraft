// siteshots takes the snapshot of real bars that the landing page's pictures are drawn from
// (internal/desktop/shell/siteshots_test.go), through the app's own keyless sources and in the app's own way
// of asking, so a picture shows what the app showed at that moment. It is run by hand, once per snapshot:
//
//	go run ./build/siteshots -out internal/desktop/shell/testdata/siteshots/snapshot.json
//	build/golden/run.sh -shots site/img
//
// The file is never committed, only the pictures drawn from it are: git ignores that path. The tests read the
// file and never the network, and the ones that draw skip where it is absent.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// asks is what the pictures show: the charts' bars with enough before them for the indicators, and for each
// symbol that is only in the watchlist the few bars its price and change are read from.
var asks = []struct {
	symbol, tf string
	bars       int
}{
	{"BINANCE:BTCUSDT", "1h", 420},
	{"BINANCE:ETHUSDT", "1h", 26},
	{"BINANCE:SOLUSDT", "1h", 26},
	{"US:AAPL", "1D", 260},
	{"US:NVDA", "1D", 3},
	{"US:SPY", "1D", 260},
	{"US:QQQ", "1D", 3},
	{"FX:XAUUSD", "1D", 260},
	{"FX:EURUSD", "1D", 260},
}

// chart is one symbol's bars as the file has them: each bar is its time in seconds, open, high, low, close
// and volume.
type chart struct {
	Symbol   string       `json:"symbol"`
	Tf       string       `json:"tf"`
	Provider string       `json:"provider"`
	Notes    []string     `json:"notes,omitempty"`
	Bars     [][6]float64 `json:"bars"`
}

func main() {
	out := flag.String("out", "", "the file to write")
	flag.Parse()
	if *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	taken := time.Now().UTC().Truncate(time.Second)
	snap := struct {
		Taken  string  `json:"taken"`
		Charts []chart `json:"charts"`
	}{Taken: taken.Format(time.RFC3339)}
	for _, a := range asks {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		got, err := providers.LoadCandles(ctx, a.symbol, a.tf, a.bars)
		cancel()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %s: %v\n", a.symbol, a.tf, err)
			os.Exit(1)
		}
		c := chart{Symbol: got.Symbol, Tf: got.Tf, Provider: got.Provider, Notes: got.Notes}
		for _, b := range lastOf(got.Candles, a.bars) {
			c.Bars = append(c.Bars, [6]float64{float64(b.Time), b.Open, b.High, b.Low, b.Close, b.Volume})
		}
		fmt.Fprintf(os.Stderr, "%s %s: %d bars from %s %v\n", c.Symbol, c.Tf, len(c.Bars), c.Provider, c.Notes)
		snap.Charts = append(snap.Charts, c)
	}
	raw, err := json.Marshal(snap)
	if err == nil {
		err = os.WriteFile(*out, append(raw, '\n'), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func lastOf(bars []series.Candle, n int) []series.Candle { return bars[max(0, len(bars)-n):] }

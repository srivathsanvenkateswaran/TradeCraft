package providers

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// A load without an end time asks every source what it asked before sources took one. The list was
// recorded from the code before CandlesBefore: each source's first request in each chain, with every
// source failing so that the chain asks the next. Times and dates, which follow the clock, are <t>, and so is
// the front futures contract, which is <front>.
var noEndRequests = []string{
	"BINANCE:BTCUSDT 1h https://api.exchange.coinbase.com/products/BTC-USD/candles?granularity=3600&start=<t>&end=<t>",
	"BINANCE:BTCUSDT 1h https://api.kraken.com/0/public/OHLC?pair=XBTUSD&interval=60",
	"BINANCE:BTCUSDT 1h https://binance-a.test/api/v3/klines?symbol=BTCUSDT&interval=1h&limit=301",
	"BINANCE:BTCUSDT 1h https://binance-b.test/api/v3/klines?symbol=BTCUSDT&interval=1h&limit=301",
	"BINANCE:BTCUSDT 1h https://binance-c.test/api/v3/klines?symbol=BTCUSDT&interval=1h&limit=301",
	"BINANCE:BTCUSDT.P 1D https://api.bybit.com/v5/market/kline?category=linear&symbol=BTCUSDT&interval=D&limit=301",
	"BINANCE:BTCUSDT.P 1D https://fapi.binance.com/fapi/v1/klines?symbol=BTCUSDT&interval=1d&limit=301",
	"BYBIT:BTCUSDT.P 4h https://api.bybit.com/v5/market/kline?category=linear&symbol=BTCUSDT&interval=240&limit=301",
	"BLOFIN:BTCUSDT.P 1h https://openapi.blofin.com/api/v1/market/candles?instId=BTC-USDT&bar=1H&limit=301",
	"COINBASE:BTC-USD 1h https://api.exchange.coinbase.com/products/BTC-USD/candles?granularity=3600&start=<t>&end=<t>",
	"KRAKEN:XBTUSD 1D https://api.kraken.com/0/public/OHLC?pair=XBTUSD&interval=1440",
	"FX:EURUSD 1h https://api-fxpractice.oanda.com/v3/instruments/EUR_USD/candles?count=301&granularity=H1&price=M",
	"FX:EURUSD 1h https://api.derivws.com/trading/v1/options/ws/public",
	"FX:EURUSD 1h https://api.kraken.com/0/public/OHLC?pair=EURUSD&interval=60",
	"FX:EURUSD 1h https://query1.finance.yahoo.com/v8/finance/chart/EURUSD%3DX?interval=60m&range=730d&includePrePost=false",
	"FX:XAUUSD 1D https://api-fxpractice.oanda.com/v3/instruments/XAU_USD/candles?alignmentTimezone=UTC&count=301&dailyAlignment=0&granularity=D&price=M",
	"FX:XAUUSD 1D https://api.exchange.coinbase.com/products/PAXG-USD/candles?granularity=86400&start=<t>&end=<t>",
	"FX:XAUUSD 1D https://binance-a.test/api/v3/klines?symbol=PAXGUSDT&interval=1d&limit=301",
	"FX:XAUUSD 1D https://binance-b.test/api/v3/klines?symbol=PAXGUSDT&interval=1d&limit=301",
	"FX:XAUUSD 1D https://binance-c.test/api/v3/klines?symbol=PAXGUSDT&interval=1d&limit=301",
	"FX:XAUUSD 1D https://query1.finance.yahoo.com/v8/finance/chart/GC%3DF?interval=1d&range=20y&includePrePost=false",
	"OANDA:XAU_USD 1D https://api-fxpractice.oanda.com/v3/instruments/XAU_USD/candles?alignmentTimezone=UTC&count=301&dailyAlignment=0&granularity=D&price=M",
	"CME:NQ1! 5m https://api.massive.com/futures/v1/aggs/<front>?resolution=5min&window_start.gte=<t>&sort=window_start.desc&limit=50000",
	"CME:NQ1! 5m https://query1.finance.yahoo.com/v8/finance/chart/NQ%3DF?interval=5m&range=60d&includePrePost=false",
	"US:AAPL 1D https://api.massive.com/v2/aggs/ticker/AAPL/range/1/day/<t>/<t>?adjusted=true&sort=desc&limit=50000",
	"US:AAPL 1D https://api.nasdaq.com/api/quote/AAPL/historical?assetclass=etf&fromdate=<t>&limit=9999&todate=<t>",
	"US:AAPL 1D https://api.nasdaq.com/api/quote/AAPL/historical?assetclass=index&fromdate=<t>&limit=9999&todate=<t>",
	"US:AAPL 1D https://api.nasdaq.com/api/quote/AAPL/historical?assetclass=stocks&fromdate=<t>&limit=9999&todate=<t>",
	"US:AAPL 1D https://data.alpaca.markets/v2/stocks/bars?adjustment=split&feed=iex&limit=10000&sort=desc&start=<t>&symbols=AAPL&timeframe=1Day",
	"US:AAPL 1D https://query1.finance.yahoo.com/v8/finance/chart/AAPL?interval=1d&range=20y&includePrePost=false",
	"US:AAPL 5m https://api.massive.com/v2/aggs/ticker/AAPL/range/5/minute/<t>/<t>?adjusted=true&sort=desc&limit=50000",
	"US:AAPL 5m https://api.nasdaq.com/api/quote/AAPL/chart?assetclass=etf",
	"US:AAPL 5m https://api.nasdaq.com/api/quote/AAPL/chart?assetclass=index",
	"US:AAPL 5m https://api.nasdaq.com/api/quote/AAPL/chart?assetclass=stocks",
	"US:AAPL 5m https://data.alpaca.markets/v2/stocks/bars?adjustment=split&feed=iex&limit=10000&sort=desc&start=<t>&symbols=AAPL&timeframe=5Min",
	"US:AAPL 5m https://query1.finance.yahoo.com/v8/finance/chart/AAPL?interval=5m&range=60d&includePrePost=false",
	"YAHOO:^FTSE 1D https://query1.finance.yahoo.com/v8/finance/chart/%5EFTSE?interval=1d&range=20y&includePrePost=false",
}

var timeInURL = regexp.MustCompile(`\d{4}-\d{2}-\d{2}(T[0-9:.%A]+Z)?`)

func TestNoEndIsTheSameRequest(t *testing.T) {
	freshBinance(t)
	resetState()
	writeFeeds(t, map[string]any{
		"alpaca":  map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]},
		"polygon": map[string]string{"apiKey": feedKeys["apiKey"]},
		"oanda":   map[string]string{"token": feedKeys["token"]},
	})
	t.Cleanup(func() { writeFeeds(t, nil) })
	var got []string
	for _, c := range []struct{ symbol, tf string }{
		{"BINANCE:BTCUSDT", "1h"}, {"BINANCE:BTCUSDT.P", "1D"}, {"BYBIT:BTCUSDT.P", "4h"}, {"BLOFIN:BTCUSDT.P", "1h"},
		{"COINBASE:BTC-USD", "1h"}, {"KRAKEN:XBTUSD", "1D"}, {"FX:EURUSD", "1h"}, {"FX:XAUUSD", "1D"},
		{"OANDA:XAU_USD", "1D"}, {"CME:NQ1!", "5m"}, {"US:AAPL", "1D"}, {"US:AAPL", "5m"}, {"YAHOO:^FTSE", "1D"},
	} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 500, "down"), nil })
		_, _ = GetCandles(context.Background(), c.symbol, c.tf, 300)
		var urls []string
		for _, k := range callList() {
			u := timeInURL.ReplaceAllString(k.url, "<t>")
			u = strings.ReplaceAll(u, "/aggs/"+frontContract("NQ", time.Now())+"?", "/aggs/<front>?")
			urls = append(urls, c.symbol+" "+c.tf+" "+u)
		}
		slices.Sort(urls)
		got = append(got, slices.Compact(urls)...)
	}
	if len(noEndRequests) == 0 {
		t.Fatalf("record these:\n%s", strings.Join(quoteAll(got), ",\n"))
	}
	if !slices.Equal(got, noEndRequests) {
		for i := range max(len(got), len(noEndRequests)) {
			var g, w string
			if i < len(got) {
				g = got[i]
			}
			if i < len(noEndRequests) {
				w = noEndRequests[i]
			}
			if g != w {
				t.Errorf("request %d:\n got %s\nwant %s", i, g, w)
			}
		}
	}
}

func quoteAll(s []string) []string {
	out := make([]string, len(s))
	for i, x := range s {
		out[i] = "\t" + `"` + strings.ReplaceAll(x, `"`, `\"`) + `"`
	}
	return out
}

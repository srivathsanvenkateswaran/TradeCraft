package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

const sixHours = 6 * time.Hour

func jsonUnmarshal(b []byte, out any) error { return json.Unmarshal(b, out) }

func notJSON(rawURL string) error {
	u, _ := url.Parse(rawURL)
	host := rawURL
	if u != nil {
		host = u.Host
	}
	return httpx.Upstream(0, "%s sent a reply that isn't JSON", host)
}

// getRaw fetches a JSON body without decoding it (the row scanners read it in place).
func getRaw(ctx context.Context, rawURL string, headers httpx.Headers) ([]byte, error) {
	b, err := httpx.Get(ctx, rawURL, headers)
	if err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, notJSON(rawURL)
	}
	return b, nil
}

// scanCandles reads rows of [time, open, high, low, close, ...] with time in ms (timeDiv 1000)
// or seconds (timeDiv 1), volume at column vol.
func scanCandles(raw []byte, rawURL string, timeDiv float64, vol int, dst []series.Candle) ([]series.Candle, error) {
	err := scanRows(raw, vol+1, func(v []float64) {
		dst = append(dst, series.Candle{Time: int64(v[0] / timeDiv), Open: v[1], High: v[2], Low: v[3], Close: v[4], Volume: v[vol]})
	})
	if err != nil {
		return nil, notJSON(rawURL)
	}
	return dst, nil
}

// reverse flips bars in place (pages that come newest first).
func reverse(b []series.Candle) []series.Candle {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return b
}

// ---------- Binance ----------

var binanceHosts = []string{"https://api.binance.com", "https://data-api.binance.vision", "https://api.binance.us"}

var (
	binanceHostIdx   atomic.Int32
	binanceKnownGood atomic.Bool
)

type fetched struct {
	b   []byte
	err error
}

// binanceGet asks Binance's hosts in order. Until one has answered, it asks all of them at once
// but still prefers them in order (binance.us is a separate exchange with its own prices, so it
// is the last resort). A firewall that silently drops Binance then costs one timeout, not three.
func binanceGet(ctx context.Context, p string) ([]byte, error) {
	b, _, err := binanceGetAt(ctx, p)
	return b, err
}

// binanceGetAt is binanceGet, and which of binanceHosts answered: the last is Binance.US, another exchange.
func binanceGetAt(ctx context.Context, p string) ([]byte, int, error) {
	start := int(binanceHostIdx.Load())
	order := make([]int, len(binanceHosts))
	for k := range order {
		order[k] = (start + k) % len(binanceHosts)
	}
	var early []chan fetched
	if !binanceKnownGood.Load() {
		early = make([]chan fetched, len(order))
		for k, idx := range order {
			ch := make(chan fetched, 1)
			early[k] = ch
			host := binanceHosts[idx] // read here: the hosts that aren't waited for still run after binanceGet returns
			go func() {
				b, err := getRaw(ctx, host+p, nil)
				ch <- fetched{b, err}
			}()
		}
	}
	var lastErr error
	for k, idx := range order {
		var r fetched
		if early != nil {
			r = <-early[k]
		} else {
			r.b, r.err = getRaw(ctx, binanceHosts[idx]+p, nil)
		}
		if r.err == nil {
			binanceHostIdx.Store(int32(idx))
			binanceKnownGood.Store(true)
			mark("binance", true, nil)
			return r.b, idx, nil
		}
		lastErr = r.err
		// 451/403 = blocked in your country; 400 = bad symbol (don't hop hosts for that).
		if errStatus(r.err) == 400 {
			return nil, idx, r.err
		}
	}
	binanceKnownGood.Store(false)
	mark("binance", false, lastErr)
	return nil, -1, lastErr
}

// binanceUS is whether host i of binanceHosts is Binance.US.
func binanceUS(i int) bool { return i == len(binanceHosts)-1 }

// binanceStoreSource is the store's source that Binance's link reads first: binance-us while Binance.US is
// the host that answers.
func binanceStoreSource() string {
	if binanceKnownGood.Load() && binanceUS(int(binanceHostIdx.Load())) {
		return "binance-us"
	}
	return "binance"
}

var binanceNative = []string{"1s", "1m", "3m", "5m", "15m", "30m", "1h", "2h", "4h", "6h", "8h", "12h", "1D", "3D", "1W", "1M"}

func binanceInterval(tf string) string {
	switch tf {
	case "1D":
		return "1d"
	case "3D":
		return "3d"
	case "1W":
		return "1w"
	}
	return tf
}

// binanceCandles is up to limit bars of ticker on tf; with end (UTC seconds, 0 for none), the bars that opened
// before it.
func binanceCandles(ctx context.Context, ticker, tf string, limit int, futures bool, end int64) ([]series.Candle, error) {
	natives := binanceNative
	if futures {
		natives = binanceNative[1:]
	}
	base := series.NativeBase(tf, natives)
	if base == "" {
		return nil, fmt.Errorf("Binance can't build a %s chart", tf)
	}
	ratio := ratioFor(tf, base)
	want := min(limit*ratio+ratio, series.MaxBars)
	var pages [][]series.Candle
	got := 0
	endTime := ""
	if end > 0 {
		endTime = strconv.FormatInt(end*1000-1, 10) // Binance's endTime takes a bar that opens at it
	}
	short := false
	hosts := map[bool]bool{} // whether Binance.US answered a page
	for got < want {
		n := min(1000, want-got)
		q := "/klines?symbol=" + encodeURIComponent(ticker) + "&interval=" + binanceInterval(base) + "&limit=" + strconv.Itoa(n)
		if endTime != "" {
			q += "&endTime=" + endTime
		}
		var raw []byte
		var err error
		var u string
		if futures {
			u = "https://fapi.binance.com/fapi/v1" + q
			raw, err = binanceFuturesGet(ctx, "/fapi/v1"+q)
		} else {
			u = binanceHosts[0] + "/api/v3" + q
			var host int
			raw, host, err = binanceGetAt(ctx, "/api/v3"+q)
			hosts[binanceUS(host)] = true
		}
		if err != nil {
			return nil, err
		}
		var firstTime float64
		rows, err := scanCandlesFirst(raw, u, 1000, 5, make([]series.Candle, 0, n), &firstTime)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			ranOut(ctx)
			short = true
			break
		}
		pages = append(pages, rows)
		got += len(rows)
		endTime = jsNumString(firstTime - 1)
		if len(rows) < n {
			ranOut(ctx)
			short = true
			break
		}
	}
	out := joinPages(pages)
	x := newestBefore(base, out, end, short)
	if hosts[true] {
		x.source, x.broken = "binance-us", hosts[false]
	}
	tapAnswer(ctx, x)
	return finishFor(ctx, out, base, tf, limit), nil
}

// newestBefore is the answer of a source that sends the newest bars before end (none: up to now), page
// after page back: older bars than it sent are there unless a page came short.
func newestBefore(base string, bars []series.Candle, end int64, short bool) rawAnswer {
	x := rawAnswer{base: base, bars: bars, noStart: true, to: end, noEnd: end <= 0, cutOld: !short}
	if short && len(bars) > 0 {
		x.begins, x.hasBegin = bars[0].Time, true
	}
	return x
}

// scanCandlesFirst is scanCandles that also reports the first row's raw time.
func scanCandlesFirst(raw []byte, rawURL string, timeDiv float64, vol int, dst []series.Candle, first *float64) ([]series.Candle, error) {
	seen := false
	err := scanRows(raw, vol+1, func(v []float64) {
		if !seen {
			*first, seen = v[0], true
		}
		dst = append(dst, series.Candle{Time: int64(v[0] / timeDiv), Open: v[1], High: v[2], Low: v[3], Close: v[4], Volume: v[vol]})
	})
	if err != nil {
		return nil, notJSON(rawURL)
	}
	return dst, nil
}

// ---------- crypto perpetual futures ----------
// Binance USD-M futures, then Bybit's linear perpetuals (Binance futures is blocked in some countries).

func binanceFuturesGet(ctx context.Context, p string) ([]byte, error) {
	b, err := getRaw(ctx, "https://fapi.binance.com"+p, nil)
	if err != nil {
		mark("binance-futures", false, err)
		return nil, err
	}
	mark("binance-futures", true, nil)
	return b, nil
}

func perpSymbols(ctx context.Context) map[string]bool {
	if httpx.Offline {
		return map[string]bool{"BTCUSDT": true, "ETHUSDT": true}
	}
	s, err := cached("binance:perps", sixHours, func() (map[string]bool, error) {
		raw, err := binanceFuturesGet(ctx, "/fapi/v1/exchangeInfo")
		if err != nil {
			return nil, err
		}
		var info struct {
			Symbols []struct {
				Symbol       string `json:"symbol"`
				Status       string `json:"status"`
				ContractType string `json:"contractType"`
			} `json:"symbols"`
		}
		if err := jsonUnmarshal(raw, &info); err != nil {
			return nil, err
		}
		out := map[string]bool{}
		for _, s := range info.Symbols {
			if s.ContractType == "PERPETUAL" && s.Status == "TRADING" {
				out[s.Symbol] = true
			}
		}
		return out, nil
	})
	if err != nil {
		return map[string]bool{}
	}
	return s
}

// ---------- Bybit ----------

var bybitNative = map[string]string{"1m": "1", "3m": "3", "5m": "5", "15m": "15", "30m": "30", "1h": "60", "2h": "120", "4h": "240", "6h": "360", "12h": "720", "1D": "D", "1W": "W"}
var bybitOrder = []string{"1m", "3m", "5m", "15m", "30m", "1h", "2h", "4h", "6h", "12h", "1D", "1W"}

// bybitCandles is up to limit bars of ticker on tf; with end (UTC seconds, 0 for none), the bars that opened
// before it.
func bybitCandles(ctx context.Context, ticker, tf string, limit int, end int64) ([]series.Candle, error) {
	base := series.NativeBase(tf, bybitOrder)
	if base == "" {
		return nil, fmt.Errorf("Bybit can't build a %s chart", tf)
	}
	ratio := ratioFor(tf, base)
	want := min(limit*ratio+ratio, series.MaxBars)
	var pages [][]series.Candle
	got := 0
	endMs := ""
	if end > 0 {
		endMs = strconv.FormatInt(end*1000-1, 10) // Bybit's end takes a bar that opens at it
	}
	short := false
	for got < want {
		n := min(1000, want-got)
		u := "https://api.bybit.com/v5/market/kline?category=linear&symbol=" + encodeURIComponent(ticker) +
			"&interval=" + bybitNative[base] + "&limit=" + strconv.Itoa(n)
		if endMs != "" {
			u += "&end=" + endMs
		}
		var j struct {
			RetCode jnum   `json:"retCode"`
			RetMsg  string `json:"retMsg"`
			Result  struct {
				List json.RawMessage `json:"list"`
			} `json:"result"`
		}
		if err := getJSON(ctx, u, nil, &j); err != nil {
			return nil, err
		}
		if j.RetCode != 0 && !math.IsNaN(float64(j.RetCode)) {
			return nil, fmt.Errorf("Bybit: %s", j.RetMsg)
		}
		if len(j.Result.List) == 0 {
			ranOut(ctx)
			short = true
			break
		}
		var lastTime float64
		rows := make([]series.Candle, 0, n)
		err := scanRows(j.Result.List, 6, func(v []float64) {
			lastTime = v[0]
			rows = append(rows, series.Candle{Time: int64(v[0] / 1000), Open: v[1], High: v[2], Low: v[3], Close: v[4], Volume: v[5]})
		})
		if err != nil {
			return nil, notJSON(u)
		}
		if len(rows) == 0 {
			ranOut(ctx)
			short = true
			break
		}
		pages = append(pages, reverse(rows))
		got += len(rows)
		endMs = jsNumString(lastTime - 1)
		if len(rows) < n {
			ranOut(ctx)
			short = true
			break
		}
	}
	out := dedupe(joinPages(pages))
	tapAnswer(ctx, newestBefore(base, out, end, short))
	return finishFor(ctx, out, base, tf, limit), nil
}

// ---------- BloFin ----------
// BloFin's public market data. Pairs are written BTC-USDT; volume is taken in coins, not contracts.

var blofinNative = map[string]string{"1m": "1m", "3m": "3m", "5m": "5m", "15m": "15m", "30m": "30m", "1h": "1H", "2h": "2H", "4h": "4H", "6h": "6H", "8h": "8H", "12h": "12H", "1D": "1D", "3D": "3D", "1W": "1W", "1M": "1M"}
var blofinOrder = []string{"1m", "3m", "5m", "15m", "30m", "1h", "2h", "4h", "6h", "8h", "12h", "1D", "3D", "1W", "1M"}

func blofinInst(pair string) string {
	for _, q := range []string{"USDT", "USDC"} {
		if strings.HasSuffix(pair, q) {
			return strings.TrimSuffix(pair, q) + "-" + q
		}
	}
	return pair
}

func blofinCandles(ctx context.Context, pair, tf string, limit int) ([]series.Candle, error) {
	base := series.NativeBase(tf, blofinOrder)
	if base == "" {
		return nil, fmt.Errorf("BloFin can't build a %s chart", tf)
	}
	ratio := ratioFor(tf, base)
	want := min(limit*ratio+ratio, series.MaxBars)
	var pages [][]series.Candle
	got := 0
	after := ""
	for got < want {
		n := min(1440, want-got)
		u := "https://openapi.blofin.com/api/v1/market/candles?instId=" + encodeURIComponent(blofinInst(pair)) +
			"&bar=" + blofinNative[base] + "&limit=" + strconv.Itoa(n)
		if after != "" {
			u += "&after=" + after
		}
		var j struct {
			Code json.RawMessage `json:"code"`
			Msg  string          `json:"msg"`
			Data json.RawMessage `json:"data"`
		}
		if err := getJSON(ctx, u, nil, &j); err != nil {
			return nil, err
		}
		if string(j.Code) != `"0"` {
			return nil, fmt.Errorf("BloFin: %s", j.Msg)
		}
		rows := make([]series.Candle, 0, n)
		var lastTime float64
		err := scanRows(j.Data, 7, func(v []float64) {
			lastTime = v[0]
			rows = append(rows, series.Candle{Time: int64(v[0] / 1000), Open: v[1], High: v[2], Low: v[3], Close: v[4], Volume: v[6]})
		})
		if err != nil {
			return nil, notJSON(u)
		}
		if len(rows) == 0 {
			ranOut(ctx)
			break
		}
		pages = append(pages, reverse(rows))
		got += len(rows)
		// BloFin sometimes sends one bar short of a full page, so only an empty page means the end.
		after = jsNumString(lastTime)
	}
	return finishFor(ctx, dedupe(joinPages(pages)), base, tf, limit), nil
}

// ---------- Coinbase ----------

var coinbaseNative = map[string]int64{"1m": 60, "5m": 300, "15m": 900, "1h": 3600, "6h": 21600, "1D": 86400}
var coinbaseOrder = []string{"1m", "5m", "15m", "1h", "6h", "1D"}

// coinbaseQuietWindows is how many windows in a row without a trade a request for bars before a time looks
// past before it stops.
const coinbaseQuietWindows = 3

// coinbaseCandles is up to limit bars of product on tf; with before (UTC seconds, 0 for none), the bars that
// opened before it.
func coinbaseCandles(ctx context.Context, product, tf string, limit int, before int64) (out []series.Candle, err error) {
	base := series.NativeBase(tf, coinbaseOrder)
	if base == "" {
		return nil, fmt.Errorf("Coinbase can't build a %s chart", tf)
	}
	g := coinbaseNative[base]
	ratio := int(float64(series.MustParseTf(tf).Seconds)/float64(g) + 0.5)
	if ratio < 1 {
		ratio = 1
	}
	want := min(limit*ratio, 1500)
	end := time.Now().Unix()
	if before > 0 {
		end = before
	}
	var pages [][]series.Candle
	got, quiet := 0, 0
	asked := span{from: end, to: end} // the windows asked for
	for got < want {
		start := end - 300*g
		asked.from = start
		u := "https://api.exchange.coinbase.com/products/" + encodeURIComponent(product) + "/candles?granularity=" +
			strconv.FormatInt(g, 10) + "&start=" + isoTime(time.Unix(start, 0)) + "&end=" + isoTime(time.Unix(end, 0))
		raw, err := getRaw(ctx, u, nil)
		if err != nil {
			mark("coinbase", false, err)
			return nil, err
		}
		rows := make([]series.Candle, 0, 300)
		// [time, low, high, open, close, volume]
		err = scanRows(raw, 6, func(v []float64) {
			rows = append(rows, series.Candle{Time: int64(v[0]), Low: v[1], High: v[2], Open: v[3], Close: v[4], Volume: v[5]})
		})
		if err != nil {
			err = notJSON(u)
			mark("coinbase", false, err)
			return nil, err
		}
		if before > 0 {
			// Coinbase's end takes a bar that opens at it.
			rows = slices.DeleteFunc(rows, func(c series.Candle) bool { return c.Time >= before })
		}
		if len(rows) == 0 {
			// Coinbase leaves out the candles of periods without a trade, so a window without bars before
			// the cap of 1,500 is the product's start only on daily bars: 300 days without one trade. On
			// bars within the day it can be a quiet spell (5 hours of minutes, 12.5 days of hours), and
			// says nothing. A request for bars before a time looks past a few such windows.
			if g == 86400 {
				ranOut(ctx)
			} else if before > 0 && quiet < coinbaseQuietWindows {
				quiet++
				end = start
				continue
			} else if before > 0 {
				ranOut(ctx) // more windows without a trade than a quiet spell has: before the listing
			}
			break
		}
		quiet = 0
		pages = append(pages, reverse(rows))
		got += len(rows)
		end = start
	}
	mark("coinbase", true, nil)
	out = dedupe(joinPages(pages))
	// The windows hold all bars there are in them, as Coinbase leaves out only the periods without a trade:
	// from the first bar it sent on. Before it, a window that came back short for a fault would read as a
	// quiet market for good.
	tapAnswer(ctx, rawAnswer{base: base, bars: out, from: asked.from, to: asked.to, cutOld: true})
	return finishFor(ctx, out, base, tf, limit), nil
}

// span is the time from from to to.
type span struct{ from, to int64 }

// coinbaseStore is how Coinbase's bars of product are kept.
func coinbaseStore(product string) *storeLink {
	return &storeLink{source: "coinbase", symbol: product, natives: coinbaseOrder,
		want: func(base, tf string, limit int) int {
			r := max(1, int(float64(series.MustParseTf(tf).Seconds)/float64(coinbaseNative[base])+0.5))
			return min(limit*r, 1500)
		},
		shape: coinbaseShape}
}

// coinbaseShape is the bars that coinbaseCandles would have sent of bars, all there are before before (0:
// now) back to as far as want bars take: it asks window after window back until it has them, and stops at a
// window without a trade.
func coinbaseShape(base string, bars []series.Candle, before int64, want int, now time.Time) []series.Candle {
	g := coinbaseNative[base]
	end := now.Unix()
	if before > 0 {
		end = before
	}
	count := func(from, to int64) int {
		i, _ := slices.BinarySearchFunc(bars, from, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
		j, _ := slices.BinarySearchFunc(bars, to+1, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
		return j - i
	}
	oldest := end
	for got, quiet := 0, 0; got < want; {
		start := end - 300*g
		hi := end
		if before > 0 {
			hi = min(hi, before-1)
		}
		n := count(start, hi)
		if n == 0 {
			if g != 86400 && before > 0 && quiet < coinbaseQuietWindows {
				quiet++
				end = start
				continue
			}
			break
		}
		quiet, got, oldest, end = 0, got+n, start, start
	}
	i, _ := slices.BinarySearchFunc(bars, oldest, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
	return bars[i:]
}

// ---------- Kraken ----------

var krakenNative = map[string]int{"1m": 1, "5m": 5, "15m": 15, "30m": 30, "1h": 60, "4h": 240, "1D": 1440}
var krakenOrder = []string{"1m", "5m", "15m", "30m", "1h", "4h", "1D"}

func krakenAsset(a string) string {
	if a == "BTC" {
		return "XBT"
	}
	return a
}

type krakenReply struct {
	Error  []string        `json:"error"`
	Result json.RawMessage `json:"result"`
}

// coinbaseProducts lists Coinbase's online products for search. An exchange that doesn't answer
// just drops out of the results.
func coinbaseProducts(ctx context.Context) map[string]bool {
	s, err := cached("coinbase:products", sixHours, func() (map[string]bool, error) {
		var rows []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := getJSON(ctx, "https://api.exchange.coinbase.com/products", nil, &rows); err != nil {
			return nil, err
		}
		out := make(map[string]bool, len(rows))
		for _, p := range rows {
			if p.Status == "online" {
				out[p.ID] = true
			}
		}
		return out, nil
	})
	if err != nil {
		return map[string]bool{}
	}
	return s
}

// krakenPairMap keys Kraken's pairs by the names everyone else uses ("BTCUSD"), valued by
// Kraken's own ("XBTUSD").
func krakenPairMap(result []byte) map[string]string {
	out := map[string]string{}
	for _, e := range orderedObject(result) {
		var p struct {
			Altname string `json:"altname"`
			Wsname  string `json:"wsname"`
			Status  string `json:"status"`
		}
		if json.Unmarshal(e.Val, &p) != nil || p.Wsname == "" || p.Status == "delisted" {
			continue
		}
		b, q, _ := strings.Cut(p.Wsname, "/")
		switch b {
		case "XBT":
			b = "BTC"
		case "XDG":
			b = "DOGE"
		}
		out[b+q] = p.Altname
	}
	return out
}

func krakenPairs(ctx context.Context) map[string]string {
	m, err := cached("kraken:pairs", sixHours, func() (map[string]string, error) {
		var j krakenReply
		if err := getJSON(ctx, "https://api.kraken.com/0/public/AssetPairs", nil, &j); err != nil {
			return nil, err
		}
		if len(j.Error) > 0 {
			return nil, errors.New(strings.Join(j.Error, ", "))
		}
		return krakenPairMap(j.Result), nil
	})
	if err != nil {
		return map[string]string{}
	}
	return m
}

// krakenRows is how many bars Kraken's OHLC answers with at most.
const krakenRows = 720

func krakenCandles(ctx context.Context, pair, tf string, limit int) ([]series.Candle, error) {
	base := series.NativeBase(tf, krakenOrder)
	if base == "" {
		return nil, fmt.Errorf("Kraken can't build a %s chart", tf)
	}
	out, err := func() ([]series.Candle, error) {
		u := "https://api.kraken.com/0/public/OHLC?pair=" + encodeURIComponent(pair) + "&interval=" + strconv.Itoa(krakenNative[base])
		var j krakenReply
		if err := getJSON(ctx, u, nil, &j); err != nil {
			return nil, err
		}
		if len(j.Error) > 0 {
			return nil, fmt.Errorf("Kraken: %s", strings.Join(j.Error, ", "))
		}
		var rows json.RawMessage
		found := false
		for _, e := range orderedObject(j.Result) {
			if e.Key != "last" {
				rows, found = e.Val, true
				break
			}
		}
		if !found {
			return nil, errors.New("Cannot read properties of undefined (reading 'map')")
		}
		// [time, open, high, low, close, vwap, volume, count]
		return scanCandles(rows, u, 1, 6, make([]series.Candle, 0, krakenRows))
	}()
	if err != nil {
		mark("kraken", false, err)
		return nil, err
	}
	mark("kraken", true, nil)
	if len(out) < krakenRows {
		ranOut(ctx) // Kraken sends its last 720 bars of an interval, or all there are
	}
	return finishFor(ctx, out, base, tf, limit), nil
}

package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// The screener's and heatmap's markets against made-up answers in each source's shape.

// nqRow is a row of Nasdaq's screener download.
func nqRow(t string, price, change, volume, cap float64, sector string) map[string]any {
	return map[string]any{"symbol": t, "name": t + " Inc.", "lastsale": fmt.Sprintf("$%.2f", price), "pctchange": fmt.Sprintf("%.2f%%", change),
		"volume": fmt.Sprintf("%.0f", volume), "marketCap": fmt.Sprintf("%.0f", cap), "sector": sector, "industry": sector + " things", "country": "United States"}
}

var usRows = []map[string]any{
	nqRow("AAPL", 262.10, 0.8, 4e7, 3.9e12, "Technology"),
	nqRow("MSFT", 480.00, -1.2, 2e7, 3.6e12, "Technology"),
	nqRow("XOM", 110.00, -0.5, 1.5e7, 4.7e11, "Energy"),
	nqRow("TINY", 3.00, -4.0, 9e7, 5e8, "Health Care"),
}

// screenNet answers the screener's sources: Nasdaq's download with rows (a 500 when rows is nil), and records
// the paths asked.
type screenNet struct {
	mu        sync.Mutex
	paths     []string
	nasdaq    []map[string]any
	snapshots map[string]float64 // Alpaca's last trade by ticker
	traded    map[string]string  // its time, RFC 3339; today's when left out
	grouped   map[string][]map[string]any
	coins     int
	unpriced  string // an instrument key Upstox sends no price for
}

func (n *screenNet) asked(prefix string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := 0
	for _, p := range n.paths {
		if strings.HasPrefix(p, prefix) {
			c++
		}
	}
	return c
}

func withScreenNet(t *testing.T, keys testKeys, n *screenNet) {
	t.Helper()
	withKeys(t, keys)
	was := ActiveLimiter()
	SetLimiter(NewLimiter(nil))
	t.Cleanup(func() { SetLimiter(was) })
	setHandler(func(r *http.Request) (*http.Response, error) {
		n.mu.Lock()
		n.paths = append(n.paths, r.URL.Host+r.URL.Path)
		n.mu.Unlock()
		q := r.URL.Query()
		switch p := r.URL.Host + r.URL.Path; {
		case p == "api.nasdaq.com/api/screener/stocks" || p == "api.nasdaq.com/api/screener/etf":
			if n.nasdaq == nil {
				return status(r, 500, "down"), nil
			}
			return jsonResp(r, 200, map[string]any{"data": map[string]any{"rows": n.nasdaq}}), nil
		case p == "data.alpaca.markets/v2/stocks/snapshots":
			out := map[string]any{}
			for _, s := range strings.Split(q.Get("symbols"), ",") {
				if px, ok := n.snapshots[s]; ok {
					at, ok := n.traded[s]
					if !ok {
						at = screenNow().UTC().Format(time.RFC3339)
					}
					out[s] = map[string]any{"latestTrade": map[string]any{"p": px, "t": at}, "dailyBar": map[string]any{"c": px, "v": 1234},
						"prevDailyBar": map[string]any{"c": px / 1.01}}
				}
			}
			return jsonResp(r, 200, out), nil
		case strings.HasPrefix(p, "api.massive.com/v2/aggs/grouped/locale/us/market/stocks/"):
			date := p[strings.LastIndex(p, "/")+1:]
			rows, ok := n.grouped[date]
			if !ok {
				return jsonResp(r, 200, map[string]any{"resultsCount": 0, "results": []any{}}), nil
			}
			return jsonResp(r, 200, map[string]any{"resultsCount": len(rows), "results": rows}), nil
		case p == "api.binance.com/api/v3/exchangeInfo":
			return jsonResp(r, 200, map[string]any{"symbols": []map[string]string{
				{"symbol": "BTCUSDT", "status": "TRADING", "baseAsset": "BTC", "quoteAsset": "USDT"},
				{"symbol": "ETHUSDT", "status": "TRADING", "baseAsset": "ETH", "quoteAsset": "USDT"},
				{"symbol": "BTCUPUSDT", "status": "TRADING", "baseAsset": "BTCUP", "quoteAsset": "USDT"},
				{"symbol": "ETHBTC", "status": "TRADING", "baseAsset": "ETH", "quoteAsset": "BTC"},
			}}), nil
		case p == "api.binance.com/api/v3/ticker/24hr":
			return jsonResp(r, 200, []map[string]string{
				{"symbol": "BTCUSDT", "lastPrice": "100000", "priceChangePercent": "-2.5", "quoteVolume": "9000000000", "highPrice": "103000", "lowPrice": "99000"},
				{"symbol": "ETHUSDT", "lastPrice": "3000", "priceChangePercent": "4.1", "quoteVolume": "5000000000", "highPrice": "3100", "lowPrice": "2900"},
				{"symbol": "BTCUPUSDT", "lastPrice": "1", "priceChangePercent": "9", "quoteVolume": "10", "highPrice": "1", "lowPrice": "1"},
				{"symbol": "ETHBTC", "lastPrice": "0.03", "priceChangePercent": "1", "quoteVolume": "100", "highPrice": "1", "lowPrice": "1"},
			}), nil
		case p == "api.coingecko.com/api/v3/coins/markets":
			n.mu.Lock()
			n.coins++
			n.mu.Unlock()
			return jsonResp(r, 200, []map[string]any{
				{"id": "bitcoin", "symbol": "btc", "name": "Bitcoin", "current_price": 99000, "market_cap": 2e12, "market_cap_rank": 1, "price_change_percentage_24h": -2},
				{"id": "ethereum", "symbol": "eth", "name": "Ethereum", "current_price": 2990, "market_cap": 3.6e11, "market_cap_rank": 2, "price_change_percentage_24h": 4},
				{"id": "made-up", "symbol": "muc", "name": "Made Up", "current_price": 1, "market_cap": 1e6, "market_cap_rank": 3, "price_change_percentage_24h": 0},
			}), nil
		case p == "query1.finance.yahoo.com/v7/finance/spark":
			type meta struct {
				RegularMarketPrice         float64 `json:"regularMarketPrice"`
				RegularMarketChangePercent float64 `json:"regularMarketChangePercent"`
				RegularMarketVolume        float64 `json:"regularMarketVolume"`
				ShortName                  string  `json:"shortName"`
			}
			var result []map[string]any
			for _, s := range strings.Split(q.Get("symbols"), ",") {
				result = append(result, map[string]any{"symbol": s, "response": []map[string]any{{"meta": meta{100, 1, 1000, s}}}})
			}
			return jsonResp(r, 200, map[string]any{"spark": map[string]any{"result": result}}), nil
		case p == "api.upstox.com/v3/market-quote/ltp":
			data := map[string]any{}
			for _, k := range strings.Split(q.Get("instrument_key"), ",") {
				if k == n.unpriced {
					continue
				}
				data[k] = map[string]any{"last_price": 2500.0, "instrument_token": k, "volume": 10, "cp": 2450.0}
			}
			return jsonResp(r, 200, map[string]any{"status": "success", "data": data}), nil
		}
		return status(r, 404, "not recorded"), nil
	})
}

// fakeStore is a DailyStore with some symbols' bars, which records what was wanted.
type fakeStore struct {
	mu     sync.Mutex
	bars   map[string][]series.Candle
	wanted map[string]string
}

func (s *fakeStore) Daily(symbol string) []series.Candle { return s.bars[symbol] }
func (s *fakeStore) Want(_ context.Context, symbol, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wanted == nil {
		s.wanted = map[string]string{}
	}
	s.wanted[symbol] = reason
}

func withStore(t *testing.T, s *fakeStore) {
	t.Helper()
	SetDailyStore(s)
	t.Cleanup(func() { SetDailyStore(nil); clearTechnicals() })
}

// trend is n daily bars from start, each close step from the last.
func trend(n int, start, step float64) []series.Candle {
	out := make([]series.Candle, n)
	for i := range out {
		c := start + float64(i)*step
		out[i] = series.Candle{Time: int64(1700000000 + i*86400), Open: c - step/2, High: math.Max(c, c-step/2) + 0.5, Low: math.Min(c, c-step/2) - 0.5, Close: c, Volume: 1000}
	}
	return out
}

func rowOf(p market.ScreenPage, symbol string) (market.ScreenRow, bool) {
	i := slices.IndexFunc(p.Rows, func(r market.ScreenRow) bool { return r.Symbol == symbol })
	if i < 0 {
		return market.ScreenRow{}, false
	}
	return p.Rows[i], true
}

func columnIDs(p market.ScreenPage) []string {
	var out []string
	for _, c := range p.Columns {
		out = append(out, c.ID)
	}
	return out
}

func TestUSUniverseFromNasdaq(t *testing.T) {
	withScreenNet(t, nil, &screenNet{nasdaq: usRows})
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 4 || len(p.Rows) != 4 || p.Fresh.Source != "Nasdaq" || p.Missing != nil {
		t.Fatalf("%+v", p)
	}
	r, _ := rowOf(p, "US:AAPL")
	if r.Values["close"] != 262.10 || r.Values["market_cap"] != 3.9e12 || r.Texts["sector"] != "Technology" || r.Name != "AAPL Inc." {
		t.Errorf("%+v", r)
	}
	if cols := columnIDs(p); !slices.Contains(cols, "market_cap") || !slices.Contains(cols, "sector") || slices.Contains(cols, "rsi") {
		t.Errorf("columns %v", cols)
	}
}

func TestUSPricesOverlaidFromAlpaca(t *testing.T) {
	n := &screenNet{nasdaq: usRows, snapshots: map[string]float64{"AAPL": 263, "MSFT": 481, "XOM": 111, "TINY": 3.1},
		traded: map[string]string{"TINY": "2026-12-01T15:00:00Z"}}
	withScreenNet(t, testKeys{"alpaca/keyId": "PKMADEUP", "alpaca/secretKey": madeUpKey}, n)
	screenNow = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) } // 10:00 in New York
	defer func() { screenNow = time.Now }()
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us"})
	if err != nil {
		t.Fatal(err)
	}
	// On the IEX feed only the price: IEX's volume is a few percent of the day's, and its last close isn't the
	// official one, so the volume stays Nasdaq's and the change is from Nasdaq's previous close.
	r, _ := rowOf(p, "US:AAPL")
	prev := 262.10 / 1.008
	if r.Values["close"] != 263 || math.Abs(r.Values["change"]-(263/prev-1)*100) > 1e-9 || r.Values["volume"] != 4e7 || r.Values["market_cap"] != 3.9e12 {
		t.Errorf("%+v", r)
	}
	// A trade of another day isn't today's price.
	tiny, _ := rowOf(p, "US:TINY")
	if tiny.Values["close"] != 3 {
		t.Errorf("a stale trade overlaid: %+v", tiny)
	}
	// Not every price is Alpaca's, so the page is as current as the worse of the two.
	if p.Fresh.Kind != series.UnknownDelay {
		t.Errorf("fresh %+v", p.Fresh)
	}
	delete(n.traded, "TINY")
	clearScreens()
	p, _ = Screen(context.Background(), market.ScreenQuery{Market: "us"})
	if p.Fresh.Kind != series.LivePartial || p.Fresh.Source != "Alpaca" {
		t.Errorf("every price Alpaca's: fresh %+v", p.Fresh)
	}
	// Before the open an IEX trade is the pre-market's, and Nasdaq's row is still yesterday's session: the two
	// aren't one day's, so nothing is overlaid until the regular session.
	screenNow = func() time.Time { return time.Date(2026, 12, 9, 13, 0, 0, 0, time.UTC) } // 08:00 in New York
	clearScreens()
	p, _ = Screen(context.Background(), market.ScreenQuery{Market: "us"})
	if r, _ := rowOf(p, "US:AAPL"); r.Values["close"] != 262.10 || p.Fresh.Source != "Nasdaq" {
		t.Errorf("before the open: %+v, %+v", r, p.Fresh)
	}
	// One snapshot request for the four, each time.
	if a := n.asked("data.alpaca.markets/v2/stocks/snapshots"); a != 2 {
		t.Errorf("%d snapshot requests", a)
	}
}

func TestMassiveGroupedDailyWhenNasdaqFails(t *testing.T) {
	n := &screenNet{grouped: map[string][]map[string]any{}}
	// Massive's last two trading days before 2026-12-09 (a Wednesday) are the 7th and 8th.
	n.grouped["2026-12-08"] = []map[string]any{{"T": "AAPL", "c": 262.1, "v": 4e7, "o": 260, "h": 263, "l": 259}, {"T": "MSFT", "c": 480, "v": 2e7}}
	n.grouped["2026-12-07"] = []map[string]any{{"T": "AAPL", "c": 260, "v": 6e7}, {"T": "MSFT", "c": 485, "v": 1e7}}
	withScreenNet(t, testKeys{"massive/apiKey": madeUpKey, "massive/plan": "stocks-basic"}, n)
	screenNow = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) }
	defer func() { screenNow = time.Now }()
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us"})
	if err != nil {
		t.Fatal(err)
	}
	r, ok := rowOf(p, "US:AAPL")
	if !ok || r.Values["close"] != 262.1 || math.Abs(r.Values["change"]-(262.1/260-1)*100) > 1e-9 || p.Total != 2 {
		t.Errorf("%+v", p)
	}
	if p.Fresh.Kind != series.EndOfDay || p.Fresh.Source != "Massive" {
		t.Errorf("fresh %+v", p.Fresh)
	}
}

func TestColumnsWithoutASourceAreLeftOut(t *testing.T) {
	n := &screenNet{grouped: map[string][]map[string]any{"2026-12-08": {{"T": "AAPL", "c": 262.1, "v": 4e7}}, "2026-12-07": {{"T": "AAPL", "c": 260, "v": 6e7}}}}
	withScreenNet(t, testKeys{"massive/apiKey": madeUpKey, "massive/plan": "stocks-basic"}, n)
	screenNow = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) }
	defer func() { screenNow = time.Now }()
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us", Columns: []string{"close", "market_cap", "sector", "rsi"}})
	if err != nil {
		t.Fatal(err)
	}
	if cols := columnIDs(p); !slices.Equal(cols, []string{"close"}) {
		t.Errorf("columns %v", cols)
	}
}

func TestIndiaHundredWithoutAKeyFiveHundredWith(t *testing.T) {
	withScreenNet(t, nil, &screenNet{})
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "india", Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total < 90 || p.Total > 110 || p.Missing == nil || p.Missing.Provider != "upstox" || !strings.HasPrefix(p.Rows[0].Symbol, "YAHOO:") {
		t.Errorf("without a key: %d rows, %+v", p.Total, p.Missing)
	}
	withScreenNet(t, testKeys{"upstox/api_key": madeUpKey, "upstox/api_secret": madeUpSecret, "upstox/token": madeUpToken,
		"upstox/token_expires": time.Now().Add(6 * time.Hour).UTC().Format(time.RFC3339)}, &screenNet{})
	p, err = Screen(context.Background(), market.ScreenQuery{Market: "india", Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 500 || p.Missing != nil || p.Fresh.Source != "Upstox" {
		t.Errorf("with Upstox: %d rows, %+v %+v", p.Total, p.Missing, p.Fresh)
	}
	r, ok := rowOf(p, "NSE:RELIANCE")
	if !ok || r.Values["close"] != 2500 || r.Texts["sector"] == "" {
		t.Errorf("%+v", r)
	}
}

func TestCryptoPairsFromBinance(t *testing.T) {
	withScreenNet(t, nil, &screenNet{})
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "crypto-pairs", Sort: "volume", Desc: true})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 2 || p.Rows[0].Symbol != "BINANCE:BTCUSDT" || p.Rows[0].Values["change"] != -2.5 || p.Fresh.Source != "Binance" {
		t.Errorf("%+v", p)
	}
}

func TestTechnicalsComeFromTheStore(t *testing.T) {
	n := &screenNet{nasdaq: usRows}
	withScreenNet(t, nil, n)
	st := &fakeStore{bars: map[string][]series.Candle{"US:AAPL": trend(260, 100, 1), "US:MSFT": trend(260, 400, -1)}}
	withStore(t, st)
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us", Sort: "rsi", Desc: true})
	if err != nil {
		t.Fatal(err)
	}
	if cols := columnIDs(p); !slices.Contains(cols, "rsi") || !slices.Contains(cols, "rating") || !slices.Contains(cols, "sma200_dist") {
		t.Errorf("columns %v", cols)
	}
	aapl, _ := rowOf(p, "US:AAPL")
	msft, _ := rowOf(p, "US:MSFT")
	xom, _ := rowOf(p, "US:XOM")
	if aapl.Values["rsi"] < 70 || msft.Values["rsi"] > 30 || p.Rows[0].Symbol != "US:AAPL" || p.Rows[1].Symbol != "US:MSFT" {
		t.Errorf("rows %+v", p.Rows)
	}
	if _, ok := xom.Values["rsi"]; ok || st.wanted["US:XOM"] != "screener" || st.wanted["US:TINY"] != "screener" || st.wanted["US:AAPL"] != "" {
		t.Errorf("XOM %+v; wanted %v", xom, st.wanted)
	}
	// The screener's own requests only: no bars from upstream.
	n.mu.Lock()
	for _, p := range n.paths {
		if strings.Contains(p, "historical") || strings.Contains(p, "/chart") || strings.Contains(p, "klines") {
			t.Errorf("asked %s", p)
		}
	}
	n.mu.Unlock()
	if p.Missing == nil || !strings.Contains(p.Missing.Why, "background") {
		t.Errorf("missing %+v", p.Missing)
	}
}

func TestTechnicals(t *testing.T) {
	up := Technicals(trend(260, 100, 1))
	if up["rsi"] < 70 || up["rating"] <= 0.1 || up["macd"] <= 0 || math.Abs(up["sma20"]-(359-9.5)) > 1e-9 {
		t.Errorf("up %v", up)
	}
	// The distance from the 20-day average in percent.
	if d := (359 - up["sma20"]) / up["sma20"] * 100; math.Abs(up["sma20_dist"]-d) > 1e-9 {
		t.Errorf("distance %v, want %v", up["sma20_dist"], d)
	}
	down := Technicals(trend(260, 400, -1))
	if down["rsi"] > 30 || down["rating"] >= -0.1 {
		t.Errorf("down %v", down)
	}
	short := Technicals(trend(30, 100, 1))
	if _, ok := short["sma200"]; ok {
		t.Errorf("a 200-day average from 30 days: %v", short)
	}
}

func TestFiltersAndSort(t *testing.T) {
	withScreenNet(t, nil, &screenNet{nasdaq: usRows})
	q := market.ScreenQuery{Market: "us", Filters: []market.ScreenFilter{{Column: "market_cap", Op: ">", Value: 1e10}, {Column: "change", Op: "<", Value: 0}},
		Sort: "volume", Desc: true}
	p, err := Screen(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range p.Rows {
		got = append(got, r.Symbol)
	}
	if p.Total != 2 || !slices.Equal(got, []string{"US:MSFT", "US:XOM"}) {
		t.Errorf("%d %v", p.Total, got)
	}
	q.Offset, q.Limit = 1, 1
	p, _ = Screen(context.Background(), q)
	if p.Total != 2 || len(p.Rows) != 1 || p.Rows[0].Symbol != "US:XOM" {
		t.Errorf("the second page: %+v", p)
	}
	p, _ = Screen(context.Background(), market.ScreenQuery{Market: "us", Filters: []market.ScreenFilter{{Column: "sector", Op: "is", Text: "Energy"}}})
	if p.Total != 1 || p.Rows[0].Symbol != "US:XOM" {
		t.Errorf("by sector: %+v", p)
	}
}

func TestTheCustomConditionStillWorks(t *testing.T) {
	withScreenNet(t, nil, &screenNet{nasdaq: usRows})
	falling, rising := trend(100, 400, -1), trend(100, 100, 1)
	withStore(t, &fakeStore{bars: map[string][]series.Candle{"US:AAPL": rising, "US:MSFT": falling}})
	rules := `{"indicators":{"r":{"id":"rsi"}},"rules":[{"left":"r","op":"<","right":30}]}`
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us", Filters: []market.ScreenFilter{{Rules: json.RawMessage(rules)}}})
	if err != nil {
		t.Fatal(err)
	}
	// What /api/scan's rule gives on the same bars.
	scan := func(bars []series.Candle) bool {
		body, _ := backtest.Decode([]byte(rules))
		build := backtest.ConditionFn(bars, backtest.Prop(body, "indicators"), backtest.On("US:X", "1D"))
		test, err := build(backtest.Prop(body, "rules").([]any)[0])
		if err != nil {
			t.Fatal(err)
		}
		ok, _ := test(len(bars) - 1)
		return ok
	}
	if !scan(falling) || scan(rising) {
		t.Fatal("the scan itself")
	}
	if p.Total != 1 || p.Rows[0].Symbol != "US:MSFT" {
		t.Errorf("%+v", p)
	}
	if _, err := Screen(context.Background(), market.ScreenQuery{Market: "us", Filters: []market.ScreenFilter{{Rules: json.RawMessage(`{"rules":[{"left":"nope"}]}`)}}}); err == nil {
		t.Error("a rule that can't be read")
	}
}

func TestHeatmapUSIsTheFiveHundredLargest(t *testing.T) {
	var rows []map[string]any
	for i := range 600 {
		rows = append(rows, nqRow(fmt.Sprintf("T%03d", i), 10, float64(i%7-3), 1000, float64(i+1)*1e9, []string{"Technology", "Energy", "Utilities"}[i%3]))
	}
	withScreenNet(t, nil, &screenNet{nasdaq: rows})
	h, err := Heatmap(context.Background(), market.HeatmapQuery{Market: "us"})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Tiles) != 500 || h.Tiles[0].Symbol != "US:T599" || h.Tiles[499].Size != 101e9 || h.Tiles[0].Group == "" {
		t.Errorf("%d tiles, first %+v, last %+v", len(h.Tiles), h.Tiles[0], h.Tiles[len(h.Tiles)-1])
	}
	if h.Missing == nil || !strings.Contains(h.Missing.Why, "500 largest") {
		t.Errorf("%+v", h.Missing)
	}
}

func TestHeatmapCryptoRefreshesEveryTenMinutesAtMost(t *testing.T) {
	n := &screenNet{}
	withScreenNet(t, nil, n)
	h, err := Heatmap(context.Background(), market.HeatmapQuery{Market: "crypto"})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Tiles) != 3 || h.Tiles[0].Symbol != "BINANCE:BTCUSDT" || h.Tiles[0].Change != -2.5 || h.Tiles[0].Group != "" || h.Attribution != "Data from CoinGecko" {
		t.Errorf("%+v", h)
	}
	// A coin Binance doesn't list keeps CoinGecko's figure, under CoinGecko's own name for it.
	if h.Tiles[2].Symbol != "" && !strings.HasPrefix(h.Tiles[2].Symbol, "CRYPTO:") || h.Tiles[2].Name != "Made Up" {
		t.Errorf("%+v", h.Tiles[2])
	}
	Heatmap(context.Background(), market.HeatmapQuery{Market: "crypto"})
	if n.coins != 1 {
		t.Errorf("CoinGecko asked %d times", n.coins)
	}
}

func TestAPanelSaysWhenASourceRests(t *testing.T) {
	n := &screenNet{nasdaq: usRows, grouped: map[string][]map[string]any{"2026-12-08": {{"T": "AAPL", "c": 262.1, "v": 4e7}}, "2026-12-07": {{"T": "AAPL", "c": 260, "v": 6e7}}}}
	withScreenNet(t, testKeys{"massive/apiKey": madeUpKey, "massive/plan": "stocks-basic"}, n)
	screenNow = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) }
	defer func() { screenNow = time.Now }()
	until := time.Now().Add(time.Minute).Truncate(time.Second)
	ActiveLimiter().Rest("nasdaq", until, "made up")
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "us"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Fresh.Source != "Massive" || p.Total != 1 {
		t.Errorf("the next source doesn't serve: %+v", p)
	}
	ActiveLimiter().Rest("massive", until, "made up")
	clearScreens()
	p, err = Screen(context.Background(), market.ScreenQuery{Market: "us"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 0 || p.Missing == nil || !p.Missing.Until.Equal(until) || !strings.Contains(p.Missing.Why, "Nasdaq is resting") {
		t.Errorf("nothing left: %+v %+v", p, p.Missing)
	}
}

func TestTheOldScreenerRouteIsUnchanged(t *testing.T) {
	n := &screenNet{nasdaq: usRows}
	withScreenNet(t, testKeys{"massive/apiKey": madeUpKey, "alpaca/keyId": "PKMADEUP", "alpaca/secretKey": madeUpKey}, n)
	v, err := StockScreener(context.Background(), "stocks")
	if err != nil {
		t.Fatal(err)
	}
	rows, ok := v.([]ScreenerRow)
	if !ok || len(rows) != 4 || rows[0].Symbol != "US:AAPL" {
		t.Errorf("%T %+v", v, v)
	}
	if n.asked("api.massive.com") != 0 || n.asked("data.alpaca.markets") != 0 {
		t.Errorf("asked %v", n.paths)
	}
}

// A custom condition is a scan of every row: it takes /api/scan's limits, a few to a query, and stops when its
// caller goes away.
func TestCustomConditionsHaveLimits(t *testing.T) {
	withScreenNet(t, nil, &screenNet{nasdaq: usRows})
	withStore(t, &fakeStore{bars: map[string][]series.Candle{"US:AAPL": trend(100, 100, 1), "US:MSFT": trend(100, 400, -1)}})
	rule := market.ScreenFilter{Rules: json.RawMessage(`{"indicators":{"r":{"id":"rsi"}},"rules":[{"left":"r","op":"<","right":30}]}`)}
	ask := func(ctx context.Context, filters ...market.ScreenFilter) error {
		_, err := Screen(ctx, market.ScreenQuery{Market: "us", Filters: filters})
		return err
	}
	if err := ask(context.Background(), rule, rule, rule); err != nil {
		t.Errorf("three: %v", err)
	}
	if err := ask(context.Background(), rule, rule, rule, rule); errStatus(err) != 400 {
		t.Errorf("four: %v", err)
	}
	var inds []string
	for i := range 51 {
		inds = append(inds, fmt.Sprintf(`"i%d":{"id":"sma"}`, i))
	}
	many := market.ScreenFilter{Rules: json.RawMessage(`{"indicators":{` + strings.Join(inds, ",") + `},"rules":[{"left":"close","op":">","right":1}]}`)}
	if err := ask(context.Background(), many); errStatus(err) != 400 {
		t.Errorf("51 indicators: %v", err)
	}
	rules := strings.TrimSuffix(strings.Repeat(`{"left":"close","op":">","right":1},`, 201), ",")
	if err := ask(context.Background(), market.ScreenFilter{Rules: json.RawMessage(`{"rules":[` + rules + `]}`)}); errStatus(err) != 400 {
		t.Errorf("201 rules: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ask(ctx, rule); !errors.Is(err, context.Canceled) {
		t.Errorf("a caller gone: %v", err)
	}
}

// A Nifty 500 stock that Upstox doesn't price (its ISIN changed since the list was copied) is counted.
func TestUnpricedNiftyStocksAreCounted(t *testing.T) {
	withScreenNet(t, testKeys{"upstox/api_key": madeUpKey, "upstox/api_secret": madeUpSecret, "upstox/token": madeUpToken,
		"upstox/token_expires": time.Now().Add(6 * time.Hour).UTC().Format(time.RFC3339)}, &screenNet{unpriced: "NSE_EQ|INE002A01018"})
	p, err := Screen(context.Background(), market.ScreenQuery{Market: "india"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 499 || p.Missing == nil || p.Missing.What != "1 of the Nifty 500" || !strings.Contains(p.Missing.Why, nifty500Date) {
		t.Errorf("%d %+v", p.Total, p.Missing)
	}
}

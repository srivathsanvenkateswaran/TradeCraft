package providers

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
)

// CryptoRow is one row of the crypto screener. High and Low are absent on Kraken's fallback.
type CryptoRow struct {
	Ticker    string   `json:"ticker"`
	Symbol    string   `json:"symbol"`
	Name      string   `json:"name"`
	Price     jsonx.F  `json:"price"`
	ChangePct jsonx.F  `json:"changePct"`
	Volume    jsonx.F  `json:"volume"`
	High      *jsonx.F `json:"high,omitempty"`
	Low       *jsonx.F `json:"low,omitempty"`
	Sector    string   `json:"sector"`
}

var (
	leveragedRe  = regexp.MustCompile(`(UP|DOWN|BULL|BEAR)USDT$`)
	usdEndRe     = regexp.MustCompile(`USD$`)
	krakenSkipRe = regexp.MustCompile(`USDT?USD$|^Z|EURUSD|GBPUSD`)
	upperThreeRe = regexp.MustCompile(`^[A-Z]{3}$`)
)

// CryptoScreener is every Binance USDT pair with its 24-hour stats, or Kraken's USD pairs when
// Binance is blocked.
func CryptoScreener(ctx context.Context) (any, error) {
	ctx = orPriority(detach(ctx), PriorityScreener)
	if httpx.Offline {
		b, err := fixture("screener-crypto.json")
		if err != nil {
			return nil, err
		}
		return json.RawMessage(b), nil
	}
	return cached("screener:crypto", 20*time.Second, func() (any, error) {
		// The crypto screener's chain: Binance's USDT pairs, then Kraken's USD pairs when Binance is blocked.
		var err error
		for _, p := range ChainFor(Crypto, Screener, true) {
			if fn := cryptoScreeners[p.ID()]; fn != nil {
				var rows []CryptoRow
				if rows, err = fn(ctx); err == nil {
					return rows, nil
				}
			}
		}
		return nil, err
	})
}

// cryptoScreeners are the crypto screener's sources, by provider id.
var cryptoScreeners = map[string]func(ctx context.Context) ([]CryptoRow, error){
	"binance": binanceScreener,
	"kraken":  krakenScreener,
}

// krakenScreener is Kraken's USD pairs, the change measured from today's UTC open.
func krakenScreener(ctx context.Context) ([]CryptoRow, error) {
	var j krakenReply
	if err := getJSON(ctx, "https://api.kraken.com/0/public/Ticker", nil, &j); err != nil {
		return nil, err
	}
	out := []CryptoRow{}
	for _, e := range orderedObject(j.Result) {
		k := e.Key
		if !usdEndRe.MatchString(k) || krakenSkipRe.MatchString(k) {
			continue
		}
		var v struct {
			C []jnum `json:"c"`
			O jnum   `json:"o"`
			V []jnum `json:"v"`
			P []jnum `json:"p"`
		}
		v.O = jnum(nan)
		json.Unmarshal(e.Val, &v)
		name := strings.TrimSuffix(k, "USD")
		if len(name) == 4 && name[0] == 'X' && upperThreeRe.MatchString(name[1:]) {
			name = name[1:]
		}
		price := at(v.C, 0)
		out = append(out, CryptoRow{
			Ticker: k, Symbol: "KRAKEN:" + k, Name: name,
			Price:     jsonx.F(price),
			ChangePct: jsonx.F((price - float64(v.O)) / float64(v.O) * 100),
			Volume:    jsonx.F(at(v.V, 1) * at(v.P, 1)),
			Sector:    "Crypto",
		})
	}
	return out, nil
}

func binanceScreener(ctx context.Context) ([]CryptoRow, error) {
	bin := binanceSymbolMap(ctx)
	raw, err := binanceGet(ctx, "/api/v3/ticker/24hr")
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Symbol             string `json:"symbol"`
		LastPrice          jnum   `json:"lastPrice"`
		PriceChangePercent jnum   `json:"priceChangePercent"`
		QuoteVolume        jnum   `json:"quoteVolume"`
		HighPrice          jnum   `json:"highPrice"`
		LowPrice           jnum   `json:"lowPrice"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	out := make([]CryptoRow, 0, 600)
	for _, r := range rows {
		s, ok := bin.m[r.Symbol]
		if !ok || s.quote != "USDT" || leveragedRe.MatchString(r.Symbol) || !(r.QuoteVolume > 0) {
			continue
		}
		hi, lo := jsonx.F(r.HighPrice), jsonx.F(r.LowPrice)
		out = append(out, CryptoRow{
			Ticker: r.Symbol, Symbol: "BINANCE:" + r.Symbol, Name: s.base,
			Price: jsonx.F(r.LastPrice), ChangePct: jsonx.F(r.PriceChangePercent), Volume: jsonx.F(r.QuoteVolume),
			High: &hi, Low: &lo, Sector: "Crypto",
		})
	}
	return out, nil
}

// StockScreener is the US stock (kind "stocks") or ETF ("etf") screener.
func StockScreener(ctx context.Context, kind string) (any, error) {
	ctx = orPriority(detach(ctx), PriorityScreener)
	if httpx.Offline {
		b, err := fixture("screener-us.json")
		if err != nil {
			return nil, err
		}
		return json.RawMessage(b), nil
	}
	var v any
	err := statusError(502, "No source has a US screener")
	for _, p := range ChainFor(USStock, Screener, true) {
		if fn := stockScreeners[p.ID()]; fn != nil {
			if v, err = fn(ctx, kind); err == nil {
				return v, nil
			}
		}
	}
	return v, err
}

// stockScreeners are the US screener's sources, by provider id.
var stockScreeners = map[string]func(ctx context.Context, kind string) (any, error){
	"nasdaq": func(ctx context.Context, kind string) (any, error) { return nasdaqScreener(ctx, kind) },
}

// CalendarEvent is one row of this week's economic calendar. Values pass through as sent.
type CalendarEvent struct {
	Title    json.RawMessage `json:"title,omitempty"`
	Country  json.RawMessage `json:"country,omitempty"`
	Date     json.RawMessage `json:"date,omitempty"`
	Impact   json.RawMessage `json:"impact,omitempty"`
	Forecast json.RawMessage `json:"forecast,omitempty"`
	Previous json.RawMessage `json:"previous,omitempty"`
}

// EconomicCalendar is this week's economic events (Forex Factory's feed).
func EconomicCalendar(ctx context.Context) ([]CalendarEvent, error) {
	ctx = detach(ctx)
	if httpx.Offline {
		return []CalendarEvent{}, nil
	}
	return cached("calendar", 30*time.Minute, func() ([]CalendarEvent, error) {
		var rows []CalendarEvent
		if err := getJSON(ctx, "https://nfs.faireconomy.media/ff_calendar_thisweek.json", nil, &rows); err != nil {
			return nil, err
		}
		mark("calendar", true, nil)
		if rows == nil {
			rows = []CalendarEvent{}
		}
		return rows, nil
	})
}

// ProbeResult is one source's answer to /api/probe.
type ProbeResult struct {
	OK    bool    `json:"ok"`
	Ms    *int64  `json:"ms,omitempty"`
	Error *string `json:"error,omitempty"`
}

// ProbeAll asks every source once and reports which answer from here.
func ProbeAll(ctx context.Context) map[string]ProbeResult {
	ctx = detach(ctx)
	get := func(url string, headers httpx.Headers) func() error {
		return func() error {
			var v json.RawMessage
			return getJSON(ctx, url, headers, &v)
		}
	}
	checks := map[string]func() error{
		"Binance (crypto)": func() error {
			_, err := binanceGet(ctx, "/api/v3/ping")
			return err
		},
		"Coinbase (crypto fallback)":      get("https://api.exchange.coinbase.com/products/BTC-USD/ticker", nil),
		"Kraken (crypto + forex)":         get("https://api.kraken.com/0/public/Time", nil),
		"Nasdaq (US stocks)":              get("https://api.nasdaq.com/api/quote/AAPL/info?assetclass=stocks", NQ),
		"Yahoo (global, intraday stocks)": get("https://query1.finance.yahoo.com/v8/finance/chart/SPY?interval=1d&range=5d", yahooHeaders),
		"Economic calendar":               get("https://nfs.faireconomy.media/ff_calendar_thisweek.json", nil),
	}
	for k, fn := range feedProbes(ctx) {
		checks[k] = fn
	}
	if httpx.Offline {
		for k := range checks {
			checks[k] = func() error { return errors.New("not asked: QT_OFFLINE is set") }
		}
	}
	out := make(map[string]ProbeResult, len(checks))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, fn := range checks {
		wg.Go(func() {
			t := time.Now()
			var r ProbeResult
			if err := fn(); err != nil {
				msg := err.Error()
				r.Error = &msg
			} else {
				ms := time.Since(t).Milliseconds()
				r.OK, r.Ms = true, &ms
			}
			mu.Lock()
			out[name] = r
			mu.Unlock()
		})
	}
	wg.Wait()
	return out
}

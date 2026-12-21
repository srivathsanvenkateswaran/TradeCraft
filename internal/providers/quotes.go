package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
)

// Quote is the latest price and day change for one symbol, or the reason there is none.
type Quote struct {
	Price     float64
	ChangePct float64
	// PrevClose is the close the day's change is from, when the source says it (Nasdaq's net change, Upstox's
	// and Angel One's close, a Binance pair's daily bars, a daily chart's bar before the last); 0 when it
	// doesn't. A row works the change out from it as the price moves: worked back from a percent that the
	// source rounds to 2 decimals (Nasdaq's "1.26%"), the amount is off by up to 0.005 % of the price.
	PrevClose float64
	Volume    float64
	// ExtPrice is the last trade outside the regular session, when the market is in its pre- or post-market
	// hours or closed after them (afterhours.go), 0 otherwise; Price and ChangePct are then the regular
	// session's close and change. ExtChangePct is the trade's change from that close, and Session "pre" or
	// "post", which hours it is of.
	ExtPrice     float64
	ExtChangePct float64
	Session      string
	Status       json.RawMessage // Nasdaq's market status, when it sent one
	// Market is what the paper account's session tables say the market is doing ("open", "pre", "post",
	// "closed"), for a US stock: the server sets it on /api/quotes, so that a page says what the account
	// does with an order, whose own status (Nasdaq's) can lag the tables at a session's change.
	Market string
	Error  string
	// Fresh is how current the price is, as the source that served it declares: the watchlist's data-mode
	// letter. Zero when nothing said so (the offline fixture, an imported file).
	Fresh series.Freshness
}

// MarshalJSON writes {price, changePct, volume[, prevClose][, extPrice, extChangePct, session][, status][, fresh]}
// or {error}. The first three are the Node app's; prevClose is left out without one, the extended-hours trade
// without one, and fresh when it says nothing, so an answer nobody marked reads as it did before.
func (q Quote) MarshalJSON() ([]byte, error) {
	if q.Error != "" {
		return json.Marshal(map[string]string{"error": q.Error})
	}
	var b bytes.Buffer
	b.WriteString(`{"price":`)
	b.Write(jsonx.Num(q.Price))
	b.WriteString(`,"changePct":`)
	b.Write(jsonx.Num(q.ChangePct))
	b.WriteString(`,"volume":`)
	b.Write(jsonx.Num(q.Volume))
	if q.PrevClose > 0 && !math.IsInf(q.PrevClose, 0) {
		b.WriteString(`,"prevClose":`)
		b.Write(jsonx.Num(q.PrevClose))
	}
	if q.ExtPrice > 0 && !math.IsInf(q.ExtPrice, 0) {
		b.WriteString(`,"extPrice":`)
		b.Write(jsonx.Num(q.ExtPrice))
		b.WriteString(`,"extChangePct":`)
		b.Write(jsonx.Num(q.ExtChangePct))
		s, _ := json.Marshal(q.Session)
		b.WriteString(`,"session":`)
		b.Write(s)
	}
	if q.Status != nil {
		b.WriteString(`,"status":`)
		b.Write(q.Status)
	}
	if q.Market != "" {
		m, _ := json.Marshal(q.Market)
		b.WriteString(`,"market":`)
		b.Write(m)
	}
	if q.Fresh != (series.Freshness{}) {
		f, err := json.Marshal(q.Fresh)
		if err != nil {
			return nil, err
		}
		b.WriteString(`,"fresh":`)
		b.Write(f)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// parallel runs fn for each index with at most n at once.
func parallel(count, n int, fn func(i int)) {
	sem := make(chan struct{}, n)
	var wg sync.WaitGroup
	for i := range count {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			fn(i)
		})
	}
	wg.Wait()
}

// GetQuotes is the latest price and day change for a list of symbols (watchlists, paper trading,
// heatmaps), keyed by resolved id. Symbols that don't resolve are left out.
func GetQuotes(ctx context.Context, symbols []string) map[string]Quote {
	ctx = orPriority(detach(ctx), PriorityWatchlist)
	out := map[string]Quote{}
	var mu sync.Mutex
	resolved := make([]*Symbol, len(symbols))
	parallel(len(symbols), 16, func(i int) {
		if s, err := Resolve(ctx, symbols[i]); err == nil {
			resolved[i] = &s
		}
	})
	// The batch sources first, in each class's chain order (Binance's tickers, then Nasdaq's watchlist); what
	// they leave out is each symbol's own daily chart.
	if !httpx.Offline {
		for _, class := range []AssetClass{Crypto, USStock, INStock} {
			for _, p := range ChainFor(class, Quotes, true) {
				if batch := quoteBatches[p.ID()]; batch != nil {
					had := len(out)
					var before map[string]bool
					if had > 0 {
						before = make(map[string]bool, had)
						for id := range out {
							before[id] = true
						}
					}
					batch(ctx, resolved, out)
					if len(out) == had {
						continue
					}
					// What this batch added is as current as its source declares its quotes of the class.
					fresh := freshnessOf(p, class, Quotes, "")
					for id, q := range out {
						if !before[id] {
							q.Fresh = fresh
							out[id] = q
						}
					}
				}
			}
		}
	}
	var todo []*Symbol
	for _, r := range resolved {
		if r == nil {
			continue
		}
		if _, ok := out[r.ID]; !ok {
			todo = append(todo, r)
		}
	}
	parallel(len(todo), 8, func(i int) {
		r := todo[i]
		var q Quote
		chart, err := GetCandles(ctx, r.ID, "1D", 3)
		if err != nil {
			q = quoteError(err)
		} else if len(chart.Candles) == 0 {
			q.Error = "Cannot read properties of undefined (reading 'close')"
		} else {
			c := chart.Candles
			lastBar := c[len(c)-1]
			q.Price, q.Volume, q.Fresh = lastBar.Close, lastBar.Volume, chart.Freshness
			if len(c) > 1 {
				prev := c[len(c)-2]
				q.ChangePct, q.PrevClose = (lastBar.Close-prev.Close)/prev.Close*100, prev.Close
			}
		}
		mu.Lock()
		out[r.ID] = q
		mu.Unlock()
	})
	return out
}

// onceWait bounds how long GetQuotesOnce waits for the closes that its first answer asked for.
const onceWait = 8 * time.Second

// GetQuotesOnce is GetQuotes for a caller that asks once and goes, such as the CLI's and the MCP server's quote:
// a change that the background closes (a Binance pair's day close, a US stock's daily bars outside regular hours)
// will give is waited for, up to onceWait, and the quotes are asked for again, so that the answer has it.
func GetQuotesOnce(ctx context.Context, symbols []string) map[string]Quote {
	out := GetQuotes(ctx, symbols)
	pending := false
	for _, q := range out {
		if q.Error == "" && math.IsNaN(q.ChangePct) {
			pending = true
		}
	}
	if !pending {
		return out
	}
	deadline := time.Now().Add(onceWait)
	for (sessCloses.Busy() > 0 || dayCloses.Busy() > 0) && time.Now().Before(deadline) && ctx.Err() == nil {
		time.Sleep(20 * time.Millisecond)
	}
	return GetQuotes(ctx, symbols)
}

// quoteBatches are the sources that quote many symbols in one request, by provider id. Each fills out for the
// symbols it serves that out doesn't have yet.
var quoteBatches = map[string]func(ctx context.Context, symbols []*Symbol, out map[string]Quote){
	"binance":  binanceQuotes,
	"nasdaq":   nasdaqQuotes,
	"upstox":   indiaBatch("upstox", upstoxQuotes),
	"angelone": indiaBatch("angelone", angelQuotes),
}

// binanceQuotes is Binance's 24-hour tickers for the spot pairs among symbols.
func binanceQuotes(ctx context.Context, symbols []*Symbol, out map[string]Quote) {
	var binance []string
	for _, r := range symbols {
		if _, done := out[symID(r)]; r == nil || done {
			continue
		}
		if r.Exchange == "BINANCE" && !strings.HasSuffix(r.Ticker, ".P") {
			binance = append(binance, r.Ticker)
		}
	}
	if len(binance) == 0 {
		return
	}
	sort.Strings(binance)
	list, _ := json.Marshal(binance)
	raw, err := cached("binance:24h:"+strings.Join(binance, ","), 3*time.Second, func() ([]byte, error) {
		return binanceGet(ctx, "/api/v3/ticker/24hr?symbols="+encodeURIComponent(string(list)))
	})
	if err != nil {
		return
	}
	var rows []struct {
		Symbol             string `json:"symbol"`
		LastPrice          jnum   `json:"lastPrice"`
		PriceChangePercent jnum   `json:"priceChangePercent"`
		QuoteVolume        jnum   `json:"quoteVolume"`
	}
	if json.Unmarshal(raw, &rows) != nil {
		return
	}
	// The ticker's change is of the rolling 24 hours; the day's is from the close before today's bar
	// (daybasis.go). A pair whose close isn't known yet has its price now, no change, and its close asked for
	// in the background for the next request: the first request of the day for a long list doesn't wait for
	// a kline request of each pair. One whose daily bars can't be had has no change rather than the rolling one.
	now := quoteNow()
	for _, r := range rows {
		id, price := "BINANCE:"+r.Symbol, float64(r.LastPrice)
		q := Quote{Price: price, ChangePct: math.NaN(), Volume: float64(r.QuoteVolume)}
		if prev, ok := dayCloses.Cached(id, now); ok {
			q.ChangePct, q.PrevClose = ChangeFrom(price, prev), orZero(prev)
		} else {
			dayCloses.Start(id, now)
		}
		out[id] = q
	}
}

// nasdaqQuotes is Nasdaq's watchlist quotes for the US stocks among symbols.
func nasdaqQuotes(ctx context.Context, symbols []*Symbol, out map[string]Quote) {
	var us []*Symbol
	for _, r := range symbols {
		if _, done := out[symID(r)]; r != nil && r.Exchange == "US" && !done {
			us = append(us, r)
		}
	}
	if len(us) == 0 {
		return
	}
	tickers := make([]string, len(us))
	for i, r := range us {
		tickers[i] = r.Ticker
	}
	if live, err := nasdaqQuotesOf(ctx, tickers, "", true); err == nil {
		for _, r := range us {
			if q, ok := live[r.Ticker]; ok {
				out[r.ID] = q
			}
		}
	}
}

// quoteError is the quote for a symbol whose chart failed, its reason redacted as a chart's is.
func quoteError(err error) Quote { return Quote{Error: RedactText(err.Error())} }

func symID(s *Symbol) string {
	if s == nil {
		return ""
	}
	return s.ID
}

// Spread is a live bid and ask (GET /api/spread).
type Spread struct {
	Symbol    string  `json:"symbol"`
	Bid       float64 `json:"bid"`
	Ask       float64 `json:"ask"`
	SpreadPct float64 `json:"spreadPct"`
	Source    string  `json:"source"`
}

// GetSpread is the live bid and ask for the tester's spread setting. Only the crypto exchanges
// publish one for free.
func GetSpread(ctx context.Context, rawSymbol string) (Spread, error) {
	ctx = detach(ctx)
	s, err := Resolve(ctx, rawSymbol)
	if err != nil {
		return Spread{}, err
	}
	var bid, ask float64
	var source string
	pair := ""
	if len(s.Ticker) >= 2 { // ticker.slice(0, -2)
		pair = s.Ticker[:len(s.Ticker)-2]
	}
	switch {
	case s.Exchange == "BINANCE" && strings.HasSuffix(s.Ticker, ".P"):
		raw, err := binanceFuturesGet(ctx, "/fapi/v1/ticker/bookTicker?symbol="+encodeURIComponent(pair))
		if err != nil {
			return Spread{}, err
		}
		var r struct{ BidPrice, AskPrice jnum }
		json.Unmarshal(raw, &r)
		bid, ask, source = float64(r.BidPrice), float64(r.AskPrice), "Binance futures"
	case s.Exchange == "BYBIT":
		var j struct {
			RetCode jnum   `json:"retCode"`
			RetMsg  string `json:"retMsg"`
			Result  struct {
				List []struct {
					Bid1Price jnum `json:"bid1Price"`
					Ask1Price jnum `json:"ask1Price"`
				} `json:"list"`
			} `json:"result"`
		}
		if err := getJSON(ctx, "https://api.bybit.com/v5/market/tickers?category=linear&symbol="+encodeURIComponent(pair), nil, &j); err != nil {
			return Spread{}, err
		}
		if j.RetCode != 0 {
			return Spread{}, fmt.Errorf("Bybit: %s", j.RetMsg)
		}
		if len(j.Result.List) == 0 {
			return Spread{}, errors.New("Cannot read properties of undefined (reading 'bid1Price')")
		}
		bid, ask, source = float64(j.Result.List[0].Bid1Price), float64(j.Result.List[0].Ask1Price), "Bybit"
	case s.Exchange == "BLOFIN":
		var j struct {
			Code json.RawMessage `json:"code"`
			Msg  string          `json:"msg"`
			Data []struct {
				BidPrice jnum `json:"bidPrice"`
				AskPrice jnum `json:"askPrice"`
			} `json:"data"`
		}
		if err := getJSON(ctx, "https://openapi.blofin.com/api/v1/market/tickers?instId="+encodeURIComponent(blofinInst(pair)), nil, &j); err != nil {
			return Spread{}, err
		}
		if string(j.Code) != `"0"` {
			return Spread{}, fmt.Errorf("BloFin: %s", j.Msg)
		}
		if len(j.Data) == 0 {
			return Spread{}, errors.New("Cannot read properties of undefined (reading 'bidPrice')")
		}
		bid, ask, source = float64(j.Data[0].BidPrice), float64(j.Data[0].AskPrice), "BloFin"
	case s.Exchange == "BINANCE":
		raw, err := binanceGet(ctx, "/api/v3/ticker/bookTicker?symbol="+encodeURIComponent(s.Ticker))
		if err != nil {
			return Spread{}, err
		}
		var r struct{ BidPrice, AskPrice jnum }
		json.Unmarshal(raw, &r)
		bid, ask, source = float64(r.BidPrice), float64(r.AskPrice), "Binance"
	case s.Exchange == "COINBASE":
		var r struct{ Bid, Ask jnum }
		if err := getJSON(ctx, "https://api.exchange.coinbase.com/products/"+encodeURIComponent(s.Ticker)+"/ticker", nil, &r); err != nil {
			return Spread{}, err
		}
		bid, ask, source = float64(r.Bid), float64(r.Ask), "Coinbase"
	case s.Exchange == "KRAKEN":
		var j krakenReply
		if err := getJSON(ctx, "https://api.kraken.com/0/public/Ticker?pair="+encodeURIComponent(s.Ticker), nil, &j); err != nil {
			return Spread{}, err
		}
		if len(j.Error) > 0 {
			return Spread{}, fmt.Errorf("Kraken: %s", strings.Join(j.Error, ", "))
		}
		entries := orderedObject(j.Result)
		if len(entries) == 0 {
			return Spread{}, errors.New("Cannot read properties of undefined (reading 'b')")
		}
		var r struct{ B, A []jnum }
		json.Unmarshal(entries[0].Val, &r)
		bid, ask, source = at(r.B, 0), at(r.A, 0), "Kraken"
	default:
		return Spread{}, badInput("A live spread is only published for crypto (Binance, Bybit, BloFin, Coinbase and Kraken). Enter one by hand for this market.")
	}
	if !(bid > 0 && ask >= bid) {
		return Spread{}, fmt.Errorf("%s sent no usable bid and ask", source)
	}
	return Spread{Symbol: s.ID, Bid: bid, Ask: ask, SpreadPct: 200 * (ask - bid) / (ask + bid), Source: source}, nil
}

// quoteNow is the clock of the quotes' day closes; a test sets it.
var quoteNow = time.Now

// orZero is v, or 0 for NaN or an infinity: a Quote's PrevClose without one.
func orZero(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// prevCloseOf is the close before a price that changed by net, when the source's percent pct agrees with it to
// within its rounding to 2 decimals; 0 otherwise, as for a net change the source didn't send ("UNCH" reads 0).
func prevCloseOf(price, net, pct float64) float64 {
	prev := price - net
	if price <= 0 || prev <= 0 || net == 0 && pct != 0 {
		return 0
	}
	if math.Abs((price-prev)/prev*100-pct) > 0.0051+1e-9 {
		return 0
	}
	return prev
}

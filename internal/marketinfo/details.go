package marketinfo

// A symbol's details: its price and day's change from its chart's chain (with that chain's freshness), its
// market's status from internal/sessions, and its name, listing and key stats from the fundamentals chain:
// Finnhub's profile and basic financials with its key, else Nasdaq's summary; a coin's from CoinGecko.

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// Details is symbol's name, listing, price, status and key stats.
func (l *Local) Details(ctx context.Context, symbol string) (market.Details, error) {
	ctx = panel(ctx, providers.PriorityScreener)
	if err := ctx.Err(); err != nil { // the chart chain below is shared, and doesn't end with this caller
		return market.Details{}, err
	}
	sym, class, err := resolve(ctx, symbol)
	if err != nil {
		return market.Details{}, err
	}
	d := market.Details{Symbol: sym.ID, Type: typeOf(sym, class), Currency: currencyOf(sym, class)}
	now := l.now()
	if ex := sessions.For(sym.ID); ex.HasHours() {
		d.Status = market.MarketStatus(ex.StatusAt(now).State)
		if next, ok := ex.Countdown(now); ok {
			d.NextChange = next
		}
	} else if providers.KindOf(sym.ID) == "crypto" {
		d.Status = market.Open // every hour of every day
	}
	chart, err := providers.GetCandles(ctx, sym.ID, "1D", 31)
	if err == nil && len(chart.Candles) == 0 {
		err = statusError(404, "no bars")
	}
	if err != nil {
		d.Missing = priceMissing(sym, class, err)
	} else {
		c := chart.Candles
		last := c[len(c)-1]
		d.Price, d.Volume, d.Fresh = last.Close, last.Volume, chart.Freshness
		// In the instrument's own steps (a share's cents, a pair's pips), which the sources' floats don't keep.
		n := decimalsOf(sym.ID, last.Close, c)
		d.Price = roundTo(last.Close, n)
		if len(c) > 1 && c[len(c)-2].Close != 0 {
			prev := c[len(c)-2].Close
			// A change across a step's edge (a share from under a dollar to over) is in the finer of the two.
			n = max(n, decimalsOf(sym.ID, prev, c))
			d.Change, d.ChangePct = roundTo(last.Close-prev, n), roundTo((last.Close-prev)/prev*100, 2)
		}
		// The average of the last 30 daily bars, the forming one among them, as tradingview.com's "Avg. volume
		// (30D)" is: it rises with the day's volume (AAPL on 16 Dec 2026, 42.96 M at 15:14 UTC and 43.07 M at
		// 15:36, where the 30 days before average 44.87 M).
		var sum float64
		for _, b := range c[max(0, len(c)-30):] {
			sum += b.Volume
		}
		d.AvgVolume30 = math.Round(sum / float64(min(30, len(c))))
	}
	switch {
	case providers.KindOf(sym.ID) == "crypto":
		coinDetails(ctx, sym, &d)
	case class == providers.USStock:
		stockDetails(ctx, sym, &d)
	case class == providers.INStock && d.Missing == nil:
		d.Missing = lacking("Key stats for Indian stocks", "No free official source has fundamentals for Indian stocks yet.", "")
	}
	d.Stats = statAmounts(d.Stats)
	return d, nil
}

// statAmounts is stats with each amount (amountStats) of a million or more that a source wrote as a bare number ("915458629452",
// "4,745,048,066,640") written as tradingview.com writes an amount: two decimals and its letter, "915.46 B"
// (measurements 49.4 and 49.7). A copy: the stats may be a cache's.
func statAmounts(stats []market.Stat) []market.Stat {
	if len(stats) == 0 {
		return stats
	}
	out := slices.Clone(stats)
	for i, st := range out {
		if !slices.Contains(amountStats, st.Name) || math.Abs(st.Num) < 1e6 || st.Value == "" {
			continue
		}
		if n := num(st.Value); n != nil && float64(*n) == st.Num {
			out[i].Value = amount(st.Num)
		}
	}
	return out
}

// amountStats are the key stats that are amounts: a market cap, a coin's value, volume and supplies.
var amountStats = []string{"Market cap", "Fully diluted value", "24h volume", "Circulating supply", "Total supply", "Max supply", "Average volume"}

// amount is a large number in two decimals with K, M, B or T after a narrow space, as tradingview.com writes
// a market cap or a volume: "915.46\u202fB". A number that rounds to a thousand of its unit is in the next one.
func amount(v float64) string {
	a := math.Abs(v)
	units := [...]float64{1, 1e3, 1e6, 1e9, 1e12}
	i := 0
	for i < len(units)-1 && a >= units[i+1] {
		i++
	}
	if i < len(units)-1 && math.Round(a/units[i]*100)/100 >= 1000 {
		i++
	}
	s := strconv.FormatFloat(a/units[i], 'f', 2, 64)
	if i > 0 {
		s += "\u202f" + [...]string{"", "K", "M", "B", "T"}[i]
	}
	if v < 0 {
		s = "\u2212" + s
	}
	return s
}

// decimalsOf is how many decimals a price of symbol has: its market's rule at that price, else what its bars show.
func decimalsOf(symbol string, price float64, bars []series.Candle) int {
	if n, ok := series.MarketDecimals(symbol, price); ok {
		return n
	}
	if n, ok := series.Decimals(symbol, bars); ok {
		return n
	}
	return 8
}

// roundTo is v to n decimals.
func roundTo(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}

// priceMissing says why a symbol has no price: its chart's sources rest, and until when, or what they said.
func priceMissing(sym providers.Symbol, class providers.AssetClass, err error) *market.Missing {
	var s served[struct{}]
	for _, id := range chainOf(class, providers.Bars, true) {
		if r, ok := providers.RestOf(id); ok {
			s.rests = append(s.rests, r)
		}
	}
	if len(s.rests) == 0 {
		s.failed = []string{providers.RedactText(err.Error())}
	}
	return s.missing("The price of "+sym.ID, "", "")
}

// typeOf is the kind of instrument s is, as the details show it.
func typeOf(s providers.Symbol, class providers.AssetClass) string {
	if providers.KindOf(s.ID) == "crypto" {
		return "crypto"
	}
	if series.IsIndiaIndex(s.ID) { // in the class of India's stocks, whose sources serve it
		return "index"
	}
	switch class {
	case providers.USStock, providers.INStock:
		return "stock"
	case providers.USIndex:
		return "index"
	case providers.Forex:
		return "forex"
	case providers.CMEFutures:
		return "futures"
	case providers.Economic:
		return "economic"
	}
	return ""
}

// currencyOf is the currency s is priced in, "" when that isn't plain from its id.
func currencyOf(s providers.Symbol, class providers.AssetClass) string {
	switch {
	case providers.KindOf(s.ID) == "crypto":
		t := strings.TrimSuffix(s.Ticker, ".P")
		if base := CoinOf(t); base != "" {
			return strings.Trim(strings.TrimPrefix(strings.ToUpper(t), base), "-/")
		}
	case class == providers.USStock, class == providers.CMEFutures:
		return "USD"
	case class == providers.INStock:
		return "INR"
	case class == providers.Forex && len(s.Ticker) == 6:
		return s.Ticker[3:]
	}
	return ""
}

// profile is a company's name, listing and key stats, as one source has them.
type profile struct {
	Name, Exchange, Sector, Industry, Type string
	Stats                                  []market.Stat
}

// stockDetails fills d with a US company's profile from the fundamentals chain.
func stockDetails(ctx context.Context, sym providers.Symbol, d *market.Details) {
	t := sym.Ticker
	got := ask(ctx, chainOf(providers.USStock, providers.Fundamentals, true), map[string]func(context.Context) (profile, error){
		"finnhub": func(ctx context.Context) (profile, error) {
			return refCached(ctx, "finnhub", "profile:"+t, fundamentalsAge, func(ctx context.Context) (profile, error) {
				p, err := providers.FinnhubProfile(ctx, t)
				if err != nil {
					return profile{}, err
				}
				stats, err := providers.FinnhubBasics(ctx, t)
				if err != nil {
					return profile{}, err
				}
				return profile{Name: p.Name, Exchange: exchangeName(p.Exchange), Industry: p.Industry, Type: "stock", Stats: stats}, nil
			})
		},
		"nasdaq": func(ctx context.Context) (profile, error) {
			return refCached(ctx, "nasdaq", "profile:"+t, fundamentalsAge, func(ctx context.Context) (profile, error) { return nasdaqProfile(ctx, t) })
		},
	}, func(p profile) bool { return p.Name == "" && len(p.Stats) == 0 })
	p := got.value
	if got.by == "" {
		if d.Missing == nil {
			d.Missing = got.missing("Key stats for "+t, "No source has key stats for "+t+".", "finnhub")
		}
		return
	}
	d.Name, d.Exchange, d.Sector, d.Industry, d.Stats = p.Name, p.Exchange, p.Sector, p.Industry, p.Stats
	if p.Type != "" {
		d.Type = p.Type
	}
}

// exchangeName is a listing's exchange as TradingView names it: "NASDAQ-GS" and Finnhub's "NASDAQ NMS - GLOBAL
// MARKET" are NASDAQ, "NEW YORK STOCK EXCHANGE, INC." is NYSE.
func exchangeName(s string) string {
	u := strings.ToUpper(s)
	switch {
	case strings.Contains(u, "NASDAQ"):
		return "NASDAQ"
	case strings.Contains(u, "ARCA"):
		return "NYSE Arca"
	case strings.Contains(u, "AMERICAN"):
		return "AMEX"
	case strings.Contains(u, "NEW YORK"), strings.HasPrefix(u, "NYSE"):
		return "NYSE"
	case strings.Contains(u, "CBOE"):
		return "CBOE"
	}
	before, _, _ := strings.Cut(s, "-")
	return strings.TrimSpace(before)
}

// nasdaqStats are the figures of Nasdaq's summary that the details show, under TradingView's names.
var nasdaqStats = []struct{ key, name, unit string }{
	{"MarketCap", "Market cap", "USD"},
	{"PERatio", "P/E", ""},
	{"ForwardPE1Yr", "Forward P/E", ""},
	{"EarningsPerShare", "EPS (TTM)", "USD"},
	{"AnnualizedDividend", "Annualized dividend", "USD"},
	{"Yield", "Dividend yield", "%"},
	{"ExDividendDate", "Ex-dividend date", ""},
	{"DividendPaymentDate", "Dividend pay date", ""},
	{"FiftTwoWeekHighLow", "52-week range", "USD"},
	{"Beta", "Beta", ""},
	{"AverageVolume", "Average volume", ""},
	{"OneYrTarget", "1-year target", "USD"},
	{"PreviousClose", "Previous close", "USD"},
}

// nameSuffixes are what Nasdaq adds to a company's name that TradingView doesn't show.
var nameSuffixes = []string{" Common Stock", " Class A", " Class B", " Class C", " Ordinary Shares", " American Depositary", " Common Shares"}

// nasdaqProfile is ticker's name, listing and key stats from Nasdaq's summary and info.
func nasdaqProfile(ctx context.Context, ticker string) (profile, error) {
	var sum struct {
		Data struct {
			SummaryData map[string]struct {
				Label string
				Value json.RawMessage
			}
		}
	}
	if err := nasdaqGet(ctx, "/api/quote/"+ticker+"/summary?assetclass=stocks", &sum); err != nil {
		return profile{}, err
	}
	text := func(raw json.RawMessage) string {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			s = strings.Trim(string(raw), `"`)
		}
		if s = strings.TrimSpace(s); s == "N/A" || s == "--" || s == "null" {
			return ""
		}
		return s
	}
	sd := sum.Data.SummaryData
	p := profile{Exchange: exchangeName(text(sd["Exchange"].Value)), Sector: text(sd["Sector"].Value), Industry: text(sd["Industry"].Value), Type: "stock"}
	for _, s := range nasdaqStats {
		v := text(sd[s.key].Value)
		if v == "" {
			continue
		}
		st := market.Stat{Name: s.name, Value: v, Unit: s.unit}
		if n := num(v); n != nil {
			st.Num = float64(*n)
		}
		p.Stats = append(p.Stats, st)
	}
	var info struct {
		Data struct{ CompanyName, AssetClass, StockType string }
	}
	if nasdaqGet(ctx, "/api/quote/"+ticker+"/info?assetclass=stocks", &info) == nil {
		name := info.Data.CompanyName
		for _, s := range nameSuffixes {
			if i := strings.Index(name, s); i > 0 {
				name = name[:i]
			}
		}
		p.Name = strings.TrimSpace(name)
		if strings.EqualFold(info.Data.AssetClass, "etf") {
			p.Type = "fund"
		}
	}
	if p.Name == "" && len(p.Stats) == 0 {
		return profile{}, statusError(404, "Nasdaq has no summary for "+ticker)
	}
	return p, nil
}

// nasdaqGet asks Nasdaq's API for path as its website does, and decodes the answer into out.
func nasdaqGet(ctx context.Context, path string, out any) error {
	ctx = providers.WithSource(ctx, "nasdaq")
	b, err := httpx.Get(ctx, NasdaqAPI+path, providers.NQ)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// coinRow is a coin as CoinGecko's markets list has it.
type coinRow struct {
	Name        string   `json:"name"`
	Price       float64  `json:"current_price"`
	MarketCap   float64  `json:"market_cap"`
	Rank        int      `json:"market_cap_rank"`
	Diluted     float64  `json:"fully_diluted_valuation"`
	Volume      float64  `json:"total_volume"`
	Change24h   float64  `json:"price_change_percentage_24h"`
	Circulating float64  `json:"circulating_supply"`
	Total       float64  `json:"total_supply"`
	MaxSupply   *float64 `json:"max_supply"`
	ATH         float64  `json:"ath"`
	ATHDate     string   `json:"ath_date"`
	ATHChange   float64  `json:"ath_change_percentage"`
}

// coinDetails fills d with a coin's market figures from CoinGecko, the largest coin of that symbol.
func coinDetails(ctx context.Context, sym providers.Symbol, d *market.Details) {
	coin := CoinOf(strings.TrimSuffix(sym.Ticker, ".P"))
	got := ask(ctx, chainOf(providers.Crypto, providers.Fundamentals, true), map[string]func(context.Context) (coinRow, error){
		"coingecko": func(ctx context.Context) (coinRow, error) {
			return refCached(ctx, "coingecko", "coin:"+coin, 10*time.Minute, func(ctx context.Context) (coinRow, error) {
				var rows []coinRow
				err := providers.CoinGecko(ctx, CoinGeckoAPI+"/api/v3/coins/markets?vs_currency=usd&symbols="+encodeURIComponent(strings.ToLower(coin)), &rows)
				if err != nil {
					return coinRow{}, err
				}
				slices.SortStableFunc(rows, func(a, b coinRow) int { return -cmpFloat(a.MarketCap, b.MarketCap) })
				if len(rows) == 0 {
					return coinRow{}, statusError(404, "CoinGecko has no figures for "+coin)
				}
				return rows[0], nil
			})
		},
	}, nil)
	if got.by == "" {
		if d.Missing == nil {
			d.Missing = got.missing("Figures for "+coin, "No source has figures for "+coin+".", "")
		}
		return
	}
	c := got.value
	if d.Price > 0 && c.Price > 0 && math.Abs(c.Price/d.Price-1) > 0.1 {
		if d.Missing == nil {
			d.Missing = &market.Missing{What: "Figures for " + coin, Why: "CoinGecko's largest " + coin + " (" + c.Name +
				") is priced far from this chart, so it is another coin with the same ticker."}
		}
		return
	}
	d.Name, d.Attribution = c.Name, "Data from CoinGecko"
	if d.Price == 0 && c.Price != 0 {
		d.Price, d.ChangePct, d.Fresh = c.Price, c.Change24h, providers.FreshnessOf("coingecko", providers.Crypto, providers.Fundamentals)
	}
	add := func(name string, v float64, unit string, shown string) {
		if v == 0 || math.IsNaN(v) {
			return
		}
		if shown == "" {
			shown = strconv.FormatFloat(v, 'f', -1, 64)
		}
		d.Stats = append(d.Stats, market.Stat{Name: name, Value: shown, Num: v, Unit: unit})
	}
	add("Market cap", c.MarketCap, "USD", "")
	add("Market cap rank", float64(c.Rank), "", "#"+strconv.Itoa(c.Rank))
	add("Fully diluted value", c.Diluted, "USD", "")
	add("24h volume", c.Volume, "USD", "")
	add("Circulating supply", c.Circulating, "", "")
	add("Total supply", c.Total, "", "")
	if c.MaxSupply != nil {
		add("Max supply", *c.MaxSupply, "", "")
	} else {
		d.Stats = append(d.Stats, market.Stat{Name: "Max supply", Value: "No cap"})
	}
	if c.ATH != 0 {
		shown := strconv.FormatFloat(c.ATH, 'f', -1, 64)
		if len(c.ATHDate) >= 10 {
			shown += " (" + c.ATHDate[:10] + ")"
		}
		add("All-time high", c.ATH, "USD", shown)
		// A percent as the pane's others are written: two decimals and the sign, "−63.90%".
		pct := strconv.FormatFloat(math.Abs(c.ATHChange), 'f', 2, 64) + "%"
		if c.ATHChange < 0 {
			pct = "\u2212" + pct
		}
		add("From all-time high", c.ATHChange, "%", pct)
	}
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

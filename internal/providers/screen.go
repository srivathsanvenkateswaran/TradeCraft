package providers

// The screener's markets (stage 4's PR 5): US stocks and ETFs from Nasdaq's screeners, else Massive's grouped
// daily bars, with Alpaca's snapshots over the prices when its key is set; India's Nifty 500 from Upstox's
// quotes, else Angel One's, else the Nifty 100 from Yahoo; crypto pairs from Binance's 24-hour tickers, else
// Kraken's. A market's universe is fetched once a minute and filtered, sorted and paged in memory. The
// technical columns come from the store's daily bars, never a request a row: a row without stored bars has
// them empty, and is queued for the filler. Today's /api/screener functions (screener.go) stay as they are.

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// DailyStore is where the screener reads symbols' stored daily bars, and asks for those it lacks.
type DailyStore interface {
	// Daily is symbol's stored daily bars, the oldest first; none when the store has none.
	Daily(symbol string) []series.Candle
	// Want queues symbol for the background filler; reason is "screener". ctx is the screen's request: only
	// the host's are worked for (ForHost).
	Want(ctx context.Context, symbol, reason string)
}

var dailyStore atomic.Pointer[DailyStore]

// SetDailyStore has the screener read s; nil leaves the technical columns out.
func SetDailyStore(s DailyStore) {
	if s == nil {
		dailyStore.Store(nil)
		return
	}
	dailyStore.Store(&s)
}

func storeOf() DailyStore {
	if s := dailyStore.Load(); s != nil {
		return *s
	}
	return nil
}

// screenNow is the clock Massive's trading days are counted by.
var screenNow = time.Now

// screenAge is how long a market's universe is kept.
const screenAge = time.Minute

// Every column the screener has, by id.
var screenColumns = func() map[string]market.Column {
	cols := map[string]market.Column{
		"close":       {ID: "close", Title: "Price", Kind: "price"},
		"change":      {ID: "change", Title: "Change %", Unit: "%", Kind: "percent"},
		"volume":      {ID: "volume", Title: "Volume", Kind: "number"},
		"market_cap":  {ID: "market_cap", Title: "Market cap", Unit: "USD", Kind: "money"},
		"sector":      {ID: "sector", Title: "Sector", Kind: "text"},
		"industry":    {ID: "industry", Title: "Industry", Kind: "text"},
		"rsi":         {ID: "rsi", Title: "RSI (14)", Kind: "number"},
		"macd":        {ID: "macd", Title: "MACD level (12, 26)", Kind: "number"},
		"macd_signal": {ID: "macd_signal", Title: "MACD signal (12, 26)", Kind: "number"},
		"rating":      {ID: "rating", Title: "Technical rating", Kind: "rating", Note: ratingLeavesOut},
	}
	for _, kind := range []string{"sma", "ema"} {
		name := map[string]string{"sma": "Simple Moving Average", "ema": "Exponential Moving Average"}[kind]
		for _, n := range []string{"20", "50", "200"} {
			cols[kind+n] = market.Column{ID: kind + n, Title: name + " (" + n + ")", Kind: "price"}
			cols[kind+n+"_dist"] = market.Column{ID: kind + n + "_dist", Title: "Price to " + strings.ToUpper(kind) + " " + n, Unit: "%", Kind: "percent"}
		}
	}
	return cols
}()

// technicalColumns are the columns Technicals fills, in the order the screener shows them.
var technicalColumns = []string{"rating", "rsi", "macd", "macd_signal", "sma20", "sma20_dist", "sma50", "sma50_dist", "sma200", "sma200_dist",
	"ema20", "ema20_dist", "ema50", "ema50_dist", "ema200", "ema200_dist"}

// universe is a market's rows as one source served them.
type universe struct {
	rows    []market.ScreenRow
	columns []string // what the source fills
	fresh   series.Freshness
	missing *market.Missing
}

// chainAnswer is what a chain of the screener answered.
type chainAnswer[T any] struct {
	value  T
	by     string
	rests  []Rest
	failed []string
}

// firstAnswer asks chain's providers that have a function in tries, in order, past those that rest or fail.
func firstAnswer[T any](ctx context.Context, chain []Provider, tries map[string]func(ctx context.Context) (T, error)) chainAnswer[T] {
	var out chainAnswer[T]
	for _, p := range chain {
		fn := tries[p.ID()]
		if fn == nil {
			continue
		}
		if r, ok := RestOf(p.ID()); ok {
			out.rests = append(out.rests, r)
			continue
		}
		v, err := fn(ctx)
		if err == nil {
			out.value, out.by = v, p.ID()
			return out
		}
		if r, ok := RestOf(p.ID()); ok {
			out.rests = append(out.rests, r)
		} else {
			out.failed = append(out.failed, declared(p).Name+": "+RedactText(err.Error()))
		}
	}
	return out
}

// missing is what a chain that came to nothing says.
func (a chainAnswer[T]) missing(what, why string) *market.Missing {
	m := &market.Missing{What: what, Why: why}
	switch {
	case len(a.rests) > 0:
		r := a.rests[0]
		m.Why = fmt.Sprintf("%s is resting until %s: %s.", NameOf(r.Source), r.Until.UTC().Format("15:04 UTC"), strings.TrimSuffix(r.Why, "."))
		m.Until = r.Until
	case len(a.failed) > 0:
		m.Why = "No source answered. " + strings.Join(a.failed, "; ")
	}
	return m
}

// clearScreens forgets the universes, so that the next Screen asks again.
func clearScreens() {
	httpx.Shared.ForgetPrefix("screen:")
}

// universeOf is a market's universe, kept a minute.
func universeOf(ctx context.Context, mkt string) (universe, error) {
	switch mkt {
	case "us", "us-etf", "india", "crypto-pairs":
	default:
		return universe{}, statusError(400, "There is no market "+strconv.Quote(mkt)+": us, us-etf, india and crypto-pairs are.")
	}
	return cached("screen:universe:"+mkt, screenAge, func() (universe, error) {
		switch mkt {
		case "us", "us-etf":
			return usUniverse(ctx, mkt), nil
		case "india":
			return indiaUniverse(ctx), nil
		}
		return cryptoUniverse(ctx), nil
	})
}

func row(symbol, name string) market.ScreenRow {
	return market.ScreenRow{Symbol: symbol, Name: name, Values: map[string]float64{}, Texts: map[string]string{}}
}

// set puts v in r's column id when it is a number.
func set(r market.ScreenRow, id string, v float64) {
	if !math.IsNaN(v) && !math.IsInf(v, 0) {
		r.Values[id] = v
	}
}

func setText(r market.ScreenRow, id, v string) {
	if v != "" {
		r.Texts[id] = v
	}
}

// ---------- US ----------

func usUniverse(ctx context.Context, mkt string) universe {
	kind := "stocks"
	if mkt == "us-etf" {
		kind = "etf"
	}
	got := firstAnswer(ctx, ChainFor(USStock, Screener, false), map[string]func(context.Context) (universe, error){
		"nasdaq": func(ctx context.Context) (universe, error) {
			rows, err := nasdaqScreener(ctx, kind)
			if err != nil {
				return universe{}, err
			}
			u := universe{columns: []string{"close", "change", "volume", "market_cap", "sector", "industry"}}
			for _, r := range rows {
				x := row(r.Symbol, r.Name)
				set(x, "close", r.Price)
				set(x, "change", r.ChangePct)
				set(x, "volume", r.Volume)
				if r.MarketCap > 0 {
					set(x, "market_cap", r.MarketCap)
				}
				setText(x, "sector", r.Sector)
				setText(x, "industry", r.Industry)
				u.rows = append(u.rows, x)
			}
			return u, nil
		},
		"massive": func(ctx context.Context) (universe, error) {
			if kind == "etf" {
				return universe{}, statusError(404, "Massive's daily figures don't say which listings are funds")
			}
			return massiveUniverse(ctx)
		},
	})
	if got.by == "" {
		return universe{missing: got.missing("US stocks", "No source has a US screener.")}
	}
	u := got.value
	u.fresh = FreshnessOf(got.by, USStock, Screener)
	alpacaOverlay(ctx, &u)
	return u
}

// tradingDays is the last n days New York's exchanges traded before t's day there, the latest first.
func tradingDays(t time.Time, n int) []string {
	ex := sessions.For("US:AAPL")
	ny, _ := time.LoadLocation("America/New_York")
	d := t.In(ny)
	d = time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, ny)
	var out []string
	for len(out) < n {
		d = d.AddDate(0, 0, -1)
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		if _, holiday := ex.Holiday(d); holiday {
			continue
		}
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

// massiveGrouped is every US stock's daily bar on date, by ticker.
func massiveGrouped(ctx context.Context, k *polygonKey, date string) (map[string][2]float64, error) {
	return cached("massive:grouped:"+date, 6*time.Hour, func() (map[string][2]float64, error) {
		var j struct {
			Results []struct {
				T    string  `json:"T"`
				C, V float64 // close, volume
			} `json:"results"`
		}
		err := getFeed(ctx, "Polygon", polygonURL+"/v2/aggs/grouped/locale/us/market/stocks/"+date+"?adjusted=true",
			map[string]string{"Authorization": "Bearer " + k.APIKey}, &j)
		if err != nil {
			return nil, err
		}
		out := make(map[string][2]float64, len(j.Results))
		for _, r := range j.Results {
			out[r.T] = [2]float64{r.C, r.V}
		}
		return out, nil
	})
}

// massiveUniverse is every US listing's last close, change and volume from Massive's grouped daily bars of the
// last two trading days.
func massiveUniverse(ctx context.Context) (universe, error) {
	k := feedConfig().polygon
	if k == nil {
		return universe{}, statusError(401, "No Massive key is set")
	}
	days := tradingDays(screenNow(), 2)
	last, err := massiveGrouped(ctx, k, days[0])
	if err != nil {
		return universe{}, err
	}
	before, err := massiveGrouped(ctx, k, days[1])
	if err != nil {
		return universe{}, err
	}
	if len(last) == 0 {
		return universe{}, statusError(404, "Massive has no daily figures for "+days[0])
	}
	u := universe{columns: []string{"close", "change", "volume"}}
	tickers := make([]string, 0, len(last))
	for t := range last {
		tickers = append(tickers, t)
	}
	slices.Sort(tickers)
	for _, t := range tickers {
		if caretSlash.MatchString(t) {
			continue
		}
		cv := last[t]
		x := row("US:"+t, "")
		set(x, "close", cv[0])
		set(x, "volume", cv[1])
		if prev, ok := before[t]; ok && prev[0] != 0 {
			set(x, "change", (cv[0]/prev[0]-1)*100)
		}
		u.rows = append(u.rows, x)
	}
	return u, nil
}

// alpacaSnapshot is a stock's latest trade and day as Alpaca's snapshot has them.
type alpacaSnapshot struct {
	LatestTrade struct {
		P float64
		T string
	} `json:"latestTrade"`
	DailyBar     struct{ C, V float64 }
	PrevDailyBar struct{ C float64 }
}

// alpacaOverlay puts Alpaca's snapshots over u's prices, 200 symbols a request, when its key is set and it
// doesn't rest: a price only from a trade of today in New York, and on IEX only in the regular session. On the free IEX feed that is all it takes, as
// IEX's volume is a few percent of the day's and its last close isn't the official one: the volume stays the
// universe's, and the change is from the universe's previous close. On SIP the day's volume and previous close
// are the consolidated ones. The universe's freshness is Alpaca's when every price is, else the worse of the two.
func alpacaOverlay(ctx context.Context, u *universe) {
	k := feedConfig().alpaca
	if k == nil || len(u.rows) == 0 {
		return
	}
	if _, resting := RestOf("alpaca"); resting {
		return
	}
	feed := strings.ToLower(cmp.Or(k.Feed, "iex"))
	// Outside the regular session an IEX trade is the pre- or post-market's, while the universe's row (Nasdaq's
	// last sale and change) is the regular session's: a price of one against a close of the other would span two
	// sessions. IEX's prices go over the rows while the regular session is open only.
	if feed == "iex" && sessions.For("US:AAPL").StatusAt(screenNow()).State != sessions.Open {
		return
	}
	ny, _ := time.LoadLocation("America/New_York")
	today := screenNow().In(ny).Format("2006-01-02")
	headers := map[string]string{"APCA-API-KEY-ID": k.KeyID, "APCA-API-SECRET-KEY": k.SecretKey}
	overlaid := 0
	for i := 0; i < len(u.rows); i += 200 {
		part := u.rows[i:min(i+200, len(u.rows))]
		tickers := make([]string, len(part))
		for j, r := range part {
			tickers[j] = strings.TrimPrefix(r.Symbol, "US:")
		}
		q := url.Values{"symbols": {strings.Join(tickers, ",")}, "feed": {feed}}
		var snaps map[string]alpacaSnapshot
		if err := getFeed(ctx, "Alpaca", alpacaURL+"/v2/stocks/snapshots?"+q.Encode(), headers, &snaps); err != nil {
			break
		}
		for _, r := range part {
			s, ok := snaps[strings.TrimPrefix(r.Symbol, "US:")]
			at, err := time.Parse(time.RFC3339Nano, s.LatestTrade.T)
			if !ok || s.LatestTrade.P == 0 || err != nil || at.In(ny).Format("2006-01-02") != today {
				continue
			}
			prev := 0.0
			if c, ok := r.Values["close"]; ok {
				if chg, ok := r.Values["change"]; ok && chg != -100 {
					prev = c / (1 + chg/100)
				}
			}
			if feed != "iex" {
				prev = s.PrevDailyBar.C
				if s.DailyBar.V > 0 {
					set(r, "volume", s.DailyBar.V)
				}
			}
			overlaid++
			set(r, "close", s.LatestTrade.P)
			if prev != 0 {
				set(r, "change", (s.LatestTrade.P/prev-1)*100)
			}
		}
	}
	if overlaid == 0 {
		return
	}
	f := FreshnessOf("alpaca", USStock, Bars)
	if overlaid < len(u.rows) {
		f = series.Worse(f, u.fresh)
	}
	u.fresh = f
}

// ---------- India ----------

// niftyStock is one of the Nifty 500.
type niftyStock struct{ symbol, isin, industry, name string }

var nifty500List = sync.OnceValue(func() []niftyStock {
	var out []niftyStock
	for _, line := range strings.Split(nifty500, "\n") {
		f := strings.Split(line, "|")
		if len(f) == 4 {
			out = append(out, niftyStock{f[0], f[1], f[2], f[3]})
		}
	}
	return out
})

func indiaUniverse(ctx context.Context) universe {
	columns := []string{"close", "change", "volume", "sector"}
	fill := func(x market.ScreenRow, q Quote) {
		set(x, "close", q.Price)
		set(x, "change", q.ChangePct)
		set(x, "volume", q.Volume)
	}
	got := firstAnswer(ctx, ChainFor(INStock, Screener, true), map[string]func(context.Context) (universe, error){
		"upstox": func(ctx context.Context) (universe, error) {
			list := nifty500List()
			keys := make([]string, len(list))
			for i, s := range list {
				keys[i] = "NSE_EQ|" + s.isin
			}
			quotes, err := upstoxQuotes(ctx, keys)
			if err != nil {
				return universe{}, err
			}
			u := universe{columns: columns}
			for i, s := range list {
				if q, ok := quotes[keys[i]]; ok && q.Price != 0 {
					x := row("NSE:"+s.symbol, s.name)
					fill(x, q)
					setText(x, "sector", s.industry)
					u.rows = append(u.rows, x)
				}
			}
			if len(u.rows) == 0 {
				return universe{}, statusError(502, "Upstox sent no prices for the Nifty 500")
			}
			u.missing = unpriced(len(list)-len(u.rows), "Upstox")
			return u, nil
		},
		"angelone": func(ctx context.Context) (universe, error) {
			list := nifty500List()
			syms := make([]*Symbol, len(list))
			for i, s := range list {
				syms[i] = &Symbol{ID: "NSE:" + s.symbol, Exchange: "NSE", Ticker: s.symbol}
			}
			out := map[string]Quote{}
			indiaBatch("angelone", angelQuotes)(ctx, syms, out)
			u := universe{columns: columns}
			for _, s := range list {
				if q, ok := out["NSE:"+s.symbol]; ok && q.Price != 0 {
					x := row("NSE:"+s.symbol, s.name)
					fill(x, q)
					setText(x, "sector", s.industry)
					u.rows = append(u.rows, x)
				}
			}
			if len(u.rows) == 0 {
				return universe{}, statusError(502, "Angel One sent no prices for the Nifty 500")
			}
			u.missing = unpriced(len(list)-len(u.rows), "Angel One")
			return u, nil
		},
		"yahoo": func(ctx context.Context) (universe, error) {
			rows, err := IndiaScreener(ctx)
			if err != nil {
				return universe{}, err
			}
			u := universe{columns: columns, missing: &market.Missing{What: "The Nifty 500",
				Why: "Without an Upstox key the India screener is the Nifty 100, priced from Yahoo.", Provider: "upstox"}}
			for _, r := range rows {
				x := row(r.Symbol, r.Name)
				fill(x, Quote{Price: float64(r.Price), ChangePct: float64(r.ChangePct), Volume: float64(r.Volume)})
				setText(x, "sector", r.Sector)
				u.rows = append(u.rows, x)
			}
			return u, nil
		},
	})
	if got.by == "" {
		return universe{missing: got.missing("Indian stocks", "No source has an India screener.")}
	}
	u := got.value
	u.fresh = FreshnessOf(got.by, INStock, Screener)
	return u
}

// unpriced is what n stocks of the Nifty 500 that source didn't price say, nil for none.
func unpriced(n int, source string) *market.Missing {
	if n <= 0 {
		return nil
	}
	return &market.Missing{What: fmt.Sprintf("%d of the Nifty 500", n), Why: source + " sent no price for them. The list is NSE's of " +
		nifty500Date + ": a stock whose ISIN changed since isn't found until the list is brought up to date."}
}

// ---------- crypto ----------

func cryptoUniverse(ctx context.Context) universe {
	got := firstAnswer(ctx, ChainFor(Crypto, Screener, true), map[string]func(context.Context) ([]CryptoRow, error){
		"binance": binanceScreener,
		"kraken":  krakenScreener,
	})
	if got.by == "" {
		return universe{missing: got.missing("Crypto pairs", "No exchange's tickers answered.")}
	}
	u := universe{columns: []string{"close", "change", "volume"}, fresh: FreshnessOf(got.by, Crypto, Screener)}
	for _, r := range got.value {
		x := row(r.Symbol, r.Name)
		set(x, "close", float64(r.Price))
		set(x, "change", float64(r.ChangePct))
		set(x, "volume", float64(r.Volume))
		u.rows = append(u.rows, x)
	}
	return u
}

// ---------- technicals ----------

// technicalsAge is how long a symbol's technical columns are kept: the daily bars under them change once a day.
const technicalsAge = 10 * time.Minute

var technicals = struct {
	sync.Mutex
	by map[string]technicalsAt
}{by: map[string]technicalsAt{}}

type technicalsAt struct {
	values map[string]float64 // nil: the store had no bars
	at     time.Time
}

func clearTechnicals() {
	technicals.Lock()
	technicals.by = map[string]technicalsAt{}
	technicals.Unlock()
}

// technicalsOf is symbol's technical columns from s's daily bars, kept a while; nil when s has none, and then
// symbol is queued for the filler.
func technicalsOf(ctx context.Context, s DailyStore, symbol string) map[string]float64 {
	technicals.Lock()
	t, ok := technicals.by[symbol]
	technicals.Unlock()
	if ok && time.Since(t.at) < technicalsAge {
		return t.values
	}
	var values map[string]float64
	if bars := s.Daily(symbol); len(bars) >= 2 {
		values = Technicals(bars)
	} else {
		s.Want(ctx, symbol, "screener")
	}
	technicals.Lock()
	technicals.by[symbol] = technicalsAt{values, time.Now()}
	technicals.Unlock()
	return values
}

// ---------- the screen ----------

// Screen is a page of a market's screener: its rows filtered, sorted and paged, with the columns its sources
// fill.
func Screen(ctx context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	// The universe is shared with other callers and isn't stopped with this one; the rows' custom conditions are.
	ctx = orPriority(ctx, PriorityScreener)
	customs := 0
	for _, f := range q.Filters {
		if len(f.Rules) > 0 {
			customs++
		}
	}
	if customs > maxCustomFilters {
		return market.ScreenPage{}, statusError(400, fmt.Sprintf("A screen can have up to %d custom conditions, and this one has %d", maxCustomFilters, customs))
	}
	u, err := universeOf(detach(ctx), q.Market)
	if err != nil {
		return market.ScreenPage{}, err
	}
	store := storeOf()
	available := slices.Clone(u.columns)
	if store != nil {
		available = append(available, technicalColumns...)
	}
	visible := available
	if len(q.Columns) > 0 {
		visible = nil
		for _, c := range q.Columns {
			if slices.Contains(available, c) && !slices.Contains(visible, c) {
				visible = append(visible, c)
			}
		}
	}
	isTechnical := func(id string) bool { return slices.Contains(technicalColumns, id) }
	needTech := store != nil && (slices.ContainsFunc(visible, isTechnical) || isTechnical(q.Sort) ||
		slices.ContainsFunc(q.Filters, func(f market.ScreenFilter) bool { return isTechnical(f.Column) }))

	// Rows of our own, so that the kept universe isn't changed.
	rows := make([]market.ScreenRow, len(u.rows))
	lacking := 0
	for i, r := range u.rows {
		rows[i] = r
		if needTech {
			tech := technicalsOf(ctx, store, r.Symbol)
			if tech == nil {
				lacking++
				continue
			}
			values := make(map[string]float64, len(r.Values)+len(tech))
			for k, v := range r.Values {
				values[k] = v
			}
			for k, v := range tech {
				values[k] = v
			}
			rows[i].Values = values
		}
	}

	page := market.ScreenPage{Columns: []market.Column{}, Rows: []market.ScreenRow{}, Fresh: u.fresh, Missing: u.missing}
	for _, f := range q.Filters {
		keep, err := filterOf(ctx, f, available, store)
		if err != nil {
			return market.ScreenPage{}, err
		}
		kept := rows[:0]
		for _, r := range rows {
			if err := ctx.Err(); err != nil {
				return market.ScreenPage{}, err
			}
			if keep(r) {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	sortRows(rows, q.Sort, q.Desc, available)
	page.Total = len(rows)
	limit := q.Limit
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, 1000)
	from := min(max(q.Offset, 0), len(rows))
	for _, r := range rows[from:min(from+limit, len(rows))] {
		out := market.ScreenRow{Symbol: r.Symbol, Name: r.Name}
		for _, c := range visible {
			if v, ok := r.Values[c]; ok {
				if out.Values == nil {
					out.Values = map[string]float64{}
				}
				out.Values[c] = v
			}
			if v, ok := r.Texts[c]; ok {
				if out.Texts == nil {
					out.Texts = map[string]string{}
				}
				out.Texts[c] = v
			}
		}
		page.Rows = append(page.Rows, out)
	}
	for _, c := range visible {
		page.Columns = append(page.Columns, screenColumns[c])
	}
	if page.Missing == nil && lacking > 0 {
		page.Missing = &market.Missing{What: fmt.Sprintf("Technical columns of %d symbols", lacking),
			Why: "Their daily bars aren't stored yet; they are being fetched in the background."}
	}
	if page.Missing == nil && store == nil && (slices.ContainsFunc(q.Columns, isTechnical) || isTechnical(q.Sort)) {
		page.Missing = &market.Missing{What: "Technical columns", Why: "They come from stored daily bars, and this program keeps none yet."}
	}
	return page, nil
}

// filterOf is what a filter keeps.
func filterOf(ctx context.Context, f market.ScreenFilter, available []string, store DailyStore) (func(market.ScreenRow) bool, error) {
	if len(f.Rules) > 0 {
		return customCondition(ctx, f.Rules, store)
	}
	if !slices.Contains(available, f.Column) {
		return nil, statusError(400, "This market has no column "+strconv.Quote(f.Column))
	}
	if screenColumns[f.Column].Kind == "text" {
		if f.Op != "is" && f.Op != "=" && f.Op != "!=" {
			return nil, statusError(400, "A text column is filtered by is, = or !=")
		}
		return func(r market.ScreenRow) bool {
			same := strings.EqualFold(r.Texts[f.Column], f.Text)
			return same == (f.Op != "!=")
		}, nil
	}
	var test func(v float64) bool
	switch f.Op {
	case ">":
		test = func(v float64) bool { return v > f.Value }
	case ">=":
		test = func(v float64) bool { return v >= f.Value }
	case "<":
		test = func(v float64) bool { return v < f.Value }
	case "<=":
		test = func(v float64) bool { return v <= f.Value }
	case "=":
		test = func(v float64) bool { return v == f.Value }
	case "!=":
		test = func(v float64) bool { return v != f.Value }
	case "between":
		test = func(v float64) bool { return v >= min(f.Value, f.Value2) && v <= max(f.Value, f.Value2) }
	default:
		return nil, statusError(400, "There is no filter "+strconv.Quote(f.Op)+": >, >=, <, <=, =, != and between are.")
	}
	return func(r market.ScreenRow) bool {
		v, ok := r.Values[f.Column]
		return ok && test(v)
	}, nil
}

// A screen has at most maxCustomFilters custom conditions, each with /api/scan's limits: maxScanIndicators
// indicators and maxScanRules conditions.
const (
	maxCustomFilters  = 3
	maxScanIndicators = 50
	maxScanRules      = 200
)

// customCondition is our "Custom condition" pill: the rule builder's { indicators, rules }, as /api/scan takes
// them, true at a symbol's last stored daily bar.
func customCondition(ctx context.Context, raw json.RawMessage, store DailyStore) (func(market.ScreenRow) bool, error) {
	body, err := backtest.Decode(raw)
	if err != nil {
		return nil, statusError(400, "The custom condition isn't JSON")
	}
	rules, ok := backtest.Prop(body, "rules").([]any)
	if !ok || len(rules) == 0 {
		return nil, statusError(400, "The custom condition needs { indicators, rules: [...] }")
	}
	var indicators any
	if v := backtest.Prop(body, "indicators"); backtest.Truthy(v) {
		indicators = v
	}
	n := 0
	switch x := indicators.(type) {
	case *backtest.Object:
		n = x.Len()
	case []any:
		n = len(x)
	}
	if n > maxScanIndicators {
		return nil, statusError(400, fmt.Sprintf("A custom condition can have up to %d indicators, and this one has %d", maxScanIndicators, n))
	}
	if len(rules) > maxScanRules {
		return nil, statusError(400, fmt.Sprintf("A custom condition can have up to %d conditions, and this one has %d", maxScanRules, len(rules)))
	}
	// A rule that can't be read is the request's fault, whatever bars it would run on.
	trial := backtest.ConditionFn(nil, indicators, backtest.On("", "1D"))
	for _, rule := range rules {
		if _, err := trial(rule); err != nil {
			return nil, statusError(400, "The custom condition can't be read: "+err.Error())
		}
	}
	return func(r market.ScreenRow) bool {
		if store == nil {
			return false
		}
		bars := store.Daily(r.Symbol)
		if len(bars) == 0 {
			store.Want(ctx, r.Symbol, "screener")
			return false
		}
		build := backtest.ConditionFn(bars, indicators, backtest.On(r.Symbol, "1D"))
		for _, rule := range rules {
			test, err := build(rule)
			if err != nil {
				return false
			}
			if ok, err := test(len(bars) - 1); err != nil || !ok {
				return false
			}
		}
		return true
	}, nil
}

// sortRows sorts rows by column, the largest first with desc; rows without a value go last. With no column,
// the largest market cap first, else the largest volume.
func sortRows(rows []market.ScreenRow, column string, desc bool, available []string) {
	if column == "" {
		desc = true
		column = "volume"
		if slices.Contains(available, "market_cap") {
			column = "market_cap"
		}
	}
	text := screenColumns[column].Kind == "text"
	slices.SortStableFunc(rows, func(a, b market.ScreenRow) int {
		var c int
		if text {
			x, okA := a.Texts[column]
			y, okB := b.Texts[column]
			if okA != okB {
				return map[bool]int{true: -1, false: 1}[okA]
			}
			c = strings.Compare(x, y)
		} else {
			x, okA := a.Values[column]
			y, okB := b.Values[column]
			if okA != okB {
				return map[bool]int{true: -1, false: 1}[okA]
			}
			c = cmp.Compare(x, y)
		}
		if desc {
			c = -c
		}
		return c
	})
}

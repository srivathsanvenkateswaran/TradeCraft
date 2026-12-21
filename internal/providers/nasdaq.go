package providers

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // New York's rules inside the binary: Windows has no zone database

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// ---------- Nasdaq (US stocks, ETFs, NDX/COMP) ----------

var nqClass sync.Map // ticker -> asset class that answered last time

// nasdaqQuery tries the ticker's asset classes in turn and returns the reply's "data".
func nasdaqQuery(ctx context.Context, ticker string, pathFn func(cls string) string) (json.RawMessage, error) {
	var classes []string
	if c, ok := nqClass.Load(ticker); ok {
		classes = append(classes, c.(string))
	}
	for _, c := range []string{"stocks", "etf", "index"} {
		if len(classes) == 0 || classes[0] != c {
			classes = append(classes, c)
		}
	}
	var lastErr error
	for _, cls := range classes {
		var j struct {
			Data   json.RawMessage `json:"data"`
			Status struct {
				BCodeMessage []struct {
					ErrorMessage string `json:"errorMessage"`
				} `json:"bCodeMessage"`
			} `json:"status"`
		}
		if err := getJSON(ctx, pathFn(cls), NQ, &j); err != nil {
			lastErr = err
			continue
		}
		if truthy(j.Data) {
			nqClass.Store(ticker, cls)
			mark("nasdaq", true, nil)
			return j.Data, nil
		}
		msg := ""
		if len(j.Status.BCodeMessage) > 0 {
			msg = j.Status.BCodeMessage[0].ErrorMessage
		}
		if msg == "" {
			msg = "Nasdaq has no data for " + ticker
		}
		lastErr = errors.New(msg)
	}
	if errStatus(lastErr) != 0 {
		mark("nasdaq", false, lastErr)
	} else {
		mark("nasdaq", true, nil)
	}
	return nil, lastErr
}

var newYork = func() *time.Location {
	l, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*3600)
	}
	return l
}()

// nyWallToUtc: Nasdaq stamps intraday points with New York wall-clock time written as if it were UTC.
func nyWallToUtc(ms int64) int64 {
	wallHour := time.UnixMilli(ms).UTC().Hour()
	for _, h := range []int64{4, 5} {
		utc := ms + h*3600e3
		if time.UnixMilli(utc).In(newYork).Hour() == wallHour {
			return utc
		}
	}
	return ms + 5*3600e3
}

type nqPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func nasdaqToday(ctx context.Context, ticker string) ([]nqPoint, float64, error) {
	data, err := nasdaqQuery(ctx, ticker, func(cls string) string {
		return "https://api.nasdaq.com/api/quote/" + encodeURIComponent(ticker) + "/chart?assetclass=" + cls
	})
	if err != nil {
		return nil, 0, err
	}
	var d struct {
		Chart  []nqPoint       `json:"chart"`
		Volume json.RawMessage `json:"volume"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, 0, err
	}
	pts := d.Chart[:0:0]
	for _, p := range d.Chart {
		t := time.UnixMilli(int64(p.X)).UTC()
		mins := t.Hour()*60 + t.Minute()
		if mins >= 570 && mins < 960 { // 09:30-16:00 New York
			pts = append(pts, p)
		}
	}
	return pts, nqNum(d.Volume), nil
}

// yahooDayBar is Yahoo's daily bar of the day that starts at day (UTC midnight of the exchange's date), for
// the open, high and low of a day Nasdaq has no row for yet. Nasdaq's chart of the day is one price a minute,
// so a bar made from it alone has the first, highest and lowest of those: AAPL on 16 Dec 2026 at 15:15 UTC
// was 325.0852, 327.06, 323.48 where Yahoo's day and tradingview.com had 326.58, 327.31, 323.20. One small
// request a minute a symbol. It never holds a chart up for long: it waits yahooDayWait at most, a failure is
// kept a minute like an answer, and it isn't asked while Yahoo rests or for alerts and background work
// (their bars are the minutes' alone). Without it the minutes' bar stands.
func yahooDayBar(ctx context.Context, ticker string, day int64) (series.Candle, bool) {
	if !YahooAvailable() || PriorityOf(ctx) >= PriorityAlerts {
		return series.Candle{}, false
	}
	symbol := yahooUS(ticker)
	bars, err := cached("yahoo-day:"+symbol, time.Minute, func() ([]series.Candle, error) {
		wait, cancel := context.WithTimeout(ctx, yahooDayWait)
		defer cancel()
		var j yahooChart
		err := getJSON(wait, "https://query1.finance.yahoo.com/v8/finance/chart/"+encodeURIComponent(symbol)+
			"?interval=1d&range=5d&includePrePost=false", yahooHeaders, &j)
		if err == nil {
			var bars []series.Candle
			if bars, err = parseYahooChart(&j, "1D"); err == nil {
				return bars, nil
			}
		}
		yahooFailed(err)
		if ctx.Err() != nil {
			return nil, err // the caller went away: the next one asks again
		}
		return []series.Candle{}, nil // Yahoo's failure, or its silence past yahooDayWait, kept a minute
	})
	if err != nil {
		return series.Candle{}, false
	}
	for i := len(bars) - 1; i >= 0; i-- {
		if b := bars[i]; b.Time == day && b.Open > 0 && b.High >= b.Low && b.Low > 0 {
			return b, true
		}
	}
	return series.Candle{}, false
}

// yahooDayWait is how long a US daily chart waits for Yahoo's day (yahooDayBar).
var yahooDayWait = 2 * time.Second

// yahooUS is a US ticker as Yahoo writes it: a class share's dot or slash is a hyphen there (BRK.B and BRK/B
// are BRK-B), as at Tiingo and FMP.
func yahooUS(ticker string) string {
	return strings.NewReplacer(".", "-", "/", "-").Replace(strings.ToUpper(ticker))
}

func nasdaqCandles(ctx context.Context, ticker, tf string, limit int) ([]series.Candle, error) {
	return nasdaqCandlesOlder(ctx, ticker, tf, limit, nil)
}

// nasdaqCandlesOlder is nasdaqCandles with older, when it isn't nil, asked for up to n days before the first of
// Nasdaq's ten years when a daily, weekly or monthly chart of limit bars needs more (nasdaqOlder), and whether
// the first of those it gave is the symbol's first.
func nasdaqCandlesOlder(ctx context.Context, ticker, tf string, limit int, older func(daily []series.Candle, n int) ([]series.Candle, bool)) ([]series.Candle, error) {
	if series.IsIntraday(tf) {
		pts, _, err := nasdaqToday(ctx, ticker)
		if err != nil {
			return nil, err
		}
		minute := make([]series.Candle, len(pts))
		for i, p := range pts {
			t := int64(math.Floor(float64(nyWallToUtc(int64(p.X)))/1000/60)) * 60
			minute[i] = series.Candle{Time: t, Open: p.Y, High: p.Y, Low: p.Y, Close: p.Y}
		}
		return last(series.ResampleAt(dedupe(minute), series.MustParseTf(tf), gridOf(ctx)), limit), nil
	}
	now := time.Now()
	from := now.Add(-3653 * 24 * time.Hour) // Nasdaq serves up to ~10 years
	day := func(t time.Time) string { return t.UTC().Format("2006-01-02") }
	data, err := nasdaqQuery(ctx, ticker, func(cls string) string {
		return "https://api.nasdaq.com/api/quote/" + encodeURIComponent(ticker) + "/historical?assetclass=" + cls +
			"&fromdate=" + day(from) + "&limit=9999&todate=" + day(now)
	})
	if err != nil {
		return nil, err
	}
	var d struct {
		TradesTable *struct {
			Rows []struct {
				Date   string          `json:"date"`
				Open   json.RawMessage `json:"open"`
				High   json.RawMessage `json:"high"`
				Low    json.RawMessage `json:"low"`
				Close  json.RawMessage `json:"close"`
				Volume json.RawMessage `json:"volume"`
			} `json:"rows"`
		} `json:"tradesTable"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	var daily []series.Candle
	if d.TradesTable != nil {
		rows := d.TradesTable.Rows
		daily = make([]series.Candle, 0, len(rows))
		for i := len(rows) - 1; i >= 0; i-- {
			r := rows[i]
			b := series.Candle{Time: nqDate(r.Date), Open: nqNum(r.Open), High: nqNum(r.High), Low: nqNum(r.Low), Close: nqNum(r.Close), Volume: nqNum(r.Volume)}
			if !(b.Close > 0) {
				continue
			}
			if b.Open == 0 {
				b.Open = b.Close
				if b.High == 0 {
					b.High = b.Close
				}
				if b.Low == 0 {
					b.Low = b.Close
				}
			}
			daily = append(daily, b)
		}
	}
	history := len(daily) // rows from the history table, before today's session
	// Today's session isn't in the history table until the close, so build it from the intraday feed.
	if pts, volume, err := nasdaqToday(ctx, ticker); err == nil && len(pts) > 0 {
		dayStart := int64(math.Floor(pts[0].X/86400e3)) * 86400
		if len(daily) == 0 || daily[len(daily)-1].Time < dayStart {
			b := series.Candle{Time: dayStart, Open: pts[0].Y, High: math.Inf(-1), Low: math.Inf(1), Close: pts[len(pts)-1].Y, Volume: volume}
			for _, p := range pts {
				b.High = math.Max(b.High, p.Y)
				b.Low = math.Min(b.Low, p.Y)
			}
			if y, ok := yahooDayBar(ctx, ticker, dayStart); ok {
				// The minutes' first price isn't the day's open, nor are their highest and lowest its high and
				// low (yahooDayBar). They are trades all the same, and Yahoo's day may be a minute or two older
				// than they are, so the bar holds them. The last price and the volume stay Nasdaq's, as the days
				// before are.
				b.Open, b.High, b.Low = y.Open, math.Max(y.High, b.High), math.Min(y.Low, b.Low)
			}
			daily = append(daily, b)
		}
	}
	if daily == nil {
		daily = []series.Candle{}
	}
	// Bars that start well inside the ten years asked for start with the symbol's first. Today's session
	// alone, without a row of history, says nothing: the history table may have failed or be empty.
	if history > 0 && daily[0].Time > from.AddDate(0, 0, 60).Unix() {
		ranOut(ctx)
	} else if older != nil && history > 0 {
		// The days before the ten years, when the chart wants more bars than these make. They are added before
		// the resampling, so that the week or month of the join is a whole one.
		if days, reached := older(daily[:history], nasdaqOlderNeed(daily, tf, limit)); len(days) > 0 {
			daily = append(slices.Clip(days), daily...)
			if reached {
				ranOut(ctx)
			}
		}
	}
	if tf == "1D" {
		return last(daily, limit), nil
	}
	return last(series.Resample(daily, series.MustParseTf(tf)), limit), nil
}

// nqDate turns Nasdaq's "MM/DD/YYYY" into UTC midnight seconds.
func nqDate(s string) int64 {
	p := strings.Split(s, "/")
	if len(p) != 3 {
		return 0
	}
	m, _ := strconv.Atoi(p[0])
	d, _ := strconv.Atoi(p[1])
	y, _ := strconv.Atoi(p[2])
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Unix()
}

// ScreenerRow is one row of the US stock or ETF screener.
type ScreenerRow struct {
	Ticker    string  `json:"ticker"`
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	ChangePct float64 `json:"changePct"`
	Volume    float64 `json:"volume"`
	MarketCap float64 `json:"marketCap"`
	Sector    string  `json:"sector"`
	Industry  string  `json:"industry"`
	Country   string  `json:"country"`
	Live      bool    `json:"live"`
}

var caretSlash = regexp.MustCompile(`[\^/]`)

// nasdaqScreener is every US stock (or ETF) with last-close data, live quotes overlaid on the
// 200 biggest.
func nasdaqScreener(ctx context.Context, kind string) ([]ScreenerRow, error) {
	if httpx.Offline {
		b, err := fixture("screener-us.json")
		if err != nil {
			return nil, err
		}
		var rows []ScreenerRow
		if err := json.Unmarshal(b, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	}
	return cached("nq:screener:"+kind, time.Minute, func() ([]ScreenerRow, error) {
		// The full list (with sectors) is last-close data, so overlay live quotes on the 200 biggest.
		full, err := cached("nq:screener-full:"+kind, sixHours, func() ([]byte, error) {
			return getRaw(ctx, "https://api.nasdaq.com/api/screener/"+kind+"?tableonly=true&limit=25&offset=0&download=true", NQ)
		})
		if err != nil {
			return nil, err
		}
		type nqRow struct {
			Symbol           *string         `json:"symbol"`
			Name             string          `json:"name"`
			CompanyName      string          `json:"companyName"`
			Lastsale         json.RawMessage `json:"lastsale"`
			LastSalePrice    json.RawMessage `json:"lastSalePrice"`
			Pctchange        json.RawMessage `json:"pctchange"`
			PercentageChange json.RawMessage `json:"percentageChange"`
			Volume           json.RawMessage `json:"volume"`
			MarketCap        json.RawMessage `json:"marketCap"`
			Sector           string          `json:"sector"`
			Industry         string          `json:"industry"`
			Country          string          `json:"country"`
		}
		var j struct {
			Data *struct {
				Rows []nqRow `json:"rows"`
				Data *struct {
					Rows []nqRow `json:"rows"`
				} `json:"data"`
			} `json:"data"`
		}
		if err := json.Unmarshal(full, &j); err != nil {
			return nil, err
		}
		var raw []nqRow
		if j.Data != nil {
			raw = j.Data.Rows
			if raw == nil && j.Data.Data != nil {
				raw = j.Data.Data.Rows
			}
		}
		mark("nasdaq", true, nil)
		rows := make([]ScreenerRow, 0, len(raw))
		pick := func(a, b json.RawMessage) json.RawMessage {
			if a != nil && string(a) != "null" {
				return a
			}
			return b
		}
		for _, r := range raw {
			if r.Symbol == nil {
				continue
			}
			t := strings.TrimSpace(*r.Symbol)
			if t == "" || caretSlash.MatchString(t) {
				continue
			}
			name := r.Name
			if name == "" {
				name = r.CompanyName
			}
			sector := r.Sector
			if sector == "" && kind == "etf" {
				sector = "ETF"
			}
			rows = append(rows, ScreenerRow{
				Ticker: t, Symbol: "US:" + t, Name: name,
				Price:     nqNum(pick(r.Lastsale, r.LastSalePrice)),
				ChangePct: nqNum(pick(r.Pctchange, r.PercentageChange)),
				Volume:    nqNum(r.Volume),
				MarketCap: nqNum(r.MarketCap),
				Sector:    sector, Industry: r.Industry, Country: r.Country,
			})
		}
		top := make([]int, len(rows))
		for i := range top {
			top[i] = i
		}
		sort.SliceStable(top, func(a, b int) bool { return rows[top[a]].MarketCap > rows[top[b]].MarketCap })
		top = top[:min(200, len(top))]
		tickers := make([]string, len(top))
		for i, k := range top {
			tickers[i] = rows[k].Ticker
		}
		cls := "stocks"
		if kind == "etf" {
			cls = "etf"
		}
		if live, err := nasdaqLiveQuotes(ctx, tickers, cls); err == nil {
			for _, k := range top {
				r := &rows[k]
				if l, ok := live[r.Ticker]; ok && l.Price != 0 && !math.IsNaN(l.Price) {
					// The regular session's price and change, also outside its hours (afterhours.go); a change
					// that isn't known keeps the list's own.
					r.Price, r.Live = l.Price, true
					if !math.IsNaN(l.ChangePct) {
						r.ChangePct = l.ChangePct
					}
					if l.Volume != 0 && !math.IsNaN(l.Volume) {
						r.Volume = l.Volume
					}
				}
			}
		}
		return rows, nil
	})
}

// nasdaqLiveQuotes gets live quotes for US symbols, 20 per request. defaultClass "" works the
// class out per ticker.
func nasdaqLiveQuotes(ctx context.Context, tickers []string, defaultClass string) (map[string]Quote, error) {
	return nasdaqQuotesOf(ctx, tickers, defaultClass, false)
}

// nasdaqQuotesOf is nasdaqLiveQuotes; bars says whether an extended-hours quote's change may wait for the daily
// bars, which are then asked for (afterhours.go): the watchlist's may, the screener's and heatmap's don't.
func nasdaqQuotesOf(ctx context.Context, tickers []string, defaultClass string, bars bool) (map[string]Quote, error) {
	etfs := map[string]bool{}
	if defaultClass == "" {
		if rows, err := nasdaqScreener(ctx, "etf"); err == nil {
			for _, r := range rows {
				etfs[r.Ticker] = true
			}
		}
	}
	var chunks [][]string
	for i := 0; i < len(tickers); i += 20 {
		chunks = append(chunks, tickers[i:min(i+20, len(tickers))])
	}
	var mu sync.Mutex
	out := map[string]Quote{}
	errs := make([]error, len(chunks))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for ci, chunk := range chunks {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			parts := make([]string, len(chunk))
			for i, t := range chunk {
				cls := defaultClass
				if c, ok := nqClass.Load(t); ok {
					cls = c.(string)
				} else if cls == "" {
					switch {
					case etfs[t]:
						cls = "etf"
					case t == "NDX" || t == "COMP" || t == "RUT" || t == "DJI":
						cls = "index"
					default:
						cls = "stocks"
					}
				}
				parts[i] = "symbol=" + encodeURIComponent(strings.ToLower(t)+"|"+cls)
			}
			qs := strings.Join(parts, "&")
			raw, err := cached("nq:wl:"+qs, 5*time.Second, func() ([]byte, error) {
				return getRaw(ctx, "https://api.nasdaq.com/api/quote/watchlist?"+qs, NQ)
			})
			if err != nil {
				errs[ci] = err
				return
			}
			var j struct {
				Data []struct {
					Symbol           string          `json:"symbol"`
					LastSalePrice    json.RawMessage `json:"lastSalePrice"`
					PercentageChange json.RawMessage `json:"percentageChange"`
					NetChange        json.RawMessage `json:"netChange"`
					Volume           json.RawMessage `json:"volume"`
					PrevClosePrice   json.RawMessage `json:"previousClosePrice"`
					MarketStatus     json.RawMessage `json:"marketStatus"`
				} `json:"data"`
			}
			if err := json.Unmarshal(raw, &j); err != nil {
				errs[ci] = err
				return
			}
			mu.Lock()
			for _, r := range j.Data {
				price, pct := nqNum(r.LastSalePrice), nqNum(r.PercentageChange)
				q := Quote{Price: price, ChangePct: pct, Volume: nqNum(r.Volume), Status: r.MarketStatus}
				netOK := len(r.NetChange) > 0 && string(r.NetChange) != "null"
				if session := nqSession(r.MarketStatus); session != "" {
					// Outside regular hours the price is a pre- or post-market trade (afterhours.go).
					if x, ok := extendedQuote("US:"+r.Symbol, q, nqNum(r.NetChange), nqNum(r.PrevClosePrice), netOK, session, bars); ok {
						out[r.Symbol] = x
						continue
					}
				}
				if netOK {
					// The percent is rounded to 2 decimals; the net change is in the price's own steps.
					if q.PrevClose = prevCloseOf(price, nqNum(r.NetChange), pct); q.PrevClose > 0 {
						q.ChangePct = (price - q.PrevClose) / q.PrevClose * 100
					}
				}
				out[r.Symbol] = q
			}
			mu.Unlock()
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

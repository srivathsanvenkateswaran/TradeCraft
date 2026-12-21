package providers

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"time"
	"tradecraft/internal/httpx"
	"tradecraft/internal/imports"
	"tradecraft/internal/series"
)

// link is one source in a fallback chain.
type link struct {
	name string
	fn   func() ([]series.Candle, error)
	// standIn is a source that serves another instrument than the one asked for (a -USD pair for a USDT
	// one, PAXG for gold, gold futures for spot gold, another exchange's perpetual, a futures contract
	// for the continuous series): its bars say nothing of the asked symbol's history.
	standIn bool
	// noEnd is a source that can't be asked for bars before a time: CandlesBefore leaves it out.
	noEnd bool
	// source is the id of the provider the link asks (registry.go).
	source string
	// instrument names the other instrument a stand-in serves ("BTC-USD", "PAXGUSDT"), so that the chart's
	// freshness says so. Empty for a link of the symbol's own, and for the futures' continuous series, whose
	// freshness is the futures' own.
	instrument string
	// store is how the link's bars are kept in the bar store; nil when they aren't (store.go).
	store *storeLink
}

// depth is what a source says of how far back its bars go, through the context its request has.
type depth struct {
	// ranOut: the source had no more bars to send, so the oldest bar it sent is the symbol's first. A
	// page that came back full, or a source's own cap, leaves it false.
	ranOut bool
	// late is how far past their interval the bars have prices from (series.Late).
	late int64
	// short: older bars than these were wanted and exist, but couldn't be had now (series.Chart.Short).
	short bool
	// limited: older bars than these exist but aren't joined to them (series.Chart.Limited).
	limited bool
}

type depthKey struct{}

// trackDepth is ctx with a depth for the sources to write to.
func trackDepth(ctx context.Context) (context.Context, *depth) {
	d := &depth{}
	return context.WithValue(ctx, depthKey{}, d), d
}

// ranOut notes that the source of ctx's request had no older bars.
func ranOut(ctx context.Context) {
	if d, ok := ctx.Value(depthKey{}).(*depth); ok {
		d.ranOut = true
	}
}

// markShort notes that ctx's request wanted older bars that couldn't be had now.
func markShort(ctx context.Context) {
	if d, ok := ctx.Value(depthKey{}).(*depth); ok {
		d.short = true
	}
}

// markLimited notes that ctx's request has older bars at its source that aren't joined to its own.
func markLimited(ctx context.Context) {
	if d, ok := ctx.Value(depthKey{}).(*depth); ok {
		d.limited = true
	}
}

// sessionsYear is about how many sessions a stock exchange has in a year.
const sessionsYear = 260

// endKey is the context's key of the end of a request for the bars before a time, when it counts (loadCandles).
type endKey struct{}

// wholeLast is bars, a stock's bars of n sessions made of days, without the last one when the days stop inside it
// though its year goes on: a page of the bars before a time ends with a whole bar, which the page after it goes
// on from, never a bar of the sessions before the time alone.
func wholeLast(bars, days []series.Candle, n int64, trades func(day int64) bool) []series.Candle {
	if len(bars) == 0 || len(days) == 0 {
		return bars
	}
	start := bars[len(bars)-1].Time
	in := int64(0)
	for i := len(days) - 1; i >= 0 && days[i].Time >= start; i-- {
		in++
	}
	if in >= n {
		return bars
	}
	lastDay := days[len(days)-1].Time / 86400 * 86400
	year := time.Unix(lastDay, 0).UTC().Year()
	for d := lastDay + 86400; time.Unix(d, 0).UTC().Year() == year; d += 86400 {
		if trades(d) {
			return bars[:len(bars)-1] // a session of the same bar, or of the next, is still to come this year
		}
	}
	return bars
}

// finishFor is finishTf for ctx's request, and notes how late the bars it builds are.
func finishFor(ctx context.Context, out []series.Candle, base, tf string, limit int) []series.Candle {
	if d, ok := ctx.Value(depthKey{}).(*depth); ok && base != tf {
		d.late = series.LateAt(out, series.MustParseTf(base), series.MustParseTf(tf), gridOf(ctx))
	}
	if base == tf {
		return last(out, limit)
	}
	g := gridOf(ctx)
	bars := series.ResampleAt(out, series.MustParseTf(tf), g)
	if end, _ := ctx.Value(endKey{}).(int64); end > 0 && g.Trades != nil {
		bars = wholeLast(bars, out, series.MustParseTf(tf).N, g.Trades)
	}
	return last(bars, limit)
}

type chainResult struct {
	candles   []series.Candle
	provider  string
	fallbacks []string
	served    link // the link that answered
}

// tryChain asks the sources in order until one answers with bars. emptyOK, when set, is asked about the
// i-th source when it answered without bars: true takes the empty answer (bars before a time that are before
// the first). A chain whose every source said ErrNoHistory says it too.
func tryChain(chain []link, emptyOK func(i int) bool) (chainResult, error) {
	var errs []string
	var asked []series.Tried
	source := func(l link) string {
		if p := lookup(l.source); p != nil {
			return declared(p).Name
		}
		return l.name
	}
	noHistory := len(chain) > 0
	for i, l := range chain {
		candles, err := l.fn()
		if err != nil && isCancel(err) {
			return chainResult{}, err // the caller gave up; don't try the next source
		}
		noHistory = noHistory && errors.Is(err, ErrNoHistory)
		if err == nil {
			if len(candles) > 0 || emptyOK != nil && emptyOK(i) {
				return chainResult{candles, l.name, errs, l}, nil
			}
			errs = append(errs, l.name+": no data")
			asked = append(asked, series.Tried{Source: source(l), ID: l.source, Why: plainWhy(nil)})
			continue
		}
		errs = append(errs, l.name+": "+RedactText(err.Error()))
		asked = append(asked, series.Tried{Source: source(l), ID: l.source, Why: plainWhy(err)})
	}
	if noHistory {
		return chainResult{}, ErrNoHistory
	}
	// The 502 has the sources it asked (series.TriedOf); loadCandles adds those that have no key.
	return chainResult{}, &triedError{statusError(502, "No source could load this chart. "+strings.Join(errs, " | ")), asked}
}

var cryptoPartsRe = regexp.MustCompile(`^(.+?)(USDT|USDC|FDUSD|USD|BTC|ETH|EUR|BNB)$`)

func cryptoParts(ticker string) (base, quote string) {
	if m := cryptoPartsRe.FindStringSubmatch(ticker); m != nil {
		return m[1], m[2]
	}
	return ticker, "USDT"
}

// spreadSide is one side of a spread: a chart, or a constant.
type spreadSide struct {
	chart    series.Chart
	constant float64
	isConst  bool
}

// spreadCandles is a spread's bars: each side's, joined at the times both have. With end (UTC seconds, 0
// for none) both sides are the bars before it, and a side that has none before it, or ran out, is the
// spread's first bar.
func spreadCandles(ctx context.Context, s Symbol, tf string, limit int, end int64) (series.Chart, error) {
	sp := parseSpread(s.ID)
	var sides [2]spreadSide
	var errs [2]error
	var wg sync.WaitGroup
	legGrid := func(x string) string {
		r, err := Resolve(ctx, x)
		if err != nil {
			return gridID(x)
		}
		if id := gridID(r.ID); id != "" && extendedFor(ctx, r, tf) {
			return id + ":eth" // counted from the pre-market's start, not the open (gridFor)
		}
		return gridID(r.ID)
	}
	if !isNumStr(sp.a) && !isNumStr(sp.b) && legGrid(sp.a) != legGrid(sp.b) {
		// Legs counted on different grids (AAPL's 2h bars at 09:30 New York, BTCUSDT's on the hour) have no
		// times in common: both go on the plain grid.
		ctx = context.WithValue(ctx, plainGridKey{}, true)
	}
	for i, x := range []string{sp.a, sp.b} {
		wg.Go(func() {
			if isNumStr(x) {
				sides[i] = spreadSide{constant: jsNumber(x), isConst: true}
				return
			}
			sides[i].chart, errs[i] = getCandles(detach(ctx), x, tf, limit, end)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return series.Chart{}, err
		}
	}
	f := func(x, y float64) float64 {
		switch sp.op {
		case "/":
			return x / y
		case "*":
			return x * y
		case "+":
			return x + y
		}
		return x - y
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	combine := func(a, b series.Candle, t int64) series.Candle {
		o, c := f(a.Open, b.Open), f(a.Close, b.Close)
		hi, lo := math.Inf(-1), math.Inf(1)
		for _, p := range [4]float64{o, c, f(a.High, b.High), f(a.Low, b.Low)} {
			if finite(p) {
				hi, lo = math.Max(hi, p), math.Min(lo, p)
			}
		}
		return series.Candle{Time: t, Open: o, High: hi, Low: lo, Close: c}
	}
	k := func(v float64) series.Candle { return series.Candle{Open: v, High: v, Low: v, Close: v} }
	ra, rb := sides[0], sides[1]
	var candles []series.Candle
	switch {
	case ra.isConst:
		candles = make([]series.Candle, 0, len(rb.chart.Candles))
		for _, x := range rb.chart.Candles {
			candles = append(candles, combine(k(ra.constant), x, x.Time))
		}
	case rb.isConst:
		candles = make([]series.Candle, 0, len(ra.chart.Candles))
		for _, x := range ra.chart.Candles {
			candles = append(candles, combine(x, k(rb.constant), x.Time))
		}
	default:
		byTime := make(map[int64]int, len(rb.chart.Candles))
		for i, x := range rb.chart.Candles {
			byTime[x.Time] = i
		}
		candles = make([]series.Candle, 0, len(ra.chart.Candles))
		for _, x := range ra.chart.Candles {
			if j, ok := byTime[x.Time]; ok {
				candles = append(candles, combine(x, rb.chart.Candles[j], x.Time))
			}
		}
	}
	kept := candles[:0]
	for _, c := range candles {
		if finite(c.Open) && finite(c.Close) {
			kept = append(kept, c)
		}
	}
	reached := false
	for _, r := range []spreadSide{ra, rb} {
		reached = reached || !r.isConst && (r.chart.Reached || len(r.chart.Candles) == 0)
	}
	if len(kept) == 0 && !(end > 0 && reached) {
		return series.Chart{}, statusError(422, "The two symbols have no bars at the same times")
	}
	var from []string
	for _, p := range []string{ra.chart.Provider, rb.chart.Provider} {
		if p != "" {
			from = append(from, p)
		}
	}
	provider := strings.Join(from, " + ")
	if provider == "" {
		provider = "constant"
	}
	ch := series.Chart{
		Symbol:   s.ID,
		Tf:       tf,
		Provider: provider,
		Candles:  last(kept, limit),
		Notes:    []string{"Spread built from both symbols' bars at matching times."},
	}
	for _, r := range []spreadSide{ra, rb} {
		if !r.isConst {
			ch.Freshness = series.Worse(ch.Freshness, r.chart.Freshness)
			ch.Late = max(ch.Late, r.chart.Late)
		}
	}
	if end > 0 {
		ch.Reached = reached && len(ch.Candles) < limit
	}
	return ch, nil
}

// ParseLimit reads a ?limit= value the way the Node app does (Number(x) || 1500), truncated
// to a whole number of bars.
func ParseLimit(s string) int {
	v := jsNumber(s)
	if math.IsNaN(v) || v == 0 {
		return 1500
	}
	if math.IsInf(v, 1) || v > series.MaxBars {
		return series.MaxBars
	}
	if v < 10 {
		return 10
	}
	return int(v)
}

func clampLimit(limit int) int {
	if limit == 0 {
		limit = 1500
	}
	return max(10, min(limit, series.MaxBars))
}

// GetCandles loads a chart: symbol (anything Resolve accepts), timeframe ("1D" when empty) and
// the most recent limit bars (1500 when 0), with the source that served it and notes about
// fallbacks or delays.
//
// It ignores ctx's cancellation: the HTTP server calls it, and a browser tab closing must not
// abort a fetch other callers share through the cache. LoadCandles is the cancellable form.
func GetCandles(ctx context.Context, rawSymbol, tf string, limit int) (series.Chart, error) {
	return getCandles(detach(ctx), rawSymbol, tf, limit, 0)
}

// LoadCandles is GetCandles for an in-process caller that owns ctx, such as the desktop app:
// cancelling ctx, or its deadline passing, stops the upstream requests, and the error wraps
// ctx.Err(). A cancelled request does not mark a host or provider as down. Spread symbols
// still load both sides through GetCandles, so they finish in the background.
func LoadCandles(ctx context.Context, rawSymbol, tf string, limit int) (series.Chart, error) {
	for try := 0; ; try++ {
		ch, err := getCandles(ctx, rawSymbol, tf, limit, 0)
		// The cache shares an in-flight fetch between callers. If the caller that started it
		// cancelled, the others see its cancellation; fetch again unless ctx is done too.
		if err != nil && isCancel(err) && ctx.Err() == nil && try < 2 {
			continue
		}
		return ch, err
	}
}

// isCancel reports whether err comes from a cancelled or expired caller context.
func isCancel(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// keptBars is the most bars of a load that the request cache keeps: a chart's first load is 3,000.
const keptBars = 5000

// getCandles is GetCandles with end (UTC seconds, 0 for none): with one, the bars that opened before it
// from the sources that take an end time, ErrNoHistory when none does.
func getCandles(ctx context.Context, rawSymbol, tf string, limit int, end int64) (series.Chart, error) {
	if tf == "" {
		tf = "1D"
	}
	if _, err := series.ParseTf(tf); err != nil {
		return series.Chart{}, badInput("%s", err.Error())
	}
	limit = clampLimit(limit)
	s, err := Resolve(ctx, rawSymbol)
	if err != nil {
		return series.Chart{}, err
	}
	if s.Exchange == "SPREAD" {
		return spreadCandles(ctx, s, tf, limit, end)
	}
	// Your own imported bars (data/imports/<NAME>.csv).
	if s.Exchange == "CSV" {
		if end > 0 {
			return imports.CSVCandlesBefore(s.Ticker, tf, end, clampLimit(limit))
		}
		return imports.CSVCandles(s.Ticker, tf, limit)
	}
	if httpx.Offline {
		raw, err := fixture("btc-1d.json")
		if err != nil {
			return series.Chart{}, err
		}
		var bars []series.Candle
		if err := json.Unmarshal(raw, &bars); err != nil {
			return series.Chart{}, err
		}
		if end > 0 {
			return fixtureBefore(s, bars, tf, end, limit), nil
		}
		return series.Chart{Symbol: s.ID, Tf: tf, Provider: "fixture", Candles: finishTf(bars, "1D", tf, limit), Notes: []string{}}, nil
	}
	key := "candles:" + s.ID + ":" + tf + ":" + strconv.Itoa(limit)
	if extendedFor(ctx, s, tf) {
		key += ":eth" // other bars than the regular session's: kept apart from them
	}
	if plain, _ := ctx.Value(plainGridKey{}).(bool); plain && gridID(s.ID) != "" {
		key += ":plain" // a spread's leg on another grid than the symbol's own
	}
	if end > 0 {
		key += ":before:" + strconv.FormatInt(end, 10)
	}
	ctx, release := sharePriority(ctx, key)
	defer release()
	if end > 0 || limit > keptBars {
		// A page before a time is seldom asked for twice, and a load of many bars is an alert's or a scan's,
		// which keep what they need themselves: callers asking at once share it, and it isn't kept, where it
		// would hold its memory and push the charts' loads out of the cache.
		return httpx.Joined(httpx.Shared, key, func() (series.Chart, error) {
			return loadCandles(ctx, s, tf, limit, end)
		})
	}
	if IsFresh(ctx) {
		// What the cache has may be older than the caller can use. A fetch that is under way stays shared.
		httpx.Shared.ForgetSettled(key)
	}
	ch, err := cached(key, ttlFor(tf), func() (series.Chart, error) {
		ch, err := loadCandles(ctx, s, tf, limit, end)
		if ch.Candles != nil {
			ch.Candles = series.Exact(ch.Candles) // often the last few of many
		}
		return ch, err
	})
	if err == nil && ch.Short {
		// Short of older bars that may come when asked again: the next caller asks, not the cache.
		httpx.Shared.ForgetSettled(key)
	}
	return ch, err
}

// loadCandles asks s's sources in order. With end (UTC seconds, 0 for none) it asks only those that take an
// end time for the bars that opened before it, and is ErrNoHistory when there are none.
func loadCandles(ctx context.Context, s Symbol, tf string, limit int, end int64) (series.Chart, error) {
	ctx = context.WithValue(ctx, extKey{}, extendedFor(ctx, s, tf))
	grid := requestGrid(ctx, s, tf)
	ctx = context.WithValue(ctx, gridKey{}, grid)
	asked := limit
	if grid.Trades != nil {
		// A stock's bars of several days count the sessions from 1 January (series.Grid.Trades), which only the
		// days themselves say in a year without a holiday table: a year of days more than the chart shows is
		// asked for, so that its first bar's year is counted from its start, and the rest are left out.
		limit = min(limit+sessionsYear/int(series.MustParseTf(tf).N)+2, series.MaxBars)
		if end > 0 {
			ctx = context.WithValue(ctx, endKey{}, end)
		}
	}
	ctx, depth := trackDepth(ctx)
	t := s.Ticker
	notes := []string{}
	m, isMetal := metals[t]
	if s.Exchange == "OANDA" && !hasOanda() {
		return series.Chart{}, needsKey("oanda", badInput("OANDA symbols need your own OANDA token: `tradecraft keys set oanda` adds one. See the README's own data feed section."))
	}
	if s.Exchange == "FRED" && !hasKey("fred")() {
		return series.Chart{}, needsKey("fred", badInput("FRED's series need a free FRED key: `tradecraft keys set fred` adds one."))
	}
	// The chain is the class's providers in rank order (ChainFor), each adding its links for the symbol.
	class := classOf(s)
	chain := barsChain(barsAsk{ctx: ctx, s: s, class: class, tf: tf, limit: limit, end: end})
	if end > 0 {
		chain = historyChain(chain)
		derivBefore := false // the end is before Deriv's year and Deriv was left out
		if class == Forex && s.Exchange == "FX" && derivForex[t] {
			if fxSessionHours(series.MustParseTf(tf)) {
				// Older New York sessions (days, weeks, months, 2h, 4h) of a pair Deriv serves end at Deriv's
				// first, or OANDA's with a token: Yahoo's forex days close where they open, and its hours are on
				// UTC's grid, not 17:00 New York's (declare_deriv.go).
				chain = slices.DeleteFunc(chain, func(l link) bool { return l.source == "yahoo" })
			}
			if end <= derivYearStart() {
				// Deriv has nothing before its year: asking it would say "no data" and name it as not answering.
				n := len(chain)
				chain = slices.DeleteFunc(chain, func(l link) bool { return l.source == "deriv" })
				derivBefore = len(chain) < n
			}
		}
		if len(chain) == 0 {
			if derivBefore {
				// The pair's first bar is Deriv's: an end before it has no bars.
				return series.Chart{Symbol: s.ID, Tf: tf, Provider: "Deriv", Candles: []series.Candle{}, Notes: notes, Reached: true}, nil
			}
			return series.Chart{}, ErrNoHistory
		}
	}
	// What a source that failed said of its depth isn't the serving source's, and a stand-in's says
	// nothing of the asked symbol, unless it is the one source asked for bars before a time (historyChain):
	// then it is what serves the symbol's charts. Asked for bars before a time, a source with another of the
	// symbol's own sources after it says nothing of the symbol's start either: Alpaca's 2016 and OANDA's 2005
	// are theirs, and Yahoo after them goes further back.
	last := len(chain) - 1
	// failed: a source before the last failed (not "no history"). Asked for bars before a time, the last
	// source's start is then not the symbol's: OANDA's 2005 is further back than Deriv's year.
	failed := false
	for i := range chain {
		fn, forget := chain[i].fn, chain[i].standIn && end == 0 || end > 0 && i < last
		chain[i].fn = func() ([]series.Candle, error) {
			depth.ranOut, depth.late, depth.short, depth.limited = false, 0, false, false
			bars, err := fn()
			if forget {
				depth.ranOut = false
			}
			if end > 0 && i < last && err != nil && !errors.Is(err, ErrNoHistory) {
				failed = true
			}
			if end > 0 && i == last && failed {
				depth.ranOut = false
			}
			return bars, err
		}
	}
	var emptyOK func(int) bool
	if end > 0 {
		// Nothing before end from the symbol's last source: the end is before the first bar, which a caller
		// is told with Reached rather than an error it would ask again after. An empty answer from a source
		// before it goes on to the next.
		emptyOK = func(i int) bool {
			if i == last && !failed {
				depth.ranOut = true
			}
			return i == last && !failed
		}
	}
	res, err := tryChain(chain, emptyOK)
	if err != nil {
		var failed *triedError
		if errors.As(err, &failed) {
			// The chart's message names each source asked and those a key would add.
			err = &triedError{failed.err, triedOf(s, class, tf, failed.tried)}
		}
		return series.Chart{}, err
	}
	if end > 0 {
		// A source whose end takes the bar that opens at it, or a day's bar stamped at its start.
		res.candles = slices.DeleteFunc(slices.Clone(res.candles), func(c series.Candle) bool { return c.Time >= end })
	}
	if res.served.source == "yahoo" && res.served.store != nil && yahooThousands(res.served.store.symbol) {
		// Yahoo's volume of India's indices is in thousands of shares (yahooThousands). The bar store keeps
		// Yahoo's own numbers, so this is where every chart of them, new or kept, gets the shares.
		res.candles = slices.Clone(res.candles)
		for i := range res.candles {
			res.candles[i].Volume *= 1000
		}
	}
	// Plain words on the chart; the technical reason stays in the server log and /api/health.
	var busy []string
	seen := map[string]bool{}
	for _, f := range res.fallbacks {
		if isKeyProvider(f) {
			why := f
			if i := strings.Index(f, ":"); i >= 0 {
				why = strings.TrimLeftFunc(f[i+1:], unicode.IsSpace)
			}
			notes = append(notes, upperFirst(why)+", so this chart uses "+res.provider+".")
			continue
		}
		name, _, _ := strings.Cut(f, ":")
		name = strings.TrimSpace(name)
		if !seen[name] {
			seen[name] = true
			busy = append(busy, name)
		}
	}
	if len(busy) > 0 {
		notes = append(notes, strings.Join(busy, " and ")+" isn't answering right now, so this chart uses "+res.provider+".")
	}
	if res.provider == "Yahoo (delayed)" {
		notes = append(notes, "Delayed about 10 minutes, because CME charges for live futures data. Your own Polygon (Massive) futures key makes it live: `tradecraft keys set massive` adds one.")
	}
	if s.Exchange == "CME" && strings.HasPrefix(res.provider, "Polygon ") {
		notes = append(notes, "Front contract "+res.provider[8:]+" from your Polygon key, not joined to older contracts. Whether it's live depends on your Polygon futures plan.")
	}
	if res.provider == "Alpaca (IEX)" {
		notes = append(notes, "Live from your Alpaca key on the free IEX feed: prices are live, volume counts IEX trades only.")
	}
	if res.provider == "OANDA" {
		notes = append(notes, "OANDA's own prices from your token, not exchange data: volume counts price changes, not contracts or shares.")
	}
	if isMetal && res.provider != "Yahoo" && res.provider != "OANDA" {
		notes = append(notes, "This chart follows "+metalToken(m)+", a token backed by real gold, until Yahoo's gold feed is back.")
	}
	if s.Exchange == "US" && res.provider == "Nasdaq" && series.IsIntraday(tf) {
		notes = append(notes, "Free intraday stock data covers today only and has no volume per bar. Older bars and volume appear when Yahoo is back.")
	}
	if res.provider == "Kraken" {
		notes = append(notes, "Kraken's free feed shows the last 720 bars.")
	}
	if class == Forex && s.Exchange == "FX" && !isMetal && res.served.source == "yahoo" && !series.IsIntraday(tf) {
		notes = append(notes, yahooForexDaysNote)
	}
	if class == Forex && res.served.source == "deriv" && series.MustParseTf(tf).Unit == "W" {
		notes = append(notes, derivWeekNote)
	}
	if class == INStock && res.served.source == "yahoo" {
		for _, p := range loginProviders() {
			if st := KeyStateOf(p); st.State == StateExpired {
				notes = append(notes, st.Message+". Until then this chart uses Yahoo.")
			}
		}
	}
	// The first bar is among the bars when the source ran out and none were cut off for the limit.
	reached := depth.ranOut && len(res.candles) < limit
	if len(res.candles) > asked {
		res.candles, reached = res.candles[len(res.candles)-asked:], false
	}
	if depth.short {
		notes = append(notes, "Older bars than these didn't load just now; they are asked for again later.")
	}
	if depth.limited {
		notes = append(notes, "Older bars than these exist, but they don't join these, so the chart starts here.")
	}
	return series.Chart{Symbol: s.ID, Tf: tf, Provider: res.provider, Candles: res.candles, Notes: notes, Reached: reached, Late: depth.late, Short: depth.short, Limited: depth.limited,
		Freshness: linkFreshness(res.served, s, class, tf)}, nil
}

// yahooForexDaysNote is on a forex pair's daily, weekly or monthly chart from Yahoo (a pair Deriv doesn't
// serve, or Deriv refusing): Yahoo's forex days open where they close and their highs and lows aren't the
// day's (declare_deriv.go).
const yahooForexDaysNote = "Yahoo's forex days aren't the day's real prices: each opens where it closes, and its high and low aren't the day's."

// derivWeekNote is on a forex pair's weekly chart from Deriv, whose week opens at 00:00 UTC on Monday, two
// hours after tradingview.com's (22:00 on Sunday, 21:00 in New York's summer).
const derivWeekNote = "Deriv's forex week opens at 00:00 UTC on Monday, two hours after the market's Sunday opening, so each week's open can differ from TradingView's by a few pips."

// historyChain is the sources of chain that are asked for bars before a time: those that take an end time,
// and of them the symbol's own, never a stand-in for another instrument, whose bars would join the chart's
// with other prices and volume (Coinbase's BTC-USD for Binance's BTCUSDT). A symbol whose sources are all
// stand-ins (spot gold and silver, CME futures) keeps the first of them, which is what serves its charts.
func historyChain(chain []link) []link {
	chain = slices.DeleteFunc(chain, func(l link) bool { return l.noEnd })
	own := slices.DeleteFunc(slices.Clone(chain), func(l link) bool { return l.standIn })
	if len(own) == 0 && len(chain) > 0 {
		return chain[:1]
	}
	return own
}

// metalToken is METALS[t].token in a template string: "undefined" for silver, as in the Node app.
func metalToken(m metal) string {
	if m.token == "" {
		return "undefined"
	}
	return m.token
}

func isFutureTicker(t string) bool {
	_, ok := Futures[strings.TrimSuffix(t, "1!")]
	return ok
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r)) + s[n:]
}

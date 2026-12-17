package shell

import (
	"context"
	"image"
	"slices"
	"sync"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
	"tradecraft/internal/state"
)

// ADJ, tradingview.com's "Dividends" (measurements 9, 32.1 and 48): a button at the bottom bar's right end
// that reads ADJ while prices are adjusted for dividends and TRD while they are as traded, and opens a menu of
// the two; saved as settings.adjust. It isn't there for a symbol nobody has dividends for.
//
// The bars come from their source adjusted for splits and not for dividends (the data design's
// "Adjustments"). With ADJ on, a dividend's ratio is (close - amount) / close, with the close of the last day
// before its ex-date as it traded, and every bar before the ex-date has its open, high, low and close times
// the ratios of all the dividends after it: the back-adjustment TradingView's help describes. Volumes stay.
//
// What isn't TradingView's, or wasn't measured, is proposed (the measurements file lists each as (P)):
//
//   - Only a day's bars and longer are adjusted. A week's or a month's bar is adjusted by the dividends after
//     the day it opened on, so the bar an ex-date falls inside is adjusted whole.
//   - The ratios come from the symbol's own days, asked for once beside the chart's bars (adjDailyBars of
//     them), whatever the chart's interval is. A page of older bars doesn't hold the closes before the
//     dividends after it, and a week's bars hold no day's close at all; with the days' ratios a page, a
//     compare and a replay's window all meet the bars beside them without a step.
//   - A replay shows the bars as the chart has them, adjusted for every dividend to date, also those after
//     its cut. The update interval's bars are adjusted with the chart's, so the forming bar fits.
//   - The menu's second lines are ours, each one line where tradingview.com's are two or three.
//   - A chart whose dividends can't be loaded from a source of split-adjusted amounts is shown as it traded,
//     and ADJ says so and stays off for it: unlit, with the sources asked in its tooltip. Its older pages and
//     compares stay unadjusted too, until a click on ADJ asks again. Amounts of another kind (Nasdaq's, as
//     paid) are never used: they would adjust by the wrong ratios without a word.

const (
	// adjName and adjOffName are the button's text with the adjustment on and off, adjTip and adjOffTip its
	// tooltips, and adjMenuName, adjOnRow and adjOffRow the menu's header and rows: tradingview.com's.
	adjName     = "ADJ"
	adjOffName  = "TRD"
	adjTip      = "Adjusted for dividends"
	adjOffTip   = "As traded — not adjusted for dividends"
	adjMenuName = "Dividends"
	adjOnRow    = "Adjusted for dividends"
	adjOffRow   = "As traded"
	// The rows' second lines: ours.
	adjOnDetail  = "Earlier prices are lowered by each payout"
	adjOffDetail = "A payout shows as a drop on its ex-date"
	// adjGap is before the button, after the clock or the session's button; adjMenuWidth the menu's (48).
	adjGap       = 9
	adjMenuWidth = 280
	// adjIntraday is under the tooltip's name on a chart of bars within the day: ours.
	adjIntraday = "Bars within the day stay as they traded."
	// adjFailed is under the tooltip's name when the chart's dividends couldn't be loaded, before the sources
	// asked, and adjRetry after them: ours.
	adjFailed = "Off: the dividends couldn't be loaded, so the prices are as they traded. Asked: "
	adjRetry  = ". Click to ask again."
	// adjDailyBars is how many of the symbol's days the ratios are worked out from: as many as a chart can
	// have, so that a daily chart's oldest bars are adjusted for every dividend after them (KO's and IBM's
	// days go back to 1962, more than 15,000 of them).
	adjDailyBars = series.MaxBars
	// adjKeep is how long a symbol's ratios are kept before its dividends and days are asked for again, and
	// adjShortKeep how long ratios from short days are (divKept.short): no longer than the chart's first wait
	// before it asks again.
	adjKeep      = time.Hour
	adjShortKeep = histRetryAfter
)

// adjButton is ADJ in the bottom bar.
type adjButton struct {
	area kit.Area
	menu kit.Menu
	// on is whether the chart on screen is shown adjusted: the button reads ADJ.
	on bool
	// off is why the chart on screen can't be adjusted, which the tooltip says, or "" when it can. It and
	// intraday, whether the chart's bars are within the day, are worked out when the chart's symbol or interval
	// isn't the one they were worked out for, not in every frame.
	off      string
	intraday bool
	symbol   string
	tf       string
	known    bool
	// failed is why the chart on screen isn't adjusted though ADJ is on: its dividends couldn't be loaded.
	failed string
}

// dividendExchanges are the exchanges whose stocks a source has dividends for: the classes that
// internal/providers declares Actions for (US and Indian stocks).
var dividendExchanges = map[string]bool{"US": true, "NSE": true, "BSE": true}

// noDividends is why symbol's bars can't be adjusted, in the tooltip's words, or "" when they can. It may be
// called on any goroutine.
func (s *Shell) noDividends(symbol string) string {
	if s.cfg.Market == nil {
		return "No source of dividends is set up"
	}
	if !dividendExchanges[sessions.For(symbol).ID()] {
		return symbol + " has no dividends to adjust for"
	}
	return ""
}

// setAdjust writes settings.adjust, in one write. The sync that follows loads the charts again.
func (s *Shell) setAdjust(on bool) {
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.Adjust = &on
	})
}

// adjLabel is the button's text.
func (b *adjButton) label() string {
	if b.on {
		return adjName
	}
	return adjOffName
}

// adjEvents takes the button's clicks and its menu's picks. A click opens the menu of the two ways, the one
// in use marked; a pick of the other writes the setting. A chart whose dividends couldn't be loaded has no
// menu: its click asks for them again.
func (s *Shell) adjEvents(gtx layout.Context) {
	b := &s.bottom.adj
	if v := &s.shown; !b.known || b.symbol != v.Symbol || b.tf != v.TF {
		b.known, b.symbol, b.tf = true, v.Symbol, v.TF
		b.off, b.intraday = s.noDividends(v.Symbol), series.IsIntraday(v.TF)
		if b.menu.IsOpen(&s.host) {
			b.menu.Close(&s.host)
		}
	}
	b.failed = ""
	if b.off == "" && s.shown.Adjust && s.optsFor(s.shown.Symbol, s.shown.TF).adj {
		b.failed = s.barsSet.divs.failure(s.shown.Symbol)
	}
	b.on = s.shown.Adjust && b.off == "" && b.failed == ""
	for b.area.Clicked(gtx) {
		switch {
		case b.off != "":
		case b.failed != "":
			// Asked again: the chart loads again and the setting stays.
			s.retryDividends(s.shown.Symbol)
			b.failed = ""
		case b.menu.IsOpen(&s.host):
			b.menu.Close(&s.host)
		default:
			b.menu.Gap, b.menu.MinWidth = bottomMenuGap, adjMenuWidth
			b.menu.Items = []kit.MenuItem{{Header: adjMenuName},
				{Label: adjOnRow, Detail: adjOnDetail, Picked: s.shown.Adjust},
				{Label: adjOffRow, Detail: adjOffDetail, Picked: !s.shown.Adjust}}
			b.menu.Open(&s.host, &b.area.Button)
		}
	}
	if i, ok := b.menu.Picked(gtx); ok && b.off == "" {
		if on := i == 1; on != s.shown.Adjust {
			s.setAdjust(on)
		}
	}
}

// retryDividends asks again for symbol's dividends: the chart on screen and its compares of symbol load again.
func (s *Shell) retryDividends(symbol string) {
	s.barsSet.divs.forget(symbol)
	s.reloadForOpts()
	changed := false
	for _, it := range s.compare.items {
		if it.sym == symbol && it.opts.adj {
			s.resetCompare(it)
			s.startCompareLoad(it)
			changed = true
		}
	}
	if changed {
		s.showCompares()
	}
}

// adjWidth is the button's width in px: its text and the bar's padding at each side (39.7 on tradingview.com),
// and none where nobody has dividends: the button isn't there.
func (s *Shell) adjWidth(gtx layout.Context) int {
	b := &s.bottom.adj
	if b.off != "" {
		return 0
	}
	return s.th.Measure(gtx, b.label(), kit.Roomy).X + 2*gtx.Dp(bottomPad)
}

// layoutAdj draws the button at the origin, as high as the bar: its text, with the bar's fill under the
// pointer and while its menu is open, as the clock has (48: it has no fill of its own when on).
func (s *Shell) layoutAdj(gtx layout.Context, height int, cols headerColours) {
	b, th := &s.bottom.adj, s.th
	if b.off != "" {
		return
	}
	a := &b.area
	a.Label, a.On, a.Open = b.label(), false, b.menu.IsOpen(&s.host)
	tip := kit.Tip{Name: adjOffTip, Side: kit.Above}
	if b.on {
		tip.Name = adjTip
	}
	if b.failed != "" {
		tip.Desc = adjFailed + b.failed + adjRetry
	} else if b.intraday {
		tip.Desc = adjIntraday
	}
	a.Tip = tip
	box := image.Rect(0, 0, s.adjWidth(gtx), height)
	barFill(gtx, th, box, a, false, cols)
	barLabel(gtx, th, box, a.Label)
	a.Layout(gtx, th, box.Size(), barRadius)
}

// ---------- the adjustment ----------

// divStep is one day with a dividend: the bars of the days before it have their prices times cum, the ratios
// of this day's dividend and of every later one.
type divStep struct {
	day int64 // the ex-date, in days since 1970
	cum float64
}

// divFactors is a symbol's steps, the oldest first.
type divFactors []divStep

// exDay is the day of a dividend stamped t: a stamp at a midnight of UTC is a date (Nasdaq's and Tiingo's),
// any other is an instant of the ex-date on the exchange's clock (Yahoo's, at the session's open), or UTC's
// where the exchange has none.
func exDay(ex sessions.Exchange, t int64) int64 {
	if t%86400 == 0 {
		return t / 86400
	}
	return clockDay(ex, t)
}

// clockDay is the day of the instant t on ex's clock, in days since 1970.
func clockDay(ex sessions.Exchange, t int64) int64 {
	if date := ex.ClockDate(time.Unix(t, 0)); date != "" {
		if d, err := time.Parse(time.DateOnly, date); err == nil {
			return d.Unix() / 86400
		}
	}
	return floorDay(t)
}

func floorDay(t int64) int64 {
	d := t / 86400
	if t%86400 < 0 {
		d--
	}
	return d
}

// factorsOf works out each dividend's ratio from days, the symbol's daily bars as they traded, oldest first:
// (close - amount) / close of the last day before the ex-date. Two dividends of one day are one amount. A
// dividend before the first day has no close to go by and is left out, as is one that isn't less than the
// close. Splits are left out too: the bars come adjusted for them.
func factorsOf(ex sessions.Exchange, days []series.Candle, divs []market.ChartEvent) divFactors {
	amounts := map[int64]float64{}
	for _, d := range divs {
		if d.Kind == market.DividendEvent && d.Value > 0 {
			amounts[exDay(ex, d.Time)] += d.Value
		}
	}
	var out divFactors
	for day, amount := range amounts {
		// The last bar of a day before the ex-date.
		i, _ := slices.BinarySearchFunc(days, day, func(b series.Candle, day int64) int { return int(floorDay(b.Time) - day) })
		if i == 0 {
			continue
		}
		if c := days[i-1].Close; c > amount {
			out = append(out, divStep{day, (c - amount) / c})
		}
	}
	slices.SortFunc(out, func(a, b divStep) int { return int(a.day - b.day) })
	for i := len(out) - 2; i >= 0; i-- {
		out[i].cum *= out[i+1].cum
	}
	return out
}

// before is what the prices of a bar of day are multiplied by: the ratios of the dividends after that day.
func (f divFactors) before(day int64) float64 {
	i, _ := slices.BinarySearchFunc(f, day+1, func(s divStep, day int64) int { return int(s.day - day) })
	if i == len(f) {
		return 1
	}
	return f[i].cum
}

// apply is bars with their prices adjusted, in a slice of its own. daily is whether the bars are a day's or
// longer, stamped with their date; bars within the day have the date of ex's clock.
func (f divFactors) apply(ex sessions.Exchange, bars []series.Candle, daily bool) []series.Candle {
	out := slices.Clone(bars)
	if len(f) == 0 {
		return out
	}
	for i := range out {
		b := &out[i]
		day := floorDay(b.Time)
		if !daily {
			day = clockDay(ex, b.Time)
		}
		if k := f.before(day); k != 1 {
			b.Open, b.High, b.Low, b.Close = b.Open*k, b.High*k, b.Low*k, b.Close*k
		}
	}
	return out
}

// adjust is daily bars back-adjusted for divs, a symbol's dividends and splits: each bar before a dividend's
// ex-date has its prices times that dividend's ratio, which comes from the close before the ex-date among
// bars. The result is a new slice.
func adjust(bars []series.Candle, divs []market.ChartEvent) []series.Candle {
	return factorsOf(sessions.Exchange{}, bars, divs).apply(sessions.Exchange{}, bars, true)
}

// divBook is the ratios of the symbols whose charts were adjusted, kept for adjKeep, and the symbols whose
// dividends couldn't be loaded, with the sources asked in plain words, kept until ADJ asks again (a click, or
// the setting turned off and on). Loads use it on their own goroutines.
type divBook struct {
	mu     sync.Mutex
	of     map[string]divKept
	failed map[string]string
}

// failure is the sources asked for symbol's dividends when they couldn't be loaded, "" when they weren't.
func (b *divBook) failure(symbol string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.failed[symbol]
}

// fail records that symbol's dividends couldn't be loaded, and why.
func (b *divBook) fail(symbol, why string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failed == nil {
		b.failed = map[string]string{}
	}
	b.failed[symbol] = why
}

// forget lets symbol's dividends be asked for again.
func (b *divBook) forget(symbol string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.failed, symbol)
}

// forgetFailures lets every symbol's dividends be asked for again.
func (b *divBook) forgetFailures() {
	b.mu.Lock()
	defer b.mu.Unlock()
	clear(b.failed)
}

type divKept struct {
	f  divFactors
	at time.Time
	// short: worked out from days short of older ones that didn't load (series.Chart.Short). They are kept
	// adjShortKeep only, so that the pages of a replay or a compare meanwhile don't each ask for the days
	// again, and the chart's own retry (hist_more.go) works them out anew.
	short bool
}

// kept is symbol's ratios, when they were worked out.
func (b *divBook) kept(symbol string) (divKept, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k, ok := b.of[symbol]
	return k, ok
}

// factors is symbol's ratios, from the book or from its dividends and its days, which are asked for as they
// traded, and whether those days were short of older ones that didn't load (divKept.short). Two loads that
// ask at once may both ask the sources, which share the answer themselves.
func (s *Shell) factors(ctx context.Context, symbol string) (divFactors, bool, error) {
	book := &s.barsSet.divs
	k, ok := book.kept(symbol)
	keep := adjKeep
	if k.short {
		keep = adjShortKeep
	}
	if ok && s.cfg.Now().Sub(k.at) < keep {
		return k.f, k.short, nil
	}
	divs, err := s.cfg.Market.Dividends(ctx, symbol)
	if err != nil {
		if ok && ctx.Err() == nil {
			return k.f, k.short, nil // the ratios worked out before stay, so that a later page meets the bars beside it
		}
		return nil, false, err
	}
	var f divFactors
	short := false
	if slices.ContainsFunc(divs, func(d market.ChartEvent) bool { return d.Kind == market.DividendEvent && d.Value > 0 }) {
		ch, err := s.cfg.Data.Candles(ctx, symbol, "1D", adjDailyBars)
		if err != nil {
			return nil, false, err
		}
		days, _ := cleanBars(slices.Clone(ch.Candles))
		f = factorsOf(sessions.For(symbol), days, divs)
		short = ch.Short
	}
	book.mu.Lock()
	if book.of == nil {
		book.of = map[string]divKept{}
	}
	book.of[symbol] = divKept{f, s.cfg.Now(), short}
	book.mu.Unlock()
	return f, short, nil
}

// adjusted is bars of symbol on tf adjusted for its dividends, in a slice of its own. Without the dividends
// they are as they traded, and the book records why, which ADJ's tooltip says: ADJ is then unlit for the
// symbol, and its later pages aren't adjusted either, until ADJ asks again.
//
// short is whether the ratios came from days short of older ones that didn't load: bars before those days lack
// the ratios of the dividends there, so the caller's chart is short too (series.Chart.Short) and is asked for
// again (hist_more.go).
func (s *Shell) adjusted(ctx context.Context, symbol, tf string, bars []series.Candle) (_ []series.Candle, short bool, _ error) {
	book := &s.barsSet.divs
	if book.failure(symbol) != "" {
		return slices.Clone(bars), false, nil
	}
	f, short, err := s.factors(ctx, symbol)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, err
		}
		book.fail(symbol, plainFailure(err))
		return slices.Clone(bars), false, nil
	}
	return f.apply(sessions.For(symbol), bars, !series.IsIntraday(tf)), short, nil
}

// plainFailure is why a symbol's dividends couldn't be loaded, in plain words: the sources asked and how each
// went (the providers' plainWhy), as the failed load's card has them. An error that names no source is said
// in its own words.
func plainFailure(err error) string {
	if tried := series.TriedOf(err); len(tried) > 0 {
		return pages.TriedText(tried)
	}
	return err.Error()
}

// adjustLive is a feed's bars of symbol on tf as the chart has them: adjusted when its bars are, by the ratios
// its load worked out. It asks nobody: a frame calls it.
func (s *Shell) adjustLive(symbol, tf string, bars []series.Candle) []series.Candle {
	if !s.barsSet.adj.Load() || !s.optsFor(symbol, tf).adj {
		return bars
	}
	k, ok := s.barsSet.divs.kept(symbol)
	if !ok || len(k.f) == 0 {
		return bars
	}
	return k.f.apply(sessions.For(symbol), bars, true)
}

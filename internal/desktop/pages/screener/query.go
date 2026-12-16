// Package screener is the screener's page: tradingview.com's stock, ETF and crypto-pair screeners at
// /screener/, /screener/etf/ and /screener/crypto-pairs/, a tab of the desktop's window, an address under
// /app in the browser, and what the rail's Screeners button shows in the overlay panel (measurements 32.5
// and 32.9; stage 4's overview, decision 17). It keeps a screen (the market, the filter pills, the column
// set and the sort) as its state, asks market.Source for a page of rows at a time as the table scrolls,
// and saves screens in the state's "screens".
package screener

import (
	"encoding/json"
	"slices"

	"tradecraft/internal/market"
)

// The markets as market.ScreenQuery names them.
const (
	mktUS     = "us"
	mktETF    = "us-etf"
	mktIndia  = "india"
	mktCrypto = "crypto-pairs"
)

// The column sets, which are tabs on the page and one dropdown in the overlay (32.5, 32.9). TradingView has
// ten more (Performance, Valuation, Dividends, the statements): no free source fills a column of theirs, so
// they aren't shown.
const (
	tabOverview   = "overview"
	tabTechnicals = "technicals"
)

// scrTab is a column set.
type scrTab struct {
	ID, Name string
	Columns  []string
}

// scrBase is the columns each market's sources fill, in the order of TradingView's Overview: Symbol comes
// first and isn't a column of the query. A source that fills fewer says so by the columns of its answer,
// which the page goes by (page.lacking).
var scrBase = map[string][]string{
	mktUS:     {"close", "change", "volume", "market_cap", "sector"},
	mktETF:    {"close", "change", "volume"},
	mktIndia:  {"close", "change", "volume", "sector"},
	mktCrypto: {"close", "change", "volume"},
}

// scrMore is what a market's sources fill beside its Overview: columns a filter or a sort may name.
var scrMore = map[string][]string{mktUS: {"industry"}}

// scrTechnical is the Technicals set after the price: the columns the host works out from stored daily bars
// (providers.technicalColumns), without the distances to the averages, which are filters.
var scrTechnical = []string{"rating", "rsi", "macd", "macd_signal", "sma20", "sma50", "sma200", "ema20", "ema50", "ema200"}

// scrDistances are the technical columns that only filters use: the price's distance to an average, in percent.
var scrDistances = []string{"sma20_dist", "sma50_dist", "sma200_dist", "ema20_dist", "ema50_dist", "ema200_dist"}

// scrKnownMarket is whether this version has the market.
func scrKnownMarket(mkt string) bool { _, ok := scrBase[mkt]; return ok }

// scrFills is whether a source of the market fills the column.
func scrFills(mkt, column string) bool {
	return slices.Contains(scrBase[mkt], column) || slices.Contains(scrMore[mkt], column) ||
		scrKnownMarket(mkt) && (slices.Contains(scrTechnical, column) || slices.Contains(scrDistances, column))
}

// tabsOf is the market's column sets.
func tabsOf(mkt string) []scrTab {
	if !scrKnownMarket(mkt) {
		return nil
	}
	return []scrTab{
		{tabOverview, "Overview", slices.Clone(scrBase[mkt])},
		{tabTechnicals, "Technicals", append([]string{"close"}, scrTechnical...)},
	}
}

// screen is a screen: what the page asks its market for, with the name and the id it is saved under.
type screen struct {
	ID, Name, Market string
	Filters          []market.ScreenFilter
	Columns          []string
	Tab, Sort        string
	Desc             bool
	// Extra is the keys of a saved screen that this version doesn't know, kept as they were saved.
	Extra map[string]json.RawMessage

	// filterExtra is the same for each of Filters, by its index; nil for a filter without any.
	filterExtra []map[string]json.RawMessage
}

// The default screens' names: tradingview.com's "All stocks", and ours beside it (P).
var scrDefaultNames = map[string]string{mktUS: "All stocks", mktETF: "All ETFs", mktIndia: "All stocks", mktCrypto: "All pairs"}

// defaultScreen is the market's screen as the page opens: TradingView's Overview columns, those a source of
// the market fills, no filter, and the source's own order (the largest market cap first, else the largest volume).
func defaultScreen(mkt string) screen {
	if !scrKnownMarket(mkt) {
		mkt = mktUS
	}
	return screen{Name: scrDefaultNames[mkt], Market: mkt, Tab: tabOverview, Columns: slices.Clone(scrBase[mkt])}
}

// shownTab is the tab the screen shows: its own, or Overview for one this version doesn't have.
func (s screen) shownTab() string {
	for _, t := range tabsOf(s.Market) {
		if t.ID == s.Tab {
			return t.ID
		}
	}
	return tabOverview
}

// setTab shows another column set. The columns this version doesn't know stay after the set's own, as they
// were saved. A tab this version doesn't have changes nothing.
func (s *screen) setTab(id string) {
	for _, t := range tabsOf(s.Market) {
		if t.ID != id {
			continue
		}
		cols := slices.Clone(t.Columns)
		for _, c := range s.Columns {
			if !scrFills(s.Market, c) && !slices.Contains(cols, c) {
				cols = append(cols, c)
			}
		}
		s.Tab, s.Columns = id, cols
		return
	}
}

// usable is whether the market can be asked for the filter: a custom condition, or a column it fills.
func (s screen) usable(f market.ScreenFilter) bool {
	return len(f.Rules) > 0 || scrFills(s.Market, f.Column)
}

// query is the screen as its market is asked, for limit rows from offset: without the columns, the filters
// and the sort that the market doesn't fill, which the screen keeps for where it was saved.
func (s screen) query(offset, limit int) market.ScreenQuery {
	q := market.ScreenQuery{Market: s.Market, Desc: s.Desc, Offset: offset, Limit: limit}
	for _, c := range s.Columns {
		if scrFills(s.Market, c) && !slices.Contains(q.Columns, c) {
			q.Columns = append(q.Columns, c)
		}
	}
	for _, f := range s.Filters {
		if s.usable(f) {
			q.Filters = append(q.Filters, f)
		}
	}
	if scrFills(s.Market, s.Sort) {
		q.Sort = s.Sort
	} else {
		q.Desc = false
	}
	return q
}

// addFilter adds a filter after the others.
func (s *screen) addFilter(f market.ScreenFilter) {
	s.fitExtra()
	s.Filters = append(s.Filters, f)
	s.filterExtra = append(s.filterExtra, nil)
}

// setFilter puts f in the place of filter i, which keeps the keys it was saved with.
func (s *screen) setFilter(i int, f market.ScreenFilter) {
	if i >= 0 && i < len(s.Filters) {
		s.Filters[i] = f
	}
}

// removeFilter takes filter i away.
func (s *screen) removeFilter(i int) {
	if i < 0 || i >= len(s.Filters) {
		return
	}
	s.fitExtra()
	s.Filters = slices.Delete(s.Filters, i, i+1)
	s.filterExtra = slices.Delete(s.filterExtra, i, i+1)
}

// clearFilters takes away every filter the page shows; those it can't show stay as they were saved.
func (s *screen) clearFilters() {
	for i := len(s.Filters) - 1; i >= 0; i-- {
		if s.usable(s.Filters[i]) {
			s.removeFilter(i)
		}
	}
}

// fitExtra makes filterExtra as long as Filters.
func (s *screen) fitExtra() {
	for len(s.filterExtra) < len(s.Filters) {
		s.filterExtra = append(s.filterExtra, nil)
	}
	s.filterExtra = s.filterExtra[:len(s.Filters)]
}

// filterAt is the index of the first filter on the column, or of the first custom condition for "", and
// whether there is one.
func (s screen) filterAt(column string) (int, bool) {
	for i, f := range s.Filters {
		if column == "" && len(f.Rules) > 0 || column != "" && len(f.Rules) == 0 && f.Column == column {
			return i, true
		}
	}
	return -1, false
}

// clone is a copy that shares nothing with s that a change of either would show in the other.
func (s screen) clone() screen {
	s.Filters, s.Columns = slices.Clone(s.Filters), slices.Clone(s.Columns)
	s.filterExtra = slices.Clone(s.filterExtra)
	return s
}

// same is whether s and o ask for the same and are saved the same.
func (s screen) same(o screen) bool {
	return string(s.marshal()) == string(o.marshal())
}

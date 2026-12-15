package shell

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// What a page's address asks for, and what the page is told for its title (measurements file, section 28). The
// desktop app has no Initial and no OnTitle, and for it the functions here return at once.

// titleEvery is how often the title changes with the price, at most. On tradingview.com it did every 0.4
// to 2 s.
const titleEvery = time.Second

// openInitialLayout binds the shell to the layout that Config.Initial names, and opens it, in one update of
// layoutId: the page at /app/chart/<id>/. One the state doesn't have leaves the shell on the open layout, whose
// address the page is then told, with a toast once the first load has ended.
func (s *Shell) openInitialLayout() {
	id := s.cfg.Initial.Layout
	s.book.told = layoutPath(id)
	if id == "" {
		return
	}
	var has, open bool
	s.cfg.State.View(func(st *state.State) {
		_, has = st.Layouts.Get(id)
		o, _ := st.OpenLayoutID()
		open = o == id
	})
	if !has {
		s.badLayout = "The layout in the page's address isn't here, so the one opened last is shown."
		return
	}
	s.layoutID = id
	if open {
		return
	}
	now := s.cfg.Now()
	s.cfg.State.Update(Origin, func(st *state.State) { layouts.SetOpen(st, id, now) })
}

// layoutPath is the page's address for layout id: /app/chart/<id>/, TradingView's /chart/<id>/ under /app
// (decision 24), and /app/ for none.
func layoutPath(id string) string {
	if id == "" {
		return "/app/"
	}
	return "/app/chart/" + id + "/"
}

// tellAddress tells Config.OnAddress the address of the layout the shell shows, when it isn't the one told
// last or the one the page was opened at.
func (s *Shell) tellAddress() {
	path := layoutPath(s.layoutID)
	if s.cfg.OnAddress == nil || path == s.book.told {
		return
	}
	s.book.told = path
	s.cfg.OnAddress(path)
}

// openInitial puts what Config.Initial asks for in the state, before the first load, so that only that chart
// is loaded. A symbol is taken as one typed in symbol search is. What the state has already isn't written,
// and an interval that isn't one is ignored, with a toast once the first load has ended: until then a page
// shows its loading screen.
func (s *Shell) openInitial() {
	if s.cfg.Initial.Symbol == "" && s.cfg.Initial.TF == "" {
		return
	}
	sym, tf := strings.ToUpper(strings.TrimSpace(s.cfg.Initial.Symbol)), ""
	if raw := strings.TrimSpace(s.cfg.Initial.TF); raw != "" {
		var err error
		if tf, err = normalizeTf(raw); err != nil {
			if r := []rune(raw); len(r) > 20 {
				raw = string(r[:20]) + "…"
			}
			s.badInitial = "The page's address has an interval that isn't one: " + raw
		}
	}
	var v view
	s.cfg.State.View(func(st *state.State) { v = activeView(st, s.layoutID) })
	if sym == v.Symbol {
		sym = ""
	}
	if tf == v.TF {
		tf = ""
	}
	if sym == "" && tf == "" {
		return
	}
	s.change(func(_ *state.State, p *state.Pane) {
		if sym != "" {
			putSymbol(p, sym)
		}
		if tf != "" {
			p.TF = &tf
		}
	})
}

// toldTitle is what Config.OnTitle was told last. The frames use it, and the live feed's goroutine while the
// window can't be seen.
type toldTitle struct {
	mu     sync.Mutex
	symbol string
	// last is the price in the title and before the one that the day's change counts from; NaN for none.
	last, before float64
	title        string
	at           time.Time
	// fed is the last bar's close, as the last frame or tellHidden had it, and decimals how many the chart's
	// prices have, as of the last frame.
	fed      float64
	decimals int
	// name is the layout's name, which goes where tradingview.com's title has it, and toldName the one in the
	// title told last.
	name, toldName string
}

// tellTitle tells OnTitle the title of the chart on screen when it isn't what it was told last. A title in
// which only the numbers changed waits until titleEvery has passed since the last call: due is then when the
// window should have a frame for it, and zero otherwise.
//
// The price is the latest of the symbol's quotes and of what the chart's feed has changed, since the symbol is
// on the chart with bars. Before either, it is the last bar's close, and the title has no change: an older quote
// or price may be from an hour ago. A quote's price isn't given up for the bars' of another interval, or for a
// bar with the same close: after a market's close a quote goes on, with a change that counts from that close,
// and the close with that change would say that nothing has changed.
func (s *Shell) tellTitle(now time.Time) (due time.Time) {
	if s.cfg.OnTitle == nil && s.cfg.OnTab == nil {
		return time.Time{}
	}
	before, fed, decimals := math.NaN(), math.NaN(), 0
	d, p := s.chart.Data(), &s.titlePrice
	bars := d != nil && d.Symbol == s.shown.Symbol && len(d.Bars) > 0
	if bars {
		fed, decimals = d.Bars[len(d.Bars)-1].Close, s.chart.Decimals()
	}
	if !bars || p.symbol != d.Symbol {
		*p = titlePrice{symbol: s.shown.Symbol, price: math.NaN()}
	} else if p.live && fed != p.close {
		p.price = fed
	}
	p.close, p.live = fed, false
	if q, ok := s.quoteForTitle(s.shown.Symbol, bars); ok && q != p.quote {
		if p.quote, p.price = q, math.NaN(); q != nil {
			p.price = q.price
		}
	}
	last := p.price
	if math.IsNaN(last) {
		last = fed
	}
	if p.quote != nil {
		before = p.quote.price / (1 + p.quote.pct/100)
	}
	t := &s.told
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fed, t.decimals = fed, decimals
	t.name = titleName(s.book.open)
	return t.tell(s.titleSink(), now, s.shown.Symbol, last, before)
}

// tellHidden keeps the title current in a window that can't be seen, which draws no frames: last is the price
// that the live feed of symbol has just brought, on its goroutine, which changes nothing when it is the one
// told before. One that comes within a second of the last title is left to the feed's next message, which has
// it again when nothing was traded since.
// tradingview.com's title goes on in a hidden tab too.
func (s *Shell) tellHidden(symbol string, last float64) {
	if s.cfg.OnTitle == nil && s.cfg.OnTab == nil || s.cfg.Visible == nil || s.cfg.Visible() || math.IsNaN(last) || math.IsInf(last, 0) {
		return
	}
	t := &s.told
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.symbol == symbol && last != t.fed && t.tell(s.titleSink(), s.cfg.Now(), symbol, last, t.before).IsZero() {
		t.fed = last
	}
}

// tell is tellTitle with what the chart has. The caller holds mu.
func (t *toldTitle) tell(on func(title string, p TabTitle), now time.Time, symbol string, last, before float64) (due time.Time) {
	if symbol == t.symbol && t.name == t.toldName {
		if sameNumber(last, t.last) && sameNumber(before, t.before) {
			return time.Time{}
		}
		if next := t.at.Add(titleEvery); !math.IsNaN(t.last) && now.Before(next) {
			return next
		}
	}
	title := titleNamed(symbol, t.decimals, last, before, t.name)
	same := title == t.title
	t.symbol, t.last, t.before, t.title, t.toldName = symbol, last, before, title, t.name
	if same {
		return time.Time{}
	}
	t.at = now
	on(title, tabTitleOf(symbol, t.decimals, last, before))
	return time.Time{}
}

// titleSink is what a changed title is told to: Config.OnTitle with the title, and Config.OnTab with its parts.
func (s *Shell) titleSink() func(string, TabTitle) {
	return func(title string, p TabTitle) {
		if s.cfg.OnTitle != nil {
			s.cfg.OnTitle(title)
		}
		if s.cfg.OnTab != nil {
			s.cfg.OnTab(p)
		}
	}
}

// TabTitle is what a desktop tab shows of its chart besides the layout's name: the symbol, and, once there is
// a price, the price, the change in percent and its direction (-1 down, 1 up, 0 none), each already written
// as the title writes it. The price and the change are empty before there is one.
type TabTitle struct {
	Symbol, Price, Change string
	Dir                   int
}

// tabTitleOf is titleNamed's parts: the same numbers, written the same way.
func tabTitleOf(symbol string, decimals int, last, before float64) TabTitle {
	p := TabTitle{Symbol: ticker(symbol)}
	if math.IsNaN(last) {
		return p
	}
	p.Price = signed(scale.Conv{Fixed: true, Decimals: decimals}.PriceLabel(last))
	if pct := math.Round((last/before-1)*1e4) / 1e2; !math.IsNaN(pct) && !math.IsInf(pct, 0) {
		p.Change = strconv.FormatFloat(math.Abs(pct), 'f', -1, 64) + "%"
		switch {
		case pct > 0:
			p.Dir = 1
		case pct < 0:
			p.Dir = -1
		}
	}
	return p
}

// titleOf is the title of a page that shows symbol: tradingview.com's, "BTCUSDT 47,447.47 ▲ +0.04%", with
// TradeCraft's name where that has the layout's. The change is the day's, in at most 2 decimals; one of 0 has
// no arrow. last is the last price, which is written with that many decimals, as the chart's axis writes it, and
// before the one the change counts from, each NaN for none: without a price the title is the symbol alone.
func titleOf(symbol string, decimals int, last, before float64) string {
	return titleNamed(symbol, decimals, last, before, appName)
}

// appName is what the title has where tradingview.com's has the layout's name, for an Unnamed layout.
const appName = "TradeCraft"

// titleName is the name in the title of a page that shows layout o: its own, or appName for an Unnamed one.
func titleName(o layouts.Open) string {
	if o.Named {
		return o.Name
	}
	return appName
}

// titleNamed is titleOf with name, the layout's, in the place of TradeCraft's.
func titleNamed(symbol string, decimals int, last, before float64, name string) string {
	title := ticker(symbol)
	if math.IsNaN(last) {
		return title
	}
	title += " " + signed(scale.Conv{Fixed: true, Decimals: decimals}.PriceLabel(last))
	if pct := math.Round((last/before-1)*1e4) / 1e2; !math.IsNaN(pct) && !math.IsInf(pct, 0) {
		number := strconv.FormatFloat(math.Abs(pct), 'f', -1, 64) + "%"
		switch {
		case pct > 0:
			title += " ▲ +" + number
		case pct < 0:
			title += " ▼ −" + number
		default:
			title += " " + number
		}
	}
	return title + " " + name
}

// titlePrice is what the title's price and change are made of. It is for one symbol, from when the chart has bars
// of it until it hasn't or has another's. It is the UI thread's.
type titlePrice struct {
	symbol string
	price  float64  // of the latest quote or live bar, NaN before there is one
	quote  *wlQuote // the latest that a request brought, nil for none
	close  float64  // the last bar's, as of the last frame
	live   bool     // the feed or a reload has changed the bars since
}

// titleQuote is the quote of the chart's symbol for the title, which has the day's change. It has requests of
// its own, so that a symbol that a source doesn't know, or is slow to answer for, changes nothing in the
// watchlist: Binance refuses a whole request for one unknown symbol.
type titleQuote struct {
	feed   quoteFeed
	quotes map[string]*wlQuote // of the one symbol, nil before its first
}

// quoteForTitle is the quote of sym, the chart's symbol, nil when it has none: the watchlist's when the panel has
// a row of it, which is asked for anyway, and otherwise the one that is asked for here. ok is false while no
// request has an answer about it. wanted is whether the chart has bars: without any the title has no change,
// and nothing is asked for.
func (s *Shell) quoteForTitle(sym string, wanted bool) (q *wlQuote, ok bool) {
	t, wl := &s.titleQuote, &s.watchlist
	if !wanted || !s.regions.side.Empty() && slices.Contains(wl.syms, sym) {
		t.feed.stop()
		t.quotes = nil
		return wl.quotes[sym], wanted && wl.feed.fresh(sym)
	}
	if t.feed.running && t.feed.ask.syms[0] != sym { // not show's new symbols: they wait for a request that hangs
		t.feed.stop()
		t.quotes = nil
	}
	if q, ok := t.feed.take(); ok {
		t.quotes = q
	}
	one := []string{sym}
	t.feed.show(one, one, t.quotes)
	return t.quotes[sym], t.feed.fresh(sym)
}

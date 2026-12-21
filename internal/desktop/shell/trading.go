package shell

import (
	"cmp"
	"context"
	"image"
	"maps"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// Paper trading in the shell (overview, decisions 3, 11 and 12). The account is the server's engine's
// (Config.Trading): the shell keeps the account it was last told and draws from it, and every action is a
// call of TradingData, never a fill of its own. A placed order shows as working once the engine's answer has
// it. Answers and changes arrive on other goroutines: they go into an inbox under a mutex and the next
// frame takes them, as the alerts' do. A hidden tab's inbox fills and asks for no frame.
//
// The account is the process's and every tab's shell hears of each change (TradingData.Changed). The panel,
// the ticket and the chart's lines are each shell's own.

// The names. Trade and Paper Trading are TradingView's; the sentences are TradeCraft's.
const (
	tradeLabel     = "Trade"
	tradeTip       = "Open the Trading panel"
	tradingTab     = "trading" // the bottom panel's tab
	tradingTabName = "Trading Panel"
	paperName      = "Paper Trading"
)

// The Trade button (measurements 2): an outlined pill 60.8 × 28, 5 under the header's top, its corners 14 and
// its line 1. The room at its sides is the header's own (P).
const (
	tradePillW   = 61
	tradePillH   = 28
	tradePillTop = 5
	tradeSide    = 8
)

// pmBooksLast is how long a bid and ask are used after they came, two of their refreshes; pmBookNear how far
// their middle may be from the last price, as a part of it.
const (
	pmBooksLast = 2 * tradingQuoteEvery
	pmBookNear  = 0.01
)

// tradingQuoteEvery is how often the panel asks for the prices of the positions that no chart shows (P: the
// watchlist's own pace).
const tradingQuoteEvery = 5 * time.Second

// commissionSetter is a TradingData that also takes TradingView's Commission Settings. The frame's
// interface has no method for it, so the shell asks whether the binary's account has one.
type commissionSetter interface {
	SetCommission(ctx context.Context, c *paper.Commission) (paper.Account, error)
}

// tradingState is what a shell keeps of paper trading.
type tradingState struct {
	acct   paper.Account
	loaded bool   // the account was answered once
	rev    uint64 // counts the account's changes, for what is made of it

	mu      sync.Mutex
	inbox   []func(s *Shell)
	pending atomic.Int32
	// shows is whether the account is on screen (the panel or the ticket), for a goroutine to read: an
	// answer that changes nothing on screen wakes no window.
	shows  atomic.Bool
	ctx    context.Context
	cancel context.CancelFunc

	button kit.Area        // the header's
	pill   image.Rectangle // where the pill was drawn last, in px of the window

	// quotes is the last prices of the positions' symbols that no chart of the shell shows, asked for
	// while the panel shows; quotesAt is when they were asked for last and quoting whether a request is out.
	quotes map[string]float64
	// ext is, by symbol, the quote of the positions' and the ticket's US stocks outside regular hours and at
	// the open, asked for with quotes: their regular price, the pre- or post-market trade and its session.
	ext      map[string]Quote
	quotesAt time.Time
	quoting  bool
	// books is the bid and ask of the positions' and the ticket's symbols where a source quotes them,
	// asked for as quotes is; booksAt and booking as quotesAt and quoting.
	books   map[string]paper.Price
	booksAt time.Time
	booking bool
	bookAt  map[string]time.Time // when each book came: one older than pmBooksLast is left unused
	// bookDrop is when the legend's buttons alone ask for books and the first one they show goes stale: a
	// frame comes then to drop it for the last price, without asking again (on the Config's clock).
	bookDrop time.Time

	panel  tradingPanel
	ticket orderTicket
	lines  orderLineState
	ol     olState // the dragged line and the confirmations (tradinglines.go)
	tr     trState // the position's and the order's forms (trexits.go)
	bs     buySell
	sect   tradingSection
	exec   executionState
	replay replayTrading
}

// tradingStates is each shell's, as alertStates.
var tradingStates sync.Map // *Shell to *tradingState

// tradingOf is s's paper trading.
func (s *Shell) tradingOf() *tradingState {
	if v, ok := tradingStates.Load(s); ok {
		return v.(*tradingState)
	}
	st := &tradingState{}
	st.ctx, st.cancel = context.WithCancel(context.Background())
	v, _ := tradingStates.LoadOrStore(s, st)
	return v.(*tradingState)
}

func init() {
	addShellInit("trading", func(s *Shell) {
		if !s.hasTrading() {
			return
		}
		st := s.tradingOf()
		s.onClose(func() {
			st.cancel()
			tradingStates.Delete(s)
		})
		s.addHeaderItem(headerItem{
			ID: "trade", Group: afterSettings, Order: 20,
			Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(tradePillW) + 2*gtx.Dp(tradeSide) },
			Layout: s.layoutTradeButton,
		})
		s.onClose(s.cfg.Trading.Changed(func(a paper.Account, ex []paper.Execution) {
			hidden := s.Hidden()
			st.post(s, func(s *Shell) { s.accountChanged(a, ex, hidden) })
		}))
		s.initTradingKeys()
		s.loadAccount()
	})
	addBottomTab(bottomTab{
		ID: tradingTab, Name: tradingTabName, Order: 20,
		Shown:  (*Shell).hasTrading,
		Layout: (*Shell).layoutTradingPanel,
	})
}

// post has fn run in the shell's next frame. A hidden tab's window isn't woken (Config.Wake is the shell's
// own while it is hidden).
func (st *tradingState) post(s *Shell, fn func(s *Shell)) {
	st.mu.Lock()
	st.inbox = append(st.inbox, fn)
	st.mu.Unlock()
	s.cfg.Wake()
}

// askTrading runs req on a goroutine of its own, and then, in the shell's next frame, which it asks for. A
// request of a closed shell is dropped.
func (s *Shell) askTrading(req func(ctx context.Context) func(s *Shell)) {
	s.askTradingQuietly(func(ctx context.Context) (func(*Shell), bool) { return req(ctx), true })
}

// askTradingQuietly is askTrading for a request that says whether its answer is worth a frame: one that
// changes nothing on screen waits for the window's next frame, whenever that is.
func (s *Shell) askTradingQuietly(req func(ctx context.Context) (then func(s *Shell), wake bool)) {
	st := s.tradingOf()
	st.pending.Add(1)
	go func() {
		then, wake := req(st.ctx)
		if st.ctx.Err() == nil && then != nil {
			st.mu.Lock()
			st.inbox = append(st.inbox, then)
			st.mu.Unlock()
		}
		st.pending.Add(-1)
		if wake {
			s.cfg.Wake()
		}
	}()
}

// takeTrading runs what the inbox has, in a frame.
func (s *Shell) takeTrading() {
	st := s.tradingOf()
	st.mu.Lock()
	in := st.inbox
	st.inbox = nil
	st.mu.Unlock()
	for _, fn := range in {
		fn(s)
	}
}

// loadAccount asks for the account. An account with nothing in it, while neither the panel nor the ticket
// shows, changes nothing on screen: a window that has nothing else to draw isn't woken for it.
func (s *Shell) loadAccount() {
	data, shows := s.cfg.Trading, &s.tradingOf().shows
	s.askTradingQuietly(func(ctx context.Context) (func(*Shell), bool) {
		a, err := data.Account(ctx)
		held := 0
		for _, p := range a.Positions {
			if p.Qty != 0 {
				held++
			}
		}
		wake := err == nil && (held+len(a.Orders)+len(a.History) > 0 || shows.Load())
		return func(s *Shell) {
			if err == nil {
				s.setAccount(a)
			}
		}, wake
	})
}

// setAccount takes the account as the engine has it now. An answer can come after a newer change was told
// (a call's answer behind a change's, or a page's two requests crossing): an account of an older revision
// than the one the shell has is left, and so is one without a revision (0) once the shell has one with.
func (s *Shell) setAccount(a paper.Account) {
	st := s.tradingOf()
	if st.loaded && a.Rev() < st.acct.Rev() {
		return
	}
	st.acct, st.loaded = a, true
	st.rev++
}

// accountChanged takes a change that the engine told of: the account, and the fills that made it, which
// the shown tab says in a toast (executions.go).
func (s *Shell) accountChanged(a paper.Account, ex []paper.Execution, hidden bool) {
	s.setAccount(a)
	if len(ex) > 0 {
		s.executionsMade(ex, hidden)
	}
}

// account is the account the shell shows: the live one as the engine last told it.
func (s *Shell) account() paper.Account { return s.tradingOf().acct }

// refusal is why the engine refused something, as a toast and the ticket say it: the engine's words
// without the error's class before them.
func refusal(err error) string {
	text := strings.TrimSpace(err.Error())
	for _, class := range []string{paper.ErrInvalid.Error() + ": ", paper.ErrRejected.Error() + ": "} {
		text = strings.TrimPrefix(text, class)
	}
	if text != "" {
		text = strings.ToUpper(text[:1]) + text[1:]
	}
	return text
}

// tradingCall makes one call of the account and takes its answer: the account as it is afterwards, or the
// refusal, which done is told ("" for none) or, without done, a toast says.
func (s *Shell) tradingCall(call func(ctx context.Context, data TradingData) (paper.Account, error), done func(refused string)) {
	data := s.cfg.Trading
	s.askTrading(func(ctx context.Context) func(*Shell) {
		a, err := call(ctx, data)
		return func(s *Shell) {
			if err != nil {
				s.tradingOf().exec.rejected(s, refusal(err), done)
				return
			}
			s.setAccount(a)
			if done != nil {
				done("")
			}
		}
	})
}

// closePosition closes qty of symbol's position, all of it for 0: one Close.
func (s *Shell) closePosition(symbol string, qty float64) {
	s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) { return d.Close(ctx, symbol, qty) }, nil)
}

// reversePosition turns symbol's position the other way: one Reverse.
func (s *Shell) reversePosition(symbol string) {
	s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) { return d.Reverse(ctx, symbol) }, nil)
}

// cancelOrder cancels the working order: one Cancel.
func (s *Shell) cancelOrder(id string) {
	s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) { return d.Cancel(ctx, id) }, nil)
}

// modifyOrder changes the working order to what o sets: one Modify.
func (s *Shell) modifyOrder(id string, o paper.Order, done func(refused string)) {
	s.tradingCall(func(ctx context.Context, d TradingData) (paper.Account, error) { return d.Modify(ctx, id, o) }, done)
}

// tradingPrice is symbol's last price as the shell knows it: a chart's or a quote's (Shell.price), else the
// last close of a chart that shows it, else the one the panel asked for.
func (s *Shell) tradingPrice(symbol string) (float64, bool) {
	p, ok := s.price(symbol)
	if sp, has := s.sessionPrice(symbol, p, ok); has {
		return sp, true
	}
	if ok && p > 0 {
		return p, true
	}
	// A chart that shows it and has had no live bar yet: its last bar's close. That is the series' last bar,
	// not the replay's cut, also while the chart replays: this is the live account's price, and a replay's is
	// replayPrice.
	for _, sl := range s.slots {
		if d := sl.chart.Data(); sl.shown.Symbol == symbol && d != nil && d.Symbol == symbol && len(d.Bars) > 0 {
			return d.Bars[len(d.Bars)-1].Close, true
		}
	}
	p, ok = s.tradingOf().quotes[symbol]
	return p, ok && p > 0
}

// tickQuote is symbol's quote as the paper account's price needs it: the regular price, the pre- or
// post-market trade and its session, and the source that served it, from the watchlist's rows or else the
// Trading panel's own quotes. ok is false when neither has answered for it.
func (s *Shell) tickQuote(symbol string) (q sessionQuote, ok bool) {
	if w := s.watchlist.quotes[symbol]; w != nil {
		return sessionQuote{w.price, w.ext, w.session, w.fresh.Source}, true
	}
	if w, has := s.tradingOf().ext[symbol]; has {
		return sessionQuote{w.Price, w.ExtPrice, w.Session, w.Fresh.Source}, true
	}
	return sessionQuote{}, false
}

// sessionQuote is tickQuote's answer.
type sessionQuote struct {
	reg, ext float64
	session  string // "pre" or "post" while the quote's trade is of those hours
	source   string // the source that served it: the engine asks only Nasdaq for the session's trade
}

// nasdaq is whether the quote is Nasdaq's, the source the engine asks for the session's trade
// (providers.SessionTrade): another's says nothing of whether the engine finds one.
func (q sessionQuote) nasdaq() bool { return q.source == "Nasdaq" }

// sessionPrice is the price a US stock's paper market order fills at where the chart's live price isn't it,
// as the engine has it (engine.priceOf): in the pre- and post-market the extended-hours trade, and at the open
// before the session's first bar the quote's trade, the pre-market one while Nasdaq still says so. p is the
// live price there is (ok). has is false where the live price is the one.
func (s *Shell) sessionPrice(symbol string, p float64, ok bool) (float64, bool) {
	q, quoted := s.tickQuote(symbol)
	if !quoted {
		return 0, false
	}
	switch {
	case s.extSession(symbol):
		// A chart with extended hours has a newer trade of its own than the quote's.
		return q.ext, q.ext > 0 && (!ok || p == q.reg)
	case s.beforeFirstBar(symbol):
		if q.session == "pre" && q.ext > 0 {
			return q.ext, true
		}
		return q.reg, q.session == "" && q.reg > 0
	}
	return 0, false
}

// beforeFirstBar is whether a US stock's regular session is open and has no trade yet as the shell can tell:
// the 1m feed's last bar is the session before's until the first one comes (engine.beforeOpen). An intraday
// chart that shows it says so by its last bar's time, a daily one by its last bar's date. Without one (a
// weekly chart, or no chart) it is the session's first firstBarWithin, or longer while the quote still says
// the pre-market: a liquid stock trades in its first seconds, and the ticket isn't kept on the quote's
// 5-second price all session.
func (s *Shell) beforeFirstBar(symbol string) bool {
	ex := sessions.For(symbol)
	now := s.cfg.Now()
	if !ex.ExtendedHours() || ex.StatusAt(now).State != sessions.Open {
		return false
	}
	day, ok := ex.DayAt(now)
	if !ok {
		return false
	}
	decided, before := false, false
	for _, sl := range s.slots {
		d := sl.chart.Data()
		if sl.shown.Symbol != symbol || d == nil || d.Symbol != symbol || len(d.Bars) == 0 {
			continue
		}
		tf, err := series.ParseTf(sl.shown.TF)
		if err != nil {
			continue
		}
		last := d.Bars[len(d.Bars)-1].Time
		var traded bool
		switch {
		case tf.Seconds < 86400:
			traded = last*1000 >= day.Open.UnixMilli()
		case tf.Seconds == 86400:
			// A daily bar is stamped with its date, at midnight UTC or at the open: the same date either way.
			traded = time.Unix(last, 0).In(day.Open.Location()).Format("2006-01-02") == day.Date ||
				time.Unix(last, 0).UTC().Format("2006-01-02") == day.Date
		default:
			continue // a week's or a month's bar has the days before today's in it
		}
		if traded {
			return false
		}
		decided, before = true, true
	}
	if decided {
		return before
	}
	if now.Sub(day.Open) < firstBarWithin {
		return true
	}
	q, quoted := s.tickQuote(symbol)
	return quoted && q.session == "pre"
}

// firstBarWithin is how long after the open beforeFirstBar holds without a chart that tells.
const firstBarWithin = 2 * time.Minute

// extSession is whether symbol's market is in its pre- or post-market hours by the session tables: a US
// stock's paper market order then fills at the extended-hours trade (engine.priceOf).
func (s *Shell) extSession(symbol string) bool {
	ex := sessions.For(symbol)
	if !ex.ExtendedHours() {
		return false
	}
	st := ex.StatusAt(s.cfg.Now()).State
	return st == sessions.PreMarket || st == sessions.PostMarket
}

// marketShut is whether symbol's market is closed (overnight, a weekend, a holiday) for a US stock, whose
// paper orders then wait for the next session (paper.Price.Waits).
func (s *Shell) marketShut(symbol string) bool {
	ex := sessions.For(symbol)
	if !ex.ExtendedHours() {
		return false
	}
	st := ex.StatusAt(s.cfg.Now()).State
	return st == sessions.Closed || st == sessions.Holiday
}

// accountSums is the account's summary (decision 12, measurements 50.3): the balance is the starting balance
// and everything realized, fees taken off; the equity adds what the open positions gain or lose at their
// marks; the account margin is what they hold and the available funds the equity less it. All are in the
// account's currency, US dollars; Other is what can't be, for want of a rate, by currency.
type accountSums struct {
	Balance, Equity, Realized, Unrealized, Margin, Available float64
	Buffer                                                   float64 // TradingView's Margin buffer, in percent
	Currency                                                 string
	Other                                                    map[string]float64
}

// pmMarkFunc is the price a position of qty in a symbol is valued at, and whether there is one.
type pmMarkFunc func(symbol string, qty float64) (float64, bool)

// pmLastMark is price as a pmMarkFunc: every position at the last price.
func pmLastMark(price func(string) (float64, bool)) pmMarkFunc {
	return func(sym string, _ float64) (float64, bool) { return price(sym) }
}

// sumsOf is a's summary at the marks mark gives; a position without one counts at its average price.
func sumsOf(a *paper.Account, mark pmMarkFunc) accountSums {
	sm := a.Summary(mark)
	sum := accountSums{Balance: sm.Balance, Equity: sm.Equity, Realized: sm.Realized, Unrealized: sm.Unrealized,
		Margin: sm.Margin, Available: sm.Available, Buffer: sm.Buffer, Currency: sm.Currency, Other: sm.Other}
	// What float arithmetic leaves of a round number.
	for _, v := range []*float64{&sum.Balance, &sum.Equity, &sum.Realized, &sum.Unrealized, &sum.Margin, &sum.Available} {
		*v = round8(*v)
	}
	return sum
}

// accountSummary is the live account's summary.
func (s *Shell) accountSummary() accountSums {
	a := s.account()
	return sumsOf(&a, s.pmMark)
}

// pmQuote is symbol's price as the shell knows it: its last price, with the bid and ask that a source
// quoted last.
func (s *Shell) pmQuote(symbol string) (paper.Price, bool) {
	last, ok := s.tradingPrice(symbol)
	px := paper.Price{Last: last}
	// A book is used while it is fresh, and while it is near the last price: one from before a fast move,
	// or of another market than the chart's, would value the position at a price that is gone.
	st := s.tradingOf()
	if b, has := st.books[symbol]; has && b.Quoted() && s.cfg.Now().Sub(st.bookAt[symbol]) < pmBooksLast &&
		(!ok || math.Abs((b.Bid+b.Ask)/2-last) <= pmBookNear*last) {
		px.Bid, px.Ask = b.Bid, b.Ask
		if !ok {
			px.Last, ok = (b.Bid+b.Ask)/2, true
		}
	}
	return px, ok
}

// pmMark is what the live account values a position of qty in symbol at: a long at the bid and a short
// at the ask where a source quotes them, else the last price, as TradingView values them.
func (s *Shell) pmMark(symbol string, qty float64) (float64, bool) {
	px, ok := s.pmQuote(symbol)
	if !ok {
		return 0, false
	}
	m, _ := px.Mark(qty)
	return m, m > 0
}

// positionRow is a row of the Positions tab. PnL is in the account's currency when Converted, else in
// Currency, the symbol's.
type positionRow struct {
	Symbol, Side     string // "Long" or "Short"
	Qty, Avg         float64
	Last, PnL        float64
	HasLast          bool
	Currency         string
	Converted        bool
	Leverage, Margin float64
	// Trade is what it cost at its average price and Value that with its P&L (TradingView's Trade value and
	// Market value), in the account's currency when Converted; PnLPct its P&L as a percent of the first.
	Trade, Value, PnLPct float64
	// TakeProfit and StopLoss are the prices of the exits that work for it, nil for none.
	TakeProfit, StopLoss *float64
}

// positionRowsOf is a's positions in the order of their symbols, the chart's symbol first, each at its mark.
func positionRowsOf(a *paper.Account, first string, mark pmMarkFunc) []positionRow {
	var rows []positionRow
	for sym, p := range a.Positions {
		if p.Qty == 0 {
			continue
		}
		r := positionRow{Symbol: sym, Side: "Long", Qty: math.Abs(p.Qty), Avg: p.Avg}
		if p.Qty < 0 {
			r.Side = "Short"
		}
		px, ok := mark(sym, p.Qty)
		if !ok {
			px = p.Avg
		}
		v := a.ValueOf(sym, px)
		r.Currency, r.Converted, r.Leverage, r.Margin = v.Currency, v.OK, v.Leverage, round8(v.Margin)
		r.Trade, r.Value, r.PnLPct = round8(v.Trade), round8(v.Value), v.PnLPct
		r.TakeProfit, r.StopLoss = a.Exits(sym)
		if ok {
			r.Last, r.HasLast = px, true
			r.PnL = round8(v.PnLQuote)
			if v.OK {
				r.PnL = round8(v.PnL)
			}
		}
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(x, y positionRow) int {
		if (x.Symbol == first) != (y.Symbol == first) {
			if x.Symbol == first {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Symbol, y.Symbol)
	})
	return rows
}

// positionRows is the Positions tab's rows.
func (s *Shell) positionRows() []positionRow {
	a := s.account()
	return positionRowsOf(&a, s.cur().shown.Symbol, s.pmMark)
}

// orderRowsOf is a's working orders, newest first.
func orderRowsOf(a *paper.Account) []paper.Order {
	rows := make([]paper.Order, 0, len(a.Orders))
	for _, o := range a.Orders {
		if o.Symbol != "" && o.Qty > 0 {
			rows = append(rows, o)
		}
	}
	slices.SortStableFunc(rows, func(x, y paper.Order) int { return cmp.Compare(y.Placed, x.Placed) })
	return rows
}

// orderRows is the Orders tab's rows.
func (s *Shell) orderRows() []paper.Order {
	a := s.account()
	return orderRowsOf(&a)
}

// historyRow is a row of the Order history tab: a fill or a cancelled order, and what is to say of it.
type historyRow struct {
	paper.Execution
	Note string // the fill's own note, "delayed" for one on delayed data, "after a gap" for one after one
}

// historyRowsOf is a's fills, newest first.
func historyRowsOf(a *paper.Account) []historyRow {
	rows := make([]historyRow, 0, len(a.History))
	for _, x := range a.History {
		if x.Conversion != 0 {
			continue // no order: the Balance history has it
		}
		notes := []string{}
		if x.Note != "" {
			notes = append(notes, x.Note)
		}
		switch x.PriceKind {
		case "ask", "bid":
			notes = append(notes, "at the "+x.PriceKind)
		case "last":
			notes = append(notes, "at the last price")
		}
		switch {
		case x.Currency != "" && x.Currency != paper.Unknown && x.Rate > 0:
			notes = append(notes, x.Currency+" at "+strconv.FormatFloat(x.Rate, 'f', 6, 64))
		case x.Currency == paper.Unknown:
			notes = append(notes, "in the symbol's currency")
		case x.Currency != "":
			notes = append(notes, "no "+x.Currency+" rate: in "+x.Currency)
		}
		if x.Delayed() {
			notes = append(notes, "delayed")
		}
		if x.AfterGap {
			notes = append(notes, "after a gap")
		}
		rows = append(rows, historyRow{x, strings.Join(notes, ", ")})
	}
	slices.SortStableFunc(rows, func(x, y historyRow) int { return cmp.Compare(y.Time, x.Time) })
	return rows
}

// historyRows is the Order history tab's rows.
func (s *Shell) historyRows() []historyRow {
	a := s.account()
	return historyRowsOf(&a)
}

// money is an amount with its thousands apart and two decimals, a minus as tradingview.com writes it.
func amount(v float64) string {
	if v == 0 {
		v = 0 // no "-0.00"
	}
	text := strconv.FormatFloat(v, 'f', 2, 64)
	neg := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	whole, frac, _ := strings.Cut(text, ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := b.String() + "." + frac
	if neg && strings.Trim(out, "0.,") != "" {
		return "−" + out
	}
	return out
}

// pmInCurrency is an amount with its currency's code after it: "−18.94 USD". An unknown currency is said in
// words.
func pmInCurrency(v float64, currency string) string {
	if currency == paper.Unknown {
		return gain(v) + " (symbol's currency)"
	}
	return gain(v) + " " + currency
}

// pmCurrencyOf is a's currency; an account without one is in dollars.
func pmCurrencyOf(a *paper.Account) string {
	if a.Currency == "" {
		return paper.AccountCurrency
	}
	return a.Currency
}

// pmMoneyOf is an amount of a's with its currency's code: "100,000.00 USD".
func pmMoneyOf(a *paper.Account, v float64) string { return amount(v) + " " + pmCurrencyOf(a) }

// pmGainOf is a gain or loss of a's with its currency's code: "−18.94 USD".
func pmGainOf(a *paper.Account, v float64) string { return pmInCurrency(v, pmCurrencyOf(a)) }

// gain is money with a plus before a gain.
func gain(v float64) string {
	if v > 0 && amount(v) != "0.00" {
		return "+" + amount(v)
	}
	return amount(v)
}

// qtyText is a quantity as it was entered: no trailing zeros.
func qtyText(q float64) string { return strconv.FormatFloat(q, 'f', -1, 64) }

// symbolDecimals is how many decimals symbol's prices are written with: those of a chart that shows it,
// else what its price needs.
func (s *Shell) symbolDecimals(symbol string, px float64) int {
	for _, sl := range s.slots {
		if sl.shown.Symbol == symbol && sl.chart.Data() != nil {
			return sl.chart.Decimals()
		}
	}
	switch a := math.Abs(px); {
	case a == 0 || a >= 1:
		return 2
	case a >= 0.01:
		return 4
	}
	return 6
}

// symbolTick is the least step of symbol's prices: its contract's tick where one is known and its decimals
// can write it (0.25 for ES), else the last decimal its chart writes prices with.
func (s *Shell) symbolTick(symbol string, px float64) float64 {
	step := math.Pow(10, -float64(s.symbolDecimals(symbol, px)))
	if t := paper.TickOf(symbol); t > 0 {
		if n := t / step; math.Abs(n-math.Round(n)) < 1e-9 {
			return t
		}
	}
	return step
}

// onTick is px at the nearest of tick's steps, as an order is priced, a half step up (away from 0), as
// TradingView rounds 45800.125 to 45800.13. It counts in the decimals px and tick are written with, not in
// their binary forms, in which 1.005 is a little under 1.005 and would go down to 1.00.
func onTick(px, tick float64) float64 {
	if !(tick > 0) || math.IsNaN(px) || math.IsInf(px, 0) {
		return px
	}
	p, okP := new(big.Rat).SetString(strconv.FormatFloat(px, 'g', -1, 64))
	t, okT := new(big.Rat).SetString(strconv.FormatFloat(tick, 'g', -1, 64))
	if !okP || !okT {
		return px
	}
	q := new(big.Rat).Quo(new(big.Rat).Abs(p), t)
	q.Add(q, big.NewRat(1, 2))
	n := new(big.Int).Quo(q.Num(), q.Denom()) // the floor of a positive number
	r := new(big.Rat).Mul(new(big.Rat).SetInt(n), t)
	if p.Sign() < 0 {
		r.Neg(r)
	}
	v, _ := r.Float64()
	return v
}

// priceText is a price of symbol in its decimals, as a field takes it.
func (s *Shell) priceText(symbol string, px float64) string {
	return fmtNum(px, s.symbolDecimals(symbol, px))
}

// priceLabel is priceText with the thousands apart, as the chart's scale writes a price: for what is read
// and not edited.
func (s *Shell) priceLabel(symbol string, px float64) string {
	return grouped(s.priceText(symbol, px))
}

// pmBookLabel is a price of symbol beside its bid and ask in q, as priceLabel writes it but in as many
// decimals as the quote has, so that a spread finer than the chart's steps doesn't read as 0.
func (s *Shell) pmBookLabel(symbol string, px float64, q paper.Price) string {
	n := s.symbolDecimals(symbol, px)
	for _, v := range []float64{q.Bid, q.Ask} {
		if _, frac, ok := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), "."); ok {
			n = max(n, min(len(frac), 8))
		}
	}
	return grouped(fmtNum(px, n))
}

// grouped is a number's text with its thousands apart.
func grouped(text string) string {
	neg := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	whole, frac, has := strings.Cut(text, ".")
	var b strings.Builder
	if neg {
		b.WriteString("−")
	}
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if has {
		b.WriteString("." + frac)
	}
	return b.String()
}

// round8 takes off what float arithmetic leaves of an amount, so that the same amount reads the same
// wherever it is shown.
func round8(v float64) float64 { return math.Round(v*1e8) / 1e8 }

// toggleTradingPanel is the Trade button: the bottom panel on the Trading panel, or closed when it shows
// that already.
func (s *Shell) toggleTradingPanel() {
	if s.bottomOpen() == tradingTab {
		s.closeBottom()
		return
	}
	s.openBottom(tradingTab)
}

// layoutTradeButton draws the header's Trade button: the outlined pill with TradingView's label.
func (s *Shell) layoutTradeButton(gtx layout.Context, r image.Rectangle, _ bool) {
	st, th, dp := s.tradingOf(), s.th, gtx.Dp
	a := &st.button
	for a.Clicked(gtx) {
		s.toggleTradingPanel()
		gtx.Execute(op.InvalidateCmd{})
	}
	a.Label, a.Tip = tradeLabel, kit.Tip{Name: tradeTip}
	a.On = s.bottomOpen() == tradingTab
	pill := image.Rect(dp(tradeSide), dp(tradePillTop), dp(tradeSide)+dp(tradePillW), dp(tradePillTop)+dp(tradePillH))
	st.pill = pill.Add(r.Min)
	radius := pill.Dy() / 2
	switch {
	case a.On:
		kit.Fill(gtx, pill, radius, th.Hover)
	case a.Hovered():
		kit.Fill(gtx, pill, radius, th.Hover)
	}
	kit.Border(gtx, pill, radius, th.Text)
	barLabel(gtx, th, pill, tradeLabel)
	a.Layout(gtx, th, r.Size(), tradePillH/2)
}

// tradingFrame is paper trading's part of a frame, before the charts are laid out: the answers and changes
// that came, the prices the panel needs, each chart's lines, marks and Buy and Sell buttons, and the order
// ticket in the room it takes at the chart's right.
func (s *Shell) tradingFrame(gtx layout.Context) {
	if !s.hasTrading() {
		return
	}
	s.takeTrading()
	st := s.tradingOf()
	st.shows.Store(st.ticket.open || s.bottomOpen() == tradingTab || s.bottomOpen() == replayTab)
	s.replayTradingFrame()
	s.tradingQuotes(gtx)
	s.pmBooks(gtx)
	s.trFrame()
	s.orderLinesFrame()
	s.buySellFrame()
	s.executionMarksFrame()
	s.layoutTicket(gtx)
}

// tradingQuotes asks for the prices of the positions that no chart of the shell shows, while the Trading
// panel shows and the tab isn't hidden: a hidden tab asks for none. In the pre- and post-market it asks for
// the extended-hours trade of the positions' US stocks too, and of the live ticket's while it is open.
func (s *Shell) tradingQuotes(gtx layout.Context) {
	st := s.tradingOf()
	tk := &st.ticket
	ticket := tk.open && !tk.replay && (s.extSession(tk.symbol) || s.beforeFirstBar(tk.symbol))
	if (s.bottomOpen() != tradingTab && !ticket) || s.Hidden() {
		return
	}
	var syms []string
	if ticket {
		syms = append(syms, tk.symbol)
	}
	if s.bottomOpen() == tradingTab {
		for sym, p := range st.acct.Positions {
			if _, ok := s.price(sym); (!ok || s.extSession(sym)) && p.Qty != 0 {
				syms = append(syms, sym)
			}
		}
	}
	if len(syms) == 0 {
		return
	}
	slices.Sort(syms)
	syms = slices.Compact(syms)
	due := st.quotesAt.Add(tradingQuoteEvery)
	if st.quoting || (!st.quotesAt.IsZero() && gtx.Now.Before(due)) {
		if !st.quoting {
			gtx.Execute(op.InvalidateCmd{At: due})
		}
		return
	}
	st.quoting, st.quotesAt = true, gtx.Now
	data := s.cfg.Data
	s.askTrading(func(ctx context.Context) func(*Shell) {
		q, err := data.Quotes(ctx, syms)
		return func(s *Shell) {
			st := s.tradingOf()
			st.quoting = false
			if err != nil {
				return
			}
			if st.quotes == nil {
				st.quotes = map[string]float64{}
			}
			if st.ext == nil {
				st.ext = map[string]Quote{}
			}
			for sym, v := range q {
				if v.Err == "" && v.Last() > 0 {
					st.quotes[sym] = v.Last()
				}
				if v.Err == "" {
					st.ext[sym] = v
				} else {
					delete(st.ext, sym)
				}
			}
		}
	})
}

// pmBookDrop keeps a stale book off the legend's buttons on a chart that draws no frames: while they alone
// ask, one frame is asked for when the first book they show grows old, and in it nothing is asked again,
// so a quiet page draws that one frame and no more. It is whether this is that frame.
func (s *Shell) pmBookDrop(gtx layout.Context, syms []string, money bool) bool {
	st := s.tradingOf()
	now := s.cfg.Now()
	if money {
		st.bookDrop = time.Time{}
		return false
	}
	if !st.bookDrop.IsZero() && !now.Before(st.bookDrop) {
		st.bookDrop = time.Time{}
		return true
	}
	var drop time.Time
	for _, sym := range syms {
		if t, ok := st.bookAt[sym]; ok {
			if at := t.Add(pmBooksLast); at.After(now) && (drop.IsZero() || at.Before(drop)) {
				drop = at
			}
		}
	}
	if st.bookDrop = drop; !drop.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(drop.Sub(now))})
	}
	return false
}

// pmBooks asks for the bid and ask of the live positions' symbols, of the open ticket's and of the charts
// that show Buy and Sell, where the binary's Data quotes spreads (Spreads), while the Trading panel, the
// ticket or the buttons show and the tab isn't hidden: TradingView fills a buy at the ask and a sell at the
// bid, values a long at the bid and a short at the ask (measurements 50.1), and its buttons always say the
// bid and the ask. A symbol that no source quotes has none, and its last price is used.
func (s *Shell) pmBooks(gtx layout.Context) {
	st := s.tradingOf()
	sp, ok := s.cfg.Data.(Spreads)
	if !ok || s.Hidden() {
		return
	}
	var syms []string
	// Money counts on the books while the panel or the ticket shows: they are asked for on time. The legend's
	// buttons alone take them when a frame comes anyway, as a live chart's price draws one, and their answer
	// wakes the window only when it changes what the buttons say; an idle page draws nothing for them.
	money := s.bottomOpen() == tradingTab || st.ticket.open && !st.ticket.replay
	if s.tradingSettings().buySell {
		for _, sl := range s.slots {
			if _, replay := s.slotAccount(sl); !replay && sl.shown.Symbol != "" {
				syms = append(syms, sl.shown.Symbol)
			}
		}
	}
	if money {
		for sym, p := range st.acct.Positions {
			if p.Qty != 0 {
				syms = append(syms, sym)
			}
		}
	}
	if st.ticket.open && !st.ticket.replay && st.ticket.symbol != "" {
		syms = append(syms, st.ticket.symbol)
	}
	if len(syms) == 0 {
		return
	}
	slices.Sort(syms)
	syms = slices.Compact(syms)
	if s.pmBookDrop(gtx, syms, money) {
		return
	}
	due := st.booksAt.Add(tradingQuoteEvery)
	if st.booking || (!st.booksAt.IsZero() && gtx.Now.Before(due)) {
		if !st.booking && money {
			gtx.Execute(op.InvalidateCmd{At: due})
		}
		return
	}
	st.booking, st.booksAt = true, gtx.Now
	now, was := s.cfg.Now, maps.Clone(st.books)
	// A book that the buttons had and that has gone stale meanwhile is shown again when it comes, unchanged.
	stale := false
	for _, sym := range syms {
		if t, ok := st.bookAt[sym]; ok && now().Sub(t) >= pmBooksLast {
			stale = true
		}
	}
	s.askTradingQuietly(func(ctx context.Context) (func(*Shell), bool) {
		// Each book is stamped when it came, so one that a slow request kept waiting isn't counted fresh
		// for as long as the last one. A Data that reads several at once (ManySpreads) is asked once.
		got, at := map[string]paper.Price{}, map[string]time.Time{}
		if many, ok := sp.(ManySpreads); ok && len(syms) > 1 {
			c, cancel := context.WithTimeout(ctx, pmBooksLast)
			answers, err := many.SpreadsOf(c, syms)
			cancel()
			came := now()
			for sym, r := range answers {
				if q := (paper.Price{Bid: r.Bid, Ask: r.Ask}); err == nil && r.Err == "" && q.Quoted() {
					got[sym], at[sym] = q, came
				}
			}
		} else {
			for _, sym := range syms {
				c, cancel := context.WithTimeout(ctx, pmBooksLast)
				r, err := sp.Spread(c, sym)
				cancel()
				if q := (paper.Price{Bid: r.Bid, Ask: r.Ask}); err == nil && q.Quoted() {
					got[sym], at[sym] = q, now()
				}
			}
		}
		return func(s *Shell) {
			st := s.tradingOf()
			st.booking = false
			st.books, st.bookAt = got, at
		}, money || stale || !maps.Equal(got, was)
	})
}

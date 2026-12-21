package shell

import (
	"encoding/json"
	"errors"
	"slices"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// Replay Trading (overview, decision 13): a practice account that trades at the replayed prices, in a tab of
// the bottom panel while a replay runs. It is the state's replayPaper, the account today's browser version
// keeps there, and the shell's own to fill, with internal/paper: the server's engine never sees it, and the
// live account is never touched from here. There is one replay account for every layout and tab.
//
// The account gets each symbol's price once a step, from the chart of that symbol with the shortest
// interval. The bar at the cut may be the one of the step before, grown (an update interval shorter than
// the chart's): then the account gets what the bar gained since the last one it saw, and a whole bar's path
// only for a bar that is new, so a limit that a forming bar crosses fills once, at its price. A start, a
// jump to another moment and a change of the update interval are no step: they set the last bar seen and
// fill nothing (P). A market order fills at the last close the replay shows, at the replay's moment.
//
// Each change of the account is one update of the state: an order placed, moved or cancelled, and the fills
// of one step together. A step that fills nothing writes nothing.

// replayTab is the bottom panel's tab.
const replayTab = "replay-trading"

// replayEnded is what the tab says once the replay it was opened in is over (ours).
const replayEnded = "The replay has ended. The account keeps its positions and orders for the next replay."

// replayResetLabel is the tab's button (ours).
const replayResetLabel = "Reset replay account…"

// stepBar is a bar that a replay step brought for a chart.
type stepBar struct {
	symbol string
	secs   int64 // the chart's interval
	bar    series.Candle
}

// replayTrading is what a shell keeps of replay trading.
type replayTrading struct {
	acct   *paper.Account
	raw    string // the state's replayPaper as the account was read from it, or written to it
	readAt uint64 // the sync it was read at, plus 1
	bad    bool   // the state's replayPaper can't be read: it is left as it is
	rev    uint64 // counts the account's changes
	wasOn  bool   // a replay ran in this shell's life

	seen map[string]series.Candle // by symbol: the last bar the account saw in the replay
	step []stepBar                // what the step hooks brought since the last frame
	fed  int                      // how often the account was given a symbol's bar

	tables   accountTables
	resetBtn kit.Button
}

func init() {
	addReplayStepHook(func(s *Shell, sl *slot, bar series.Candle) {
		if !s.hasTrading() {
			return
		}
		rt := &s.tradingOf().replay
		rt.step = append(rt.step, stepBar{sl.shown.Symbol, int64(replay.Duration(sl.shown.TF)), bar})
	})
	addBottomTab(bottomTab{
		ID: replayTab, Name: replayName, Order: 40,
		Shown: func(s *Shell) bool {
			if !s.hasTrading() {
				return false
			}
			// While a replay runs, and after it for as long as the tab stays open.
			return s.rp.has || s.bottomPanel.tab == replayTab && s.tradingOf().replay.wasOn
		},
		Layout: (*Shell).layoutReplayTrading,
	})
}

// replayAccount is the replay account as the state has it, read again when somebody else wrote it.
func (s *Shell) replayAccount() *paper.Account {
	rt := &s.tradingOf().replay
	if rt.acct != nil && rt.readAt == s.syncs+1 {
		return rt.acct
	}
	rt.readAt = s.syncs + 1
	var raw json.RawMessage
	s.cfg.State.View(func(st *state.State) { raw = slices.Clone(st.ReplayPaper) })
	if rt.acct != nil && string(raw) == rt.raw {
		return rt.acct
	}
	rt.raw, rt.bad = string(raw), false
	rt.acct = paper.Fresh(0)
	if len(raw) > 0 && string(raw) != "null" {
		var a paper.Account
		if err := json.Unmarshal(raw, &a); err != nil {
			rt.bad = true
			logf("shell: the state's replayPaper can't be read, so it is left as it is: %v", err)
		} else {
			if a.Positions == nil {
				a.Positions = map[string]paper.Position{}
			}
			// Exits saved before they followed the position's size cover all of it; the next change of the
			// account writes them so.
			a.SyncAllBrackets()
			rt.acct = &a
		}
	}
	// The practice account counts each symbol in its own currency at 1x, but a futures contract at its
	// multiplier, as the live account does: one ES contract isn't its price.
	rt.acct.Market = pmReplayTerms
	rt.rev++
	return rt.acct
}

// pmReplayTerms is the replay account's terms: the symbol's point value, in the account's own money at 1x.
func pmReplayTerms(symbol string) paper.Terms {
	return paper.Terms{PointValue: paper.TermsOf(symbol).PointValue}
}

// replayBarOf is the last bar sl's chart shows in the replay, with its values so far while it forms.
func (s *Shell) replayBarOf(sl *slot) (series.Candle, bool) {
	d := sl.chart.Data()
	r, ok := sl.chart.Replay()
	if d == nil || !ok {
		return series.Candle{}, false
	}
	if r.Forming != nil {
		return *r.Forming, true
	}
	if k := afterTime(d.Bars, r.End); k > 0 {
		return d.Bars[k-1], true
	}
	return series.Candle{}, false
}

// replayFeeder is the chart that gives symbol's price to the replay account: the one of those that replay
// it with the shortest interval.
func (s *Shell) replayFeeder(symbol string) *slot {
	var best *slot
	var secs int64
	for _, sl := range s.slots {
		if sl.shown.Symbol != symbol || !s.replaying(sl) {
			continue
		}
		if d := int64(replay.Duration(sl.shown.TF)); best == nil || d < secs {
			best, secs = sl, d
		}
	}
	return best
}

// replayPrice is the last price of symbol in the replay: the close of the last bar its feeder shows.
func (s *Shell) replayPrice(symbol string) (float64, bool) {
	if !s.rp.has {
		return 0, false
	}
	sl := s.replayFeeder(symbol)
	if sl == nil {
		return 0, false
	}
	b, ok := s.replayBarOf(sl)
	return b.Close, ok && b.Close > 0
}

// replayTradingFrame is replay trading's part of a frame: the bars that the steps since the last frame
// brought are given to the account, and then the last bar of each symbol is noted, which a start or a jump
// changes without a step.
func (s *Shell) replayTradingFrame() {
	rt := &s.tradingOf().replay
	if !s.rp.has {
		rt.step = nil
		clear(rt.seen)
		return
	}
	rt.wasOn = true
	if rt.seen == nil {
		rt.seen = map[string]series.Candle{}
	}
	if len(rt.step) > 0 {
		s.replayFeed()
	}
	for _, sl := range s.slots {
		if s.replaying(sl) && s.replayFeeder(sl.shown.Symbol) == sl {
			if b, ok := s.replayBarOf(sl); ok {
				rt.seen[sl.shown.Symbol] = b
			}
		}
	}
}

// replayFeed gives the account the bars of the steps: for each symbol those of the chart with the shortest
// interval, in the order they came. What they fill is written in one update.
func (s *Shell) replayFeed() {
	rt := &s.tradingOf().replay
	steps := rt.step
	rt.step = nil
	shortest := map[string]int64{}
	for _, b := range steps {
		if d, ok := shortest[b.symbol]; !ok || b.secs < d {
			shortest[b.symbol] = b.secs
		}
	}
	a := s.replayAccount()
	work := a.Clone()
	at := s.rp.sess.At * 1000
	var ex []paper.Execution
	for _, b := range steps {
		// A second chart of the symbol on the same interval brings the bar the first one brought.
		if b.secs != shortest[b.symbol] || rt.seen[b.symbol] == b.bar {
			continue
		}
		rt.fed++
		if !rt.bad && len(work.Orders) > 0 {
			ex = append(ex, work.OnForming(b.symbol, rt.seen[b.symbol], b.bar, at, series.Freshness{})...)
		}
		rt.seen[b.symbol] = b.bar
	}
	if len(ex) > 0 {
		s.replayCommit(work, ex)
	}
}

// replayCommit takes work as the replay account and writes it to the state: one update. The fills that
// made it are toasts, as the live account's.
func (s *Shell) replayCommit(work *paper.Account, ex []paper.Execution) {
	rt := &s.tradingOf().replay
	b, err := json.Marshal(work)
	if err != nil || string(b) == rt.raw {
		return
	}
	rt.acct, rt.raw = work, string(b)
	rt.rev++
	s.update(func(st *state.State) { st.ReplayPaper = slices.Clone(b) })
	rt.readAt = s.syncs + 1
	if len(ex) > 0 {
		s.executionsMade(ex, s.Hidden())
	}
}

// replayChange makes fn's change of the replay account at the replay's moment and the symbol's replayed
// price, and writes it. done is told the refusal, "" for none; without done a toast says it.
func (s *Shell) replayChange(symbol string, done func(string), fn func(a *paper.Account, last float64, at int64) ([]paper.Execution, error)) {
	st := s.tradingOf()
	rt := &st.replay
	a := s.replayAccount()
	err := error(nil)
	var ex []paper.Execution
	work := a.Clone()
	if rt.bad {
		err = errors.New("the replay account in the state can't be read, so it is left as it is")
	} else {
		last, _ := s.replayPrice(symbol)
		ex, err = fn(work, last, s.rp.sess.At*1000)
	}
	if err != nil {
		st.exec.rejected(s, refusal(err), done)
		return
	}
	s.replayCommit(work, ex)
	if done != nil {
		done("")
	}
}

// replayPlace places an order on the replay account: a market order at the replayed price, the others to
// wait for the steps.
func (s *Shell) replayPlace(o paper.Order, done func(refused string)) {
	s.replayChange(o.Symbol, done, func(a *paper.Account, last float64, at int64) ([]paper.Execution, error) {
		if !s.rp.has {
			return nil, errors.New("replay trading needs a replay: start one from the header's Replay button")
		}
		return a.Place(o, last, at, series.Freshness{})
	})
}

// replayOrderSymbol is the symbol of the replay account's working order with the id.
func (s *Shell) replayOrderSymbol(id string) string {
	for _, o := range s.replayAccount().Orders {
		if o.ID == id {
			return o.Symbol
		}
	}
	return ""
}

// replayModify changes a working order of the replay account; a limit moved through the replayed price
// fills at it, as the engine fills one.
func (s *Shell) replayModify(id string, o paper.Order, done func(refused string)) {
	s.replayChange(s.replayOrderSymbol(id), done, func(a *paper.Account, last float64, at int64) ([]paper.Execution, error) {
		// A position's exit moved to a level the price has reached is refused, as the engine refuses it.
		if err := a.CheckModify(id, o, paper.Price{Last: last}); err != nil {
			return nil, err
		}
		if err := a.ModifyAt(id, o, at); err != nil {
			return nil, err
		}
		return a.Marketable(id, last, at, series.Freshness{}), nil
	})
}

// replayCancel cancels a working order of the replay account.
func (s *Shell) replayCancel(id string) {
	s.replayChange(s.replayOrderSymbol(id), nil, func(a *paper.Account, _ float64, _ int64) ([]paper.Execution, error) {
		return nil, a.CancelAt(id, s.rp.sess.At*1000)
	})
}

// replayClose closes qty of the replay account's position in symbol at the replayed price, all of it for 0.
func (s *Shell) replayClose(symbol string, qty float64) {
	s.replayChange(symbol, nil, func(a *paper.Account, last float64, at int64) ([]paper.Execution, error) {
		return a.ClosePosition(symbol, qty, last, at, series.Freshness{})
	})
}

// replayReverse turns the replay account's position in symbol the other way at the replayed price.
func (s *Shell) replayReverse(symbol string) {
	s.replayChange(symbol, nil, func(a *paper.Account, last float64, at int64) ([]paper.Execution, error) {
		return a.Reverse(symbol, last, at, series.Freshness{})
	})
}

// resetReplayAccount empties the replay account with initial in cash.
func (s *Shell) resetReplayAccount(initial float64) {
	s.replayChange("", nil, func(a *paper.Account, _ float64, _ int64) ([]paper.Execution, error) {
		a.Reset(initial)
		return nil, nil
	})
}

// layoutReplayTrading is the Replay Trading tab's body: the replay account, as the Trading panel draws the
// live one.
func (s *Shell) layoutReplayTrading(gtx layout.Context) layout.Dimensions {
	rt := &s.tradingOf().replay
	rt.tables.init()
	if rt.resetBtn.Label == "" {
		rt.resetBtn = kit.Button{Label: replayResetLabel, Size: kit.Compact}
	}
	for rt.resetBtn.Clicked(gtx) {
		s.openResetFor(true)
	}
	v := accountView{
		acct: s.replayAccount(), price: s.replayPrice, replay: true,
		close:    func(sym string) { s.olAsk(olClose, sym, "", true) },
		reverse:  func(sym string) { s.olAsk(olReverse, sym, "", true) },
		cancel:   func(id string) { s.olAsk(olCancel, "", id, true) },
		closeNow: func(sym string) { s.replayClose(sym, 0) }, cancelNow: s.replayCancel,
		modify: func(o paper.Order) { s.openTicketOn(o, true) },
		edit:   func(sym string) { s.trOpenPosition(sym, true) },
	}
	if !s.rp.has {
		v.notice = replayEnded
	}
	return s.layoutAccount(gtx, &rt.tables, v, replayName, []*kit.Button{&rt.resetBtn})
}

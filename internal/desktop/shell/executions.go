package shell

import (
	"fmt"
	"math"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
	"tradecraft/internal/state"
)

// Executions. A fill is told once by the process, with or without a window: the system's notification and
// Settings › Trading's execution sound (the desktop's notify_events.go, and a page whose host has no such
// process). What they say and play is ExecutionNotice's. A shell shows a toast, in its shown tab only, as
// an alert's: a tab that was hidden at the fill shows none, then or later. With "Show only rejection
// notifications" a fill has none of the three, and a rejection still has its toast.
//
// The fills of a chart's symbol are also marks on its bars, through the chart's trade marks (owner
// "executions", the layer the tester's marks use): an arrow up under the bar for a buy and down over it for
// a sell, with "Buy 2 @ 100.00" beside it when Execution labels is on.

// executionsOwner is the chart's owner name of the marks.
const executionsOwner = "executions"

// executionState is what the shell keeps of the marks it gave the charts.
type executionState struct {
	of map[uint64]execMarksKey
}

// execMarksKey is what a chart's marks are made of.
type execMarksKey struct {
	rev, replayRev        uint64
	replay, marks, labels bool
	symbol, theme         string
}

// executionText is a fill in a toast's words, with its price in decimals of dec, or as short as it can be
// written when dec is under 0.
func executionText(x paper.Execution, dec int) string {
	side := "Bought"
	if x.Side == paper.Sell {
		side = "Sold"
	}
	price := plainNum(x.Price)
	if dec >= 0 {
		price = grouped(fmtNum(x.Price, dec))
	}
	return fmt.Sprintf("%s %s %s at %s", side, qtyText(x.Qty), ticker(x.Symbol), price)
}

// ExecutionNotice is what the process tells of a fill: the text, the sound of Settings › Trading's Execution
// sound ("" for none), and whether it is told at all, which it isn't with "Show only rejection
// notifications". t is the state's settings.trading, nil for none.
func ExecutionNotice(x paper.Execution, t *state.TradingSettings) (text, sound string, show bool) {
	text = executionText(x, -1)
	v := tradingValuesFrom(t)
	if v.onlyRejections {
		return text, "", false
	}
	return text, v.execSound, true
}

// ExecutionNoticeFrom is ExecutionNotice for a page that notifies itself: settings is the state's
// "settings" key as /api/state?keys=settings answers, or nothing.
func ExecutionNoticeFrom(x paper.Execution, settings []byte) (text, sound string, show bool) {
	if len(settings) > 0 {
		if st, err := state.Parse(settings); err == nil && st.Settings != nil {
			return ExecutionNotice(x, st.Settings.Trading)
		}
	}
	return ExecutionNotice(x, nil)
}

// AlertVolumeFrom is the alert volume of Settings › Alerts as a factor, 0 to 1, which the execution sound
// is played at too: from the state's "settings" key as /api/state?keys=settings answers, the Settings
// dialog's start value when it has none.
func AlertVolumeFrom(settings []byte) float64 {
	if len(settings) > 0 {
		if st, err := state.Parse(settings); err == nil {
			return alertValuesOf(st).volume / 100
		}
	}
	return DefaultAlertVolume / 100.0
}

// executionsMade shows the toasts of fills that the engine told of, unless the tab was hidden when they
// came or only rejections are shown.
func (s *Shell) executionsMade(ex []paper.Execution, hidden bool) {
	if hidden || s.tradingSettings().onlyRejections {
		return
	}
	for _, x := range ex {
		s.host.Toast(executionText(x, s.symbolDecimals(x.Symbol, x.Price)), kit.Info)
	}
}

// rejected says a refusal of the engine's: to done when there is one (the ticket shows it), else in a
// toast, whatever Settings › Trading says of fills.
func (*executionState) rejected(s *Shell, text string, done func(string)) {
	if done != nil {
		done(text)
		return
	}
	s.host.Toast(text, kit.Failure)
}

// executionMarks is the marks sl's chart draws: the fills of its symbol in the account it shows.
func (s *Shell) executionMarks(sl *slot) []chart.TradeMark {
	set := s.tradingSettings()
	if !s.hasTrading() || !set.marks {
		return nil
	}
	a, _ := s.slotAccount(sl)
	sym := sl.shown.Symbol
	var marks []chart.TradeMark
	for _, x := range a.History {
		if x.Symbol != sym || x.Time <= 0 || math.IsNaN(x.Price) || x.Cancelled { // a cancelled order isn't a fill
			continue
		}
		m := chart.TradeMark{Time: x.Time / 1000, Price: x.Price, Up: x.Side == paper.Buy, Color: s.th.Down}
		if m.Up {
			m.Color = s.th.Up
		}
		if set.markLabels {
			m.Label = orderSide(x.Side) + " " + qtyText(x.Qty) + " @ " + s.priceLabel(sym, x.Price)
		}
		marks = append(marks, m)
	}
	return marks
}

// executionMarksFrame gives each chart its marks when what they are made of has changed.
func (s *Shell) executionMarksFrame() {
	st := s.tradingOf()
	es := &st.exec
	if es.of == nil {
		es.of = map[uint64]execMarksKey{}
	}
	for id := range es.of {
		if s.slotByID(id) == nil {
			delete(es.of, id)
		}
	}
	set := s.tradingSettings()
	for _, sl := range s.slots {
		_, replay := s.slotAccount(sl)
		of := execMarksKey{rev: st.rev, replayRev: st.replay.rev, replay: replay, marks: set.marks, labels: set.markLabels,
			symbol: sl.shown.Symbol, theme: s.th.Name}
		if was, ok := es.of[sl.id]; ok && was == of {
			continue
		}
		sl.chart.SetTradeMarks(executionsOwner, s.executionMarks(sl))
		es.of[sl.id] = of
	}
}

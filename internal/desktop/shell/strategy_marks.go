package shell

import (
	"image/color"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/theme"
)

// A strategy's trades on its chart, as the chart's trade marks under the study's id (chart.SetTradeMarks):
// an arrow at the entry's bar and one at the exit's, joined by the chart's dotted line.
//
// The colours are today's browser tester's, the same in both themes: an entry in blue for a long and orange
// for a short, an exit in the up colour for a trade that made money and the down colour for one that lost.
// The labels are TradingView's signals: the entry's name at the entry ("Long", or a strategy's own as
// "RsiLE"), and at the exit the engine's reason for it ("Exit long", "Stop", the reversing entry's name). A
// position still open at the end has its entry's mark alone.
var (
	markLong  = theme.Hex("#2962ff")
	markShort = theme.Hex("#ff6d00")
	markWon   = theme.Hex("#089981")
	markLost  = theme.Hex("#f23645")
)

// tradeMarks is a report's trades as the chart's marks, two for each trade, in the trades' order. name is
// the strategy's.
func tradeMarks(r *backtest.Result, name string) []chart.TradeMark {
	_ = name // the marks say the side and the exit; the strategy's name is on its legend row
	if r == nil || (len(r.Trades) == 0 && r.Open == nil) {
		return nil
	}
	entryMark := func(t backtest.Trade, pair int) chart.TradeMark {
		long := t.Side == "long"
		entry, label := markShort, "Short"
		if long {
			entry, label = markLong, "Long"
		}
		if t.EntryReason != "" {
			label = t.EntryReason
		}
		return chart.TradeMark{Time: t.EntryTime, Price: t.EntryPrice, Up: long, Label: label, Color: entry, Pair: pair}
	}
	out := make([]chart.TradeMark, 0, 2*len(r.Trades)+1)
	for i, t := range r.Trades {
		long := t.Side == "long"
		exit := color.NRGBA(markLost)
		if t.PnL >= 0 {
			exit = markWon
		}
		out = append(out, entryMark(t, i+1),
			chart.TradeMark{Time: t.ExitTime, Price: t.ExitPrice, Up: !long, Label: t.ExitReason, Color: exit, Pair: i + 1})
	}
	if r.Open != nil {
		out = append(out, entryMark(*r.Open, 0))
	}
	return out
}

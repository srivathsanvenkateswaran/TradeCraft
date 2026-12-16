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
// The labels are (P), as TradingView's weren't measured: "Long" or "Short" at the entry, and at the exit
// the engine's reason for it ("Exit long", "Stop loss").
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
	if r == nil || len(r.Trades) == 0 {
		return nil
	}
	out := make([]chart.TradeMark, 0, 2*len(r.Trades))
	for i, t := range r.Trades {
		long := t.Side == "long"
		entry, label := markShort, "Short"
		if long {
			entry, label = markLong, "Long"
		}
		exit := color.NRGBA(markLost)
		if t.PnL >= 0 {
			exit = markWon
		}
		out = append(out,
			chart.TradeMark{Time: t.EntryTime, Price: t.EntryPrice, Up: long, Label: label, Color: entry, Pair: i + 1},
			chart.TradeMark{Time: t.ExitTime, Price: t.ExitPrice, Up: !long, Label: t.ExitReason, Color: exit, Pair: i + 1})
	}
	return out
}

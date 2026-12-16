package shell

import (
	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
)

// tradeMarks is a report's trades as the chart's marks.
func tradeMarks(r *backtest.Result, name string) []chart.TradeMark {
	_ = name
	if r == nil {
		return nil
	}
	return nil
}

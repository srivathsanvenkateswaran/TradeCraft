package shell

// The golden images of paper trading (golden_trading_test.go has their poses).
func init() {
	addGoldenScenes(
		"trading-panel",           // the Trade button and the Trading panel on Positions: a long on the chart's symbol, a short off it
		"order-ticket",            // the ticket at the chart's right: a limit buy with a take profit and a stop loss at their first distances
		"trading-trade-history",   // the Trade history after a round trip in USDT and one in dollars
		"trading-balance-history", // the Balance history of the same, with the sentence and the rate
		"order-lines",             // the chart with a position, its take profit and stop loss, a working limit, and Buy and Sell
		"close-position",          // Close position's dialog over the chart, with Partial close ticked and its quantity
		"trading-activity-log",    // the Activity log of the same, in TradingView's sentences
		"trading-analytics",       // Analytics after four round trips: the four figures and the Cumulative PnL
		"position-form",           // a stop loss dragged out of the position's line: its line, the ✓ and ↶, the TP tab, and the form in the ticket
		"order-dragged",           // a working limit dropped lower with its confirm and discard, and the position's close and reverse under the pointer
		"settings-trading",        // Settings › Trading as it starts
		"replay-trading",          // Replay Trading's tab in a paused replay, with a position bought at the replayed price
		"order-toast",             // a market buy and a market sell just filled: their toasts as a pile at the chart's bottom left
	)
}

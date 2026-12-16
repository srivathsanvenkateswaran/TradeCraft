package shell

// The golden images of extended hours and ADJ, stage 4 PR 12 (golden_adj_test.go has their poses).
func init() {
	addGoldenScenes(
		"adj-on",            // US:AAPL on 1D with ADJ on: the button with the marked tab's fill after the clock, the days before each ex-date adjusted
		"adj-no-dividends",  // BINANCE:BTCUSDT with the pointer resting on ADJ: its text in the disabled colour, no fill, the tooltip saying why
		"adj-failed",        // US:AAPL on 1D with ADJ on and its dividends not loaded: the bars as they traded, ADJ unlit, the tooltip naming Yahoo (too many requests)
		"extended-hours",    // US:AAPL on 5m with Extended trading hours: the pre- and post-market bars on the shaded ground, the regular session without
		"settings-extended", // Settings › Symbol with Extended trading hours ticked, under Bars to load per chart
	)
}

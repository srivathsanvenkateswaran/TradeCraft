package shell

// The golden images of extended hours and ADJ, stage 4 PR 12 and the comparison with tradingview.com of PR 16c
// (golden_adj_test.go has their poses).
func init() {
	addGoldenScenes(
		"adj-on",            // US:AAPL on 1D with the prices adjusted: the button reads ADJ, 9 after the clock, the days before each ex-date adjusted
		"adj-no-dividends",  // BINANCE:BTCUSDT: no dividends' button, the clock the last thing in the bar
		"adj-menu",          // US:AAPL on 1D with the Dividends menu open over TRD: Adjusted for dividends and As traded, the second marked
		"adj-failed",        // US:AAPL on 1D with ADJ on and its dividends not loaded: the bars as they traded, the button TRD, the tooltip naming Yahoo (too many requests)
		"extended-hours",    // US:AAPL on 5m with Extended trading hours: ETH after the clock, the pre-market on orange and the post-market on blue, the regular session without
		"session-menu",      // US:AAPL on 5m with the Session menu open over RTH: Regular marked, and Extended
		"settings-extended", // Settings › Symbol with Extended trading hours ticked, under Bars to load per chart
	)
}

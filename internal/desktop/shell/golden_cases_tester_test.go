package shell

// The golden images of strategies and the Strategy Tester (golden_tester_test.go has their poses).
func init() {
	addGoldenScenes(
		"tester-metrics",     // EMA cross (9/21) on the chart with its trades' marks, the Strategy Tester open on Metrics
		"tester-performance", // its Performance analysis
		"tester-analysis",    // its Trades analysis
		"tester-trades",      // its List of trades, the pointer on a row
	)
}

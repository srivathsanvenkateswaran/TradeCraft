package shell

// The golden images of strategies and the Strategy Tester (golden_tester_test.go has their poses).
func init() {
	addGoldenScenes(
		"tester-metrics",      // EMA cross (9/21) on the chart with its trades' marks, the Strategy Tester open on Metrics
		"tester-performance",  // its Performance analysis
		"tester-analysis",     // its Trades analysis
		"tester-trades",       // its List of trades, the pointer on a row
		"tester-quant",        // its Quant checks, after they ran
		"strategy-inputs",     // the strategy's settings on Inputs: the rule builder
		"strategy-properties", // the same on Properties
		"indicators-star",     // the Indicators dialog: a favourite with its star, the pointer on another row, and Strategies in the column
	)
}

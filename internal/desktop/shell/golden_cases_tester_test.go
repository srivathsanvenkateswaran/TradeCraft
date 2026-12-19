package shell

// The golden images of strategies and the Strategy Tester (golden_tester_test.go has their poses).
func init() {
	addGoldenScenes(
		"tester-report",             // EMA cross (9/21) on the chart with its trades' marks, the Strategy Tester open on its overview: the head and the top of the chart's card
		"tester-report-metrics",     // the overview scrolled to the four cards, with All metrics open
		"tester-report-performance", // the overview scrolled to Performance analysis, by side
		"tester-report-analysis",    // the overview at its end: Trades analysis
		"tester-trades",             // its list of trades in a high panel, a trade's orders showing, the pointer on the first row
		"tester-quant",              // its Quant checks, after they ran
		"strategy-inputs",           // the strategy's settings on Inputs: the rule builder
		"strategy-properties",       // the same on Properties
		"indicators-star",           // the Indicators dialog: a favourite with its star, the pointer on another row, and Strategies in the column
	)
}

package shell

// The golden images of the data's freshness and the market's state on screen (stage 4's Tasks T52 and T53;
// golden_fresh_test.go has their poses).
func init() {
	addGoldenScenes(
		"fresh-legend",             // the legend's pill on CME:NQ1!: "10 min delayed", then the market item, Closed in the daily break
		"fresh-watchlist",          // a watchlist with a delayed row (D), a stand-in (S) and a live one
		"fresh-failed-load",        // the chart's card for NSE:XYZ: the sources tried, the link to Upstox's key, Change symbol
		"fresh-failed-load-paired", // the same card on a browser paired from another machine: no link, the line saying Upstox's key is added on the host
	)
}

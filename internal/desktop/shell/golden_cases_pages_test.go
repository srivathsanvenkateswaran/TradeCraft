package shell

// The golden images of the screener and the heatmaps (golden_pages_test.go has their poses). The pages'
// own scenes show a page as a desktop tab or a browser address shows it, in all of the window.
func init() {
	addGoldenScenes(
		"screeners",             // the rail's Screeners open: the stock screener in the overlay panel over the chart, the pointer on a row
		"page-screener",         // the stock screener's page: US stocks with a filter on its pill, sorted by Chg %, the pointer on a row
		"page-screener-crypto",  // the crypto pairs' screener: prices of every size, no market switch and no pill for what Binance doesn't fill
		"page-screener-filters", // the stock screener with the Mkt cap pill's menu open: its presets in two lines, Manual setup and Reset
		"page-heatmap",          // the stock heatmap: sectors with their names, tiles in the seven steps, the card of the tile under the pointer
		"page-heatmap-crypto",   // the crypto coins' heatmap: no sectors, the steps at 3, 8 and 13 percent, CoinGecko named
	)
}

package shell

// The golden images of the watchlist's details, flags, sections and row menu (stage 4, PR 13;
// golden_watchlist_test.go has their poses).
func init() {
	addGoldenScenes(
		"watchlist-details",     // AAPL's details under the list: the head, the price, the session, the volumes, the key stats
		"watchlist-details-btc", // BTCUSDT's details scrolled to its headline and More news, the pointer on the headline
		"watchlist-seasonals",   // AAPL's seasonals: three years, the average, and the monthly table under them
		"watchlist-flags",       // three rows flagged red, green and blue; two rows selected with ⌘
		"watchlist-row-menu",    // a flagged row's menu: the row of seven discs under Flag, orange chosen
		"watchlist-sections",    // a list with a row before two sections, the second collapsed, the pointer on the first's heading
	)
}

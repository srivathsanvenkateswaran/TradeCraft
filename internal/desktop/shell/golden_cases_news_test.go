package shell

// The golden images of news, calendars, events and financials (stage 4, PR 15; golden_news_test.go has their
// poses). The pages' scenes show a page as a desktop tab or a browser address shows it, in all of the window.
func init() {
	addGoldenScenes(
		"calendars",           // the rail's Calendars open on Economic over the chart: day heads, the next event's badge, the importance marks
		"calendars-earnings",  // its Earnings pill: estimates, reported figures, a surprise each way, revenue
		"calendars-dividends", // its Dividends pill: the amount, the ex-dividend date at 600, the payment date
		"calendars-ipo",       // its IPO pill without a key: what is missing and why
		"events",              // AAPL with two earnings marks, a dividend, a split, news, and an economic event to come with its break
		"events-card",         // an earnings mark clicked: its card at the mark, the pointer beside it
		"settings-events",     // Settings › Events as it starts, the pointer on Events breaks
		"financials-study",    // AAPL with Total revenue in a pane of its own, stepping at the reports
		"page-newsflow",       // News Flow on the watchlist's headlines, the pointer beside the list
		"page-financials",     // AAPL's financials: the income statement, annual
	)
}

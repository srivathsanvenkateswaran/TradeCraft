package shell

// The golden images of alerts (golden_alerts_test.go has their poses).
func init() {
	addGoldenScenes(
		"alert-dialog",             // Create alert from the chart's price: Settings, as it opens
		"alert-dialog-drawing",     // from a Trendline: the line on the right side, the four triggers with the interval
		"alert-dialog-channel",     // Inside Channel with its two bounds, and a date for the expiry
		"alert-dialog-notify",      // the Notifications view as it starts
		"alert-dialog-message",     // the Message view, "Edit message"
		"alert-dialog-trigger",     // the Trigger row's menu: the two triggers with a line under each
		"alert-dialog-expiry",      // the Expiration row's menu: the six choices with their dates
		"alert-dialog-custom-date", // the popup Custom date opens
		"alerts-page",              // the rail's Alerts page with three alerts, newest first, the pointer on the second
		"alerts-log",               // its Log tab with two events
		"alerts-empty",             // the page with no alerts: its sentence and the Create alert button
		"settings-alerts",          // Settings › Alerts as it starts
		"alert-lines",              // two alert lines on the chart, with the header's Alert button
		"alert-toast",              // a fired alert's toast at the chart's bottom left
		"alert-toast-pile",         // three fires: the newest in front, two under it, the count and the × over them
		"alert-line-hover",         // the pointer on an alert's line: its label with the bin, the ring, the axis' tag
		"alert-delete",             // "Delete this alert?" from a row's bin
		"alerts-search",            // the page's search row with a word that two alerts have
		"alerts-log-unread",        // the Log after a fire: the count on the tab and the rail, the entry's blue fill
	)
}

package shell

// The golden images of alerts (golden_alerts_test.go has their poses).
func init() {
	addGoldenScenes(
		"alert-dialog",         // Create alert from the chart's price: Settings, as it opens
		"alert-dialog-drawing", // from a Trendline: the line on the right side, the four triggers with the interval
		"alert-dialog-channel", // Inside Channel with its two bounds, and a date for the expiry
		"alert-dialog-notify",  // the Notifications view as it starts
		"alert-dialog-message", // the Message view, "Edit message"
		"alerts-page",          // the rail's Alerts page with three alerts, newest first, the pointer on the second
		"alerts-log",           // its Log tab with two events
		"alerts-empty",         // the page with no alerts: its sentence and the Create alert button
		"settings-alerts",      // Settings › Alerts as it starts
		"alert-lines",          // two alert lines on the chart, with the header's Alert button
		"alert-toast",          // a fired alert's toast at the window's bottom right
	)
}

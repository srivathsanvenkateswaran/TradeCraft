package shell

// The golden images of alerts (golden_alerts_test.go has their poses).
func init() {
	addGoldenScenes(
		"alert-dialog",         // Create alert from the chart's price: Settings, as it opens
		"alert-dialog-drawing", // from a Trendline: the line on the right side, the four triggers with the interval
		"alert-dialog-channel", // Inside Channel with its two bounds, and a date for the expiry with its calendar open
		"alert-dialog-notify",  // the Notifications tab as it starts
	)
}

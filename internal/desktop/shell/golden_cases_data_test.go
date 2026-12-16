package shell

// The golden images of Settings › Data and freshness on screen (stage 4, PR 12; golden_data_test.go has
// their poses).
func init() {
	addGoldenScenes(
		"data-settings",         // Settings › Data on the host: Alpaca's key set and working, Massive's and Finnhub's not set
		"data-settings-typed",   // Finnhub's row with a key typed, shown as dots, and Save
		"data-settings-login",   // Upstox's row waiting for its login, with the field for the pasted address, and Angel One's code
		"data-settings-network", // the stored history and the host's Network part: the code, a paired browser and the warning
		"data-settings-paired",  // the section in a browser on another machine: masked keys, no fields, no Network part
	)
}

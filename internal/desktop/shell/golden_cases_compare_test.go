package shell

// The golden images of Compare (golden_compare_test.go has their poses).
func init() {
	addGoldenScenes(
		"compare-empty",  // the dialog with its field empty: Recent symbols over the defaults, the pointer on a row with its three pills
		"compare-dialog", // the dialog with the results of "eth", the second row under the pointer
		"compare-three",  // a chart with three compares, one on each scale, their legend rows and the symbol labels
	)
}

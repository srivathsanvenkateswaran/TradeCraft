package shell

// The golden images of the chart's right-click menus (golden_chartmenus_test.go has their poses).
func init() {
	addGoldenScenes(
		"chart-menu", // the chart's menu at a right click on the price pane, the pointer on Settings…
		"scale-menu", // the price scale's menu with Logarithmic picked and Auto off, the pointer on Indexed to 100
		"time-menu",  // the time scale's menu with the zones' submenu open, the pointer on UTC
	)
}

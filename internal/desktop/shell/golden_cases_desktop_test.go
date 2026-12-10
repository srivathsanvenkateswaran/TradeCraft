package shell

// The golden images of the desktop's own rows (golden_desktop_test.go has their poses).
func init() {
	addGoldenScenes(
		"desktop-menu",       // the main menu on a Mac: Dark theme, Launch at login (on) and Proxy…, the pointer on Proxy…
		"desktop-menu-color", // on Windows and Linux: the Color theme row with System checked, the pointer on Dark
		"proxy-dialog",       // the Proxy dialog with "ftp://proxy.example:8080", refused under the field
	)
}

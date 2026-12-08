package kit

// SetPlatform says whose editing keys text fields take and whose key names tooltips and menus print, for
// every window whose Host doesn't say another: "darwin" has ⌘ and ⌥, anything else Ctrl. The default is
// runtime.GOOS. A page calls it with the visitor's system before its first frame, since a program in a
// browser runs on "js" whatever the machine is.
func SetPlatform(goos string) { setGOOS(goos) }

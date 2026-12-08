package macmenu

// The Go functions that the menu bar's Objective-C in menu_darwin.go calls, on the main thread.

import "C"

//export tcMenuChosen
func tcMenuChosen(tag C.int) {
	if h, _, _ := handlers(); h != nil {
		h(Command(tag))
	}
}

//export tcMenuEnabled
func tcMenuEnabled(tag C.int) C.int {
	if _, e, _ := handlers(); e != nil && e(Command(tag)) {
		return 1
	}
	return 0
}

//export tcMenuChecked
func tcMenuChecked(tag C.int) C.int {
	if _, _, c := handlers(); c != nil && c(Command(tag)) {
		return 1
	}
	return 0
}

//export tcBuildBar
func tcBuildBar() { setMainMenu() }

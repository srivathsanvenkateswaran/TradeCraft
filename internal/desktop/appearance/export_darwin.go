package appearance

// The Go function that the notification's Objective-C in appearance_darwin.go calls, on the main thread. A
// file with //export may only declare C, not define it.

import "C"

//export tcAppearanceChanged
func tcAppearanceChanged(dark C.int) { changed(dark != 0) }

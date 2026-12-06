package chart

// scrollToCSS turns a Gio scroll delta into the CSS-pixel delta a browser wheel event would
// carry. On macOS Gio reports AppKit's scrolling delta in points times the backing scale
// (and a line-based mouse wheel as 10 points per line), so dividing by the scale gives
// points, which is what Chrome reports as deltaY.
func scrollToCSS(d, pxPerDp float64) float64 { return d / pxPerDp }

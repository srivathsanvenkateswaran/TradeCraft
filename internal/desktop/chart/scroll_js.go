package chart

// scrollToCSS turns a Gio scroll delta into the CSS-pixel delta of the browser's wheel event. In a page
// that is what Gio was given, times the device pixel ratio.
func scrollToCSS(d, pxPerDp float64) float64 { return d / pxPerDp }

package chart

// scrollToCSS turns a Gio scroll delta into the CSS-pixel delta a browser wheel event would
// carry. On Windows Gio passes WM_MOUSEWHEEL's distance through (120 per notch, whatever the
// display scale); Chrome reports a notch as 100 px once Lightweight Charts has corrected for
// its high-DPI bug.
func scrollToCSS(d, _ float64) float64 { return d * 100 / 120 }

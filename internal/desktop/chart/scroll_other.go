//go:build !darwin && !windows && !js

package chart

// scrollToCSS turns a Gio scroll delta into the CSS-pixel delta a browser wheel event would
// carry. Gio's X11 backend reports 10 per wheel notch; a browser reports about 100. Wayland
// passes surface-local distances. Neither has been checked against a browser.
func scrollToCSS(d, _ float64) float64 { return d * 10 }

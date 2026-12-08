//go:build js && wasm

package main

import (
	"math"
	"syscall/js"
)

// watchGestures gives pinch the steps of a trackpad's pinch in Safari: the factor since the last step, and
// where, in pixels of the window. ratio is the device pixel ratio.
//
// Chrome and Firefox report a pinch as wheel events, which Gio hears. Safari has events of its own, with
// the scale since the pinch began, and zooms the page unless they are cancelled. On an iPhone or an iPad
// the same events come beside the touches of two fingers, which zoom the chart already (package chart,
// touch.go), so while a finger is down they are only cancelled.
//
// target is the element with Gio's canvas, which the events pass on their way up.
func watchGestures(target js.Value, ratio func() float64, pinch func(factor float64, x, y float32)) {
	last, fingers := 1.0, 0
	for _, kind := range []string{"touchstart", "touchend", "touchcancel"} {
		listenTo(target, kind, func(e js.Value) { fingers = number(e.Get("touches").Get("length")) })
	}
	step := func(e js.Value) {
		e.Call("preventDefault")
		scale := float(e.Get("scale"))
		if text(e.Get("type")) == "gesturestart" {
			last = 1
		}
		if !(scale > 0) || math.IsInf(scale, 0) {
			return
		}
		factor, r := scale/last, ratio()
		last = scale
		if factor != 1 && fingers == 0 {
			pinch(factor, float32(float(e.Get("clientX"))*r), float32(float(e.Get("clientY"))*r))
		}
	}
	for _, kind := range []string{"gesturestart", "gesturechange", "gestureend"} {
		listenTo(target, kind, step)
	}
}

// pixelRatio is how many device pixels a CSS pixel has, as Gio asks for it.
func pixelRatio() float64 { return float(js.Global().Get("devicePixelRatio")) }

// float is a JavaScript value that is a number, or 0.
func float(v js.Value) float64 {
	if v.Type() != js.TypeNumber {
		return 0
	}
	return v.Float()
}

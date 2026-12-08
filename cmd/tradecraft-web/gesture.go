//go:build js && wasm

package main

import (
	"math"
	"syscall/js"
)

// countFingers says how many fingers are on the screen, of those that came down on target, the element with
// Gio's canvas, which its events pass on their way up.
func countFingers(target js.Value) func() int {
	fingers := 0
	for _, kind := range []string{"touchstart", "touchend", "touchcancel"} {
		listenTo(target, kind, func(e js.Value) { fingers = number(e.Get("targetTouches").Get("length")) })
	}
	return func() int { return fingers }
}

// muteMouse keeps the mouse's events from Gio while a finger is down. Gio numbers the fingers from 0, which
// is the mouse's number too, so it takes the mouse's position for the first finger's. And a mouse that
// nobody moves has events: Chrome sends one from where it rests when the page under it has changed. A tap
// on a button was then a press that left the button before its release, and no click.
func muteMouse(target js.Value, fingers func() int) {
	for _, kind := range []string{"mousemove", "mousedown", "mouseup"} {
		target.Call("addEventListener", kind, js.FuncOf(func(_ js.Value, args []js.Value) any {
			if fingers() > 0 {
				args[0].Call("stopPropagation")
			}
			return nil
		}), true) // on its way to the canvas
	}
}

// watchGestures gives pinch the steps of a trackpad's pinch in Safari: the factor since the last step, and
// where, in pixels of the window. ratio is the device pixel ratio.
//
// Chrome and Firefox report a pinch as wheel events, which Gio hears. Safari has events of its own, with
// the scale since the pinch began, and zooms the page unless they are cancelled. On an iPhone or an iPad
// the same events come beside the touches of two fingers, which zoom the chart already (package chart,
// touch.go), so while a finger is down they are only cancelled.
func watchGestures(target js.Value, fingers func() int, ratio func() float64, pinch func(factor float64, x, y float32)) {
	last := 1.0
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
		if factor != 1 && fingers() == 0 {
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

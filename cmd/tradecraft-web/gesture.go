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

// keepContextMenu keeps the browser's own menu from a right click on target, the element with Gio's canvas:
// the click is the app's, which opens a drawing's menu (Task D38) as TradingView's page does.
func keepContextMenu(target js.Value) {
	listenTo(target, "contextmenu", func(e js.Value) { e.Call("preventDefault") })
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

// followPress sees a press of the mouse's button on target to its end, and keeps from Gio until then that its
// text area has lost the browser's focus.
//
// Gio hears the mouse on its canvas only. While a button is down the browser tells the page of what happens
// outside it as well, but as the root element's: a drag stopped at the page's edge, and one that was let go
// there never ended, so that the chart followed the mouse with no button down. Such moves and releases are
// sent again as copies on the canvas.
//
// Gio takes the text area's blur for the window's, and a window that loses the focus cancels every press
// and drag. But a press on a row or a button takes the keyboard from a text field, which is what blurs the
// text area: with the cursor in a dialog's search field, a click on a result was cancelled before its
// release, and a finger scrolled nothing.
//
// When the window itself loses the focus, the press is over: its release may go to another program.
func followPress(window, target js.Value, area func() js.Value, fingers func() int) {
	var on js.Value // the canvas, while the button is down on it
	held := false
	down := func() bool { return on.Truthy() }
	window.Call("addEventListener", "blur", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if to := area(); (down() || fingers() > 0) && to.Truthy() && args[0].Get("target").Equal(to) {
			args[0].Call("stopPropagation") // on its way to the text area
			held = true
		}
		return nil
	}), true)
	pass := func() {
		held = false
		area().Call("dispatchEvent", js.Global().Get("Event").New("blur"))
	}
	release := func() {
		if !held || down() || fingers() > 0 {
			return
		}
		if to := area(); to.Get("ownerDocument").Get("activeElement").Equal(to) {
			held = false // with the focus back in the text area, Gio has missed nothing
			return
		}
		pass()
	}
	// cancel ends the press with no click. To Gio a touchcancel is the end of everything that is pressed,
	// also by the mouse. It doesn't bubble, so nobody else hears it.
	cancel := func() {
		on.Call("dispatchEvent", js.Global().Get("Event").New("touchcancel"))
		on = js.Value{}
	}

	listenTo(target, "mousedown", func(e js.Value) { on = e.Get("target") })
	for _, kind := range []string{"mousemove", "mouseup"} {
		window.Call("addEventListener", kind, js.FuncOf(func(_ js.Value, args []js.Value) any {
			e := args[0]
			if !down() || fingers() > 0 || e.Get("target").Equal(on) {
				return nil
			}
			if kind == "mouseup" {
				on.Call("dispatchEvent", copyMouse("mousemove", e)) // off the button that was pressed
			}
			on.Call("dispatchEvent", copyMouse(kind, e))
			return nil
		}), true)
	}
	// On its way up: after Gio has it, so that the release comes before the blur.
	listenTo(window, "mouseup", func(js.Value) { on = js.Value{}; release() })
	listenTo(window, "blur", func(e js.Value) { // after the text area's
		if !e.Get("target").Equal(window) {
			return
		}
		switch {
		case held && fingers() == 0:
			on = js.Value{}
			pass()
		case down():
			cancel()
		}
	})
	// The first finger ends the mouse's press, whose release Gio isn't told of then (muteMouse).
	target.Call("addEventListener", "touchstart", js.FuncOf(func(js.Value, []js.Value) any {
		if down() {
			cancel()
		}
		return nil
	}), true)
	listenTo(target, "touchend", func(js.Value) { release() })
	listenTo(target, "touchcancel", func(js.Value) { release() })
}

// copyMouse is an event of the mouse's with the place, the buttons and the modifiers of e. It doesn't bubble.
func copyMouse(kind string, e js.Value) js.Value {
	init := js.Global().Get("Object").New()
	for _, k := range []string{"clientX", "clientY", "button", "buttons", "altKey", "ctrlKey", "shiftKey", "metaKey"} {
		init.Set(k, e.Get(k))
	}
	init.Set("cancelable", true)
	return js.Global().Get("MouseEvent").New(kind, init)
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

// watchPointerKind tells the app whether the last pointer was a finger, by the pointerType of the browser's
// pointer events: "touch" is, and a mouse or a pen is not. The app takes a finger's reach for drawings and
// shows no hover for it (Task D70). The listener is on the capture phase, so that nothing that stops an
// event hides it, and it changes nothing of the event.
func watchPointerKind(window js.Value, set func(touch bool)) {
	last := ""
	for _, kind := range []string{"pointerdown", "pointermove"} {
		window.Call("addEventListener", kind, js.FuncOf(func(_ js.Value, args []js.Value) any {
			if t := text(args[0].Get("pointerType")); t != "" && t != last {
				last = t
				set(t == "touch")
			}
			return nil
		}), true)
	}
}

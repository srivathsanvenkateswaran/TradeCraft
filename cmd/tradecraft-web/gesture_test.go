//go:build js && wasm

package main

import (
	"math"
	"syscall/js"
	"testing"
)

// touches sends an event after which n fingers are down.
func touches(target js.Value, kind string, n int) {
	target.Call("dispatchEvent", event(kind, map[string]any{"targetTouches": map[string]any{"length": n}}))
}

// While a finger is down Gio hears nothing of the mouse, whose number is the first finger's.
func TestTheMouseIsMutedWhileAFingerIsDown(t *testing.T) {
	target := js.Global().Get("EventTarget").New()
	muteMouse(target, countFingers(target))
	passes := func(kind string) bool {
		e, stopped := event(kind, nil), false
		e.Set("stopPropagation", js.FuncOf(func(js.Value, []js.Value) any {
			stopped = true
			return nil
		}))
		target.Call("dispatchEvent", e)
		return !stopped
	}
	for _, c := range []struct {
		kind   string
		n      int
		passes bool
	}{
		{"touchend", 0, true}, {"touchstart", 1, false}, {"touchstart", 2, false}, {"touchend", 1, false},
		{"touchend", 0, true}, {"touchstart", 1, false}, {"touchcancel", 0, true},
	} {
		touches(target, c.kind, c.n)
		for _, kind := range []string{"mousemove", "mousedown", "mouseup"} {
			if got := passes(kind); got != c.passes {
				t.Errorf("after a %s with %d fingers left, %s reaches Gio: %v, want %v", c.kind, c.n, kind, got, c.passes)
			}
		}
	}
}

// Gio hears that its text area was blurred when the press that did it is over, and not at all when the text
// area has the focus again by then.
func TestABlurWaitsForTheRelease(t *testing.T) {
	if !js.Global().Get("MouseEvent").Truthy() {
		js.Global().Set("MouseEvent", js.Global().Get("Event"))
		t.Cleanup(func() { js.Global().Delete("MouseEvent") })
	}
	newTarget := js.Global().Get("EventTarget").New
	window, target, area := newTarget(), newTarget(), newTarget()
	doc := js.Global().Get("Object").New()
	doc.Set("activeElement", js.Null())
	area.Set("ownerDocument", doc)
	replayed := 0
	listenTo(area, "blur", func(js.Value) { replayed++ })
	followPress(window, target, func() js.Value { return area }, countFingers(target))
	// blur is the browser's event for the element on, on its way there. Nothing but followPress passes it on.
	blur := func(on js.Value) (passes bool) {
		e := event("blur", nil)
		js.Global().Get("Object").Call("defineProperty", e, "target", map[string]any{"value": on})
		passes = true
		e.Set("stopPropagation", js.FuncOf(func(js.Value, []js.Value) any {
			passes = false
			return nil
		}))
		window.Call("dispatchEvent", e)
		return passes
	}
	want := func(when string, n int) {
		t.Helper()
		if replayed != n {
			t.Errorf("%s: Gio heard %d late blurs, want %d", when, replayed, n)
		}
		replayed = 0
	}
	mouse := func(on js.Value, kind string) { on.Call("dispatchEvent", event(kind, nil)) }

	if !blur(area) {
		t.Error("a blur with nothing pressed is held")
	}
	mouse(target, "mousedown")
	if blur(area) {
		t.Error("a blur while the button is down isn't held")
	}
	want("the button is down", 0)
	mouse(window, "mouseup")
	want("the button is up", 1)
	mouse(target, "mousedown")
	mouse(window, "mouseup")
	want("a press that blurred nothing", 0)

	// The window itself goes: there may be no release.
	mouse(target, "mousedown")
	blur(area)
	if !blur(window) {
		t.Error("the window's own blur is held")
	}
	want("the window went with the button down", 1)
	mouse(window, "mouseup")
	want("a release after the window went", 0)

	touches(target, "touchstart", 1)
	touches(target, "touchstart", 2)
	if blur(area) {
		t.Error("a blur while fingers are down isn't held")
	}
	touches(target, "touchend", 1)
	want("one finger is still down", 0)
	touches(target, "touchend", 0)
	want("the fingers are up", 1)
	touches(target, "touchstart", 1)
	blur(area)
	touches(target, "touchcancel", 0)
	want("the finger was taken away", 1)

	mouse(target, "mousedown")
	blur(area)
	doc.Set("activeElement", area) // the press was on another field
	mouse(window, "mouseup")
	want("the text area has the focus again", 0)
}

// Safari's scale counts from the pinch's start, and each step of the app's from the last one. Every event
// is cancelled, or Safari zooms the page.
func TestSafarisPinch(t *testing.T) {
	type step struct {
		factor float64
		x, y   float32
	}
	var got []step
	target := js.Global().Get("EventTarget").New()
	watchGestures(target, countFingers(target), func() float64 { return 2 }, func(factor float64, x, y float32) {
		got = append(got, step{factor, x, y})
	})
	send := func(kind string, scale float64) {
		t.Helper()
		e := event(kind, map[string]any{"scale": scale, "clientX": 300.5, "clientY": 200})
		target.Call("dispatchEvent", e)
		if !e.Get("defaultPrevented").Bool() {
			t.Errorf("%s with scale %v isn't cancelled", kind, scale)
		}
	}
	want := func(when string, factors ...float64) {
		t.Helper()
		if len(got) != len(factors) {
			t.Fatalf("%s: the steps are %v, want the factors %v", when, got, factors)
		}
		for i, s := range got {
			if math.Abs(s.factor-factors[i]) > 1e-9 || s.x != 601 || s.y != 400 {
				t.Errorf("%s: step %d is %v, want %v at (601, 400)", when, i, s, factors[i])
			}
		}
		got = nil
	}

	send("gesturestart", 1)
	send("gesturechange", 1.25)
	send("gesturechange", 1.5)
	send("gesturechange", 1.5)
	send("gesturechange", 0.75)
	send("gestureend", 0.75)
	want("a pinch", 1.25, 1.2, 0.5)

	send("gesturestart", 1)
	send("gesturechange", 1.1)
	want("the next one starts from 1", 1.1)

	send("gesturechange", 0)
	send("gesturechange", math.NaN())
	send("gesturechange", math.Inf(1))
	send("gesturechange", 1.21)
	want("a scale that is none is left out", 1.1)

	// Two fingers on an iPad are the chart's own.
	touches(target, "touchstart", 1)
	touches(target, "touchstart", 2)
	send("gesturestart", 1)
	send("gesturechange", 2)
	touches(target, "touchend", 1)
	send("gestureend", 2)
	touches(target, "touchend", 0)
	want("with fingers on the screen")
	send("gesturestart", 1)
	send("gesturechange", 2)
	want("after they lifted", 2)
}

// A right click on the canvas opens the app's menus and not the browser's own.
func TestTheBrowsersMenuIsKeptAway(t *testing.T) {
	target := js.Global().Get("EventTarget").New()
	keepContextMenu(target)
	e, prevented := event("contextmenu", nil), false
	e.Set("preventDefault", js.FuncOf(func(js.Value, []js.Value) any {
		prevented = true
		return nil
	}))
	target.Call("dispatchEvent", e)
	if !prevented {
		t.Error("the browser's menu isn't kept away")
	}
}

// The app hears when the pointer changes from a mouse to a finger and back, once for each change, by the
// pointerType of the events that the page gets.
func TestThePointerKindIsToldWhenItChanges(t *testing.T) {
	window := js.Global().Get("EventTarget").New()
	var got []bool
	watchPointerKind(window, func(touch bool) { got = append(got, touch) })
	for _, c := range []struct{ kind, pointer string }{
		{"pointermove", "mouse"}, {"pointermove", "mouse"}, {"pointerdown", "touch"}, {"pointermove", "touch"},
		{"pointerdown", "touch"}, {"pointermove", "pen"}, {"pointerdown", "mouse"}, {"pointermove", ""},
	} {
		window.Call("dispatchEvent", event(c.kind, map[string]any{"pointerType": c.pointer}))
	}
	want := []bool{false, true, false, false}
	if len(got) != len(want) {
		t.Fatalf("the app was told %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("the app was told %v, want %v", got, want)
		}
	}
}

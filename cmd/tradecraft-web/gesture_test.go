//go:build js && wasm

package main

import (
	"math"
	"syscall/js"
	"testing"
)

// Safari's scale counts from the pinch's start, and each step of the app's from the last one. Every event
// is cancelled, or Safari zooms the page.
func TestSafarisPinch(t *testing.T) {
	type step struct {
		factor float64
		x, y   float32
	}
	var got []step
	target := js.Global().Get("EventTarget").New()
	watchGestures(target, func() float64 { return 2 }, func(factor float64, x, y float32) {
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
	touches := func(kind string, n int) {
		target.Call("dispatchEvent", event(kind, map[string]any{"touches": map[string]any{"length": n}}))
	}
	touches("touchstart", 1)
	touches("touchstart", 2)
	send("gesturestart", 1)
	send("gesturechange", 2)
	touches("touchend", 1)
	send("gestureend", 2)
	touches("touchend", 0)
	want("with fingers on the screen")
	send("gesturestart", 1)
	send("gesturechange", 2)
	want("after they lifted", 2)
}

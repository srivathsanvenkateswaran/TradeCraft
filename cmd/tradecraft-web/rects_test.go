//go:build js && wasm

package main

import (
	"image"
	"syscall/js"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
)

// tcRects has the header's Settings button where the window has it, in CSS pixels, and a label.
func TestRectsWhenTheAddressAsks(t *testing.T) {
	sh, _ := openPage(t, fakeServer{})
	window := js.Global().Get("Object").New()
	r := newRects(window, "?symbol=US%3AKO&debug=rects", func() float64 { return 2 })
	if n := window.Call("tcRects").Length(); n != 0 {
		t.Errorf("%d rectangles before the first frame", n)
	}
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) {
		r.frame(gtx.Source)
		sh.Layout(gtx)
	})
	got := map[string]js.Value{}
	list := window.Call("tcRects")
	for i := range list.Length() {
		e := list.Index(i)
		got[e.Get("kind").String()+" "+e.Get("name").String()] = e
	}
	want, ok := w.FindButton("Settings")
	b := got["button Settings"]
	if !ok || b.IsUndefined() {
		t.Fatalf("no Settings button: %v", got)
	}
	if b.Get("x").Float() != float64(want.Min.X)/2 || b.Get("h").Float() != float64(want.Dy())/2 {
		t.Errorf("Settings is at %v, %v high, and in the window at %v", b.Get("x"), b.Get("h"), want)
	}
	if got["label BTCUSDT"].IsUndefined() {
		t.Error("no label BTCUSDT")
	}
}

// A page whose address doesn't ask has no tcRects and reads no frame twice.
func TestNoRectsWithoutTheAddressAsking(t *testing.T) {
	for _, query := range []string{"", "?symbol=US%3AKO", "?debug=", "?debug=1", "?rects"} {
		window := js.Global().Get("Object").New()
		r := newRects(window, query, nil)
		if r != nil || !window.Get("tcRects").IsUndefined() {
			t.Errorf("%q gave the page tcRects", query)
		}
		r.frame(input.Source{})
	}
}

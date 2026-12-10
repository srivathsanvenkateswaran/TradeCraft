//go:build js && wasm

package main

import (
	_ "embed"
	"image"
	"image/color"
	"reflect"
	"syscall/js"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

//go:embed testdata/webgl.js
var fakeWebGL string

// Gio's own renderer uses one ArrayBuffer for the vertices of all paths. It asks for something that only
// keepUploadBuffer gives an ArrayBuffer, so another version of Gio can need something else. The page would
// draw the same without it, only slower.
func TestGioUsesItsUploadBufferAgain(t *testing.T) {
	keepUploadBuffer(js.Global())
	webgl := js.Global().Call("eval", fakeWebGL)
	defer webgl.Call("close")
	gl := webgl.Get("context")
	api := gpu.OpenGL{}
	ctx := reflect.ValueOf(&api).Elem().FieldByName("Context") // its type is Gio's own
	ctx.Set(reflect.ValueOf(gl).Convert(ctx.Type()))
	g, err := gpu.New(api)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Release()

	var ops op.Ops
	frame := func(n int) (uploads, buffers int) {
		before := [2]int{gl.Get("uploads").Int(), gl.Get("buffers").Int()}
		ops.Reset()
		for i := range 20 { // each a path that Gio hasn't drawn yet
			var p clip.Path
			p.Begin(&ops)
			p.MoveTo(f32.Pt(float32(n), float32(i)))
			p.LineTo(f32.Pt(50, float32(i+20)))
			p.LineTo(f32.Pt(float32(n), 60))
			p.Close()
			paint.FillShape(&ops, color.NRGBA{R: 255, A: 255}, clip.Outline{Path: p.End()}.Op())
		}
		if err := g.Frame(&ops, nil, image.Pt(100, 100)); err != nil {
			t.Fatal(err)
		}
		return gl.Get("uploads").Int() - before[0], gl.Get("buffers").Int() - before[1]
	}
	frame(0)
	for n := 1; n < 4; n++ {
		if uploads, buffers := frame(n); uploads < 20 || buffers > 0 {
			t.Errorf("frame %d: %d ArrayBuffers were made for %d uploads, want none for 20 or more", n, buffers, uploads)
		}
	}
}

// A browser that doesn't let the page change ArrayBuffer still shows it.
func TestAFrozenArrayBuffer(t *testing.T) {
	window := js.Global().Call("eval", `({ Object, Reflect, ArrayBuffer: class { get byteLength() { return 1 } } })`)
	js.Global().Get("Object").Call("freeze", window.Get("ArrayBuffer").Get("prototype"))
	keepUploadBuffer(window) // doesn't panic
}

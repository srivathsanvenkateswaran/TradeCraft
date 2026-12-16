package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/shell"
)

// A tab's shell has the binary's part of a snapshot, which draws the ops it is given off screen, before it
// returns: a red square recorded in a frame's ops comes back as a PNG of the size asked for, red, also when
// the frame's ops are reset right after. A machine that can't draw without a window (a test
// runner without a renderer) skips the drawing.
func TestSnapshotsAreWired(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.wins[0].show(0)
	screens[0].Frame()
	var cfg shell.Config
	for _, f := range wirings {
		f(&cfg, d, d.wins[0].tabs[0])
	}
	if cfg.Images == nil {
		t.Fatal("the shell has no way to draw the chart's image")
	}
	// As the shell does it: the square is recorded in the frame's ops, and the picture's ops play it back.
	frame, ops := new(op.Ops), new(op.Ops)
	m := op.Record(frame)
	paint.FillShape(frame, color.NRGBA{R: 255, A: 255}, clip.Rect{Max: image.Pt(40, 30)}.Op())
	m.Stop().Add(ops)
	type result struct {
		png []byte
		err error
	}
	got := make(chan result, 1)
	cfg.Images.Render(ops, image.Pt(40, 30), image.Rect(10, 10, 50, 40), func(png []byte, err error) { got <- result{png, err} })
	frame.Reset() // the window's next frame
	select {
	case r := <-got:
		if r.err != nil {
			t.Skipf("this machine draws nothing without a window: %v", r.err)
		}
		img, err := png.Decode(bytes.NewReader(r.png))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != image.Pt(40, 30) {
			t.Fatalf("the image is %v", img.Bounds().Size())
		}
		if r, g, b, _ := img.At(20, 15).RGBA(); r>>8 < 250 || g>>8 > 5 || b>>8 > 5 {
			t.Errorf("the middle pixel is %d %d %d, want red", r>>8, g>>8, b>>8)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the image didn't come")
	}
}

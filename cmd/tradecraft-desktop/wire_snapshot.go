package main

import (
	"bytes"
	"image"
	"image/png"

	"gioui.org/gpu/headless"
	"gioui.org/op"

	"tradecraft/internal/desktop/clipimage"
	"tradecraft/internal/desktop/shell"
)

// The chart's picture: the shell records the charts' drawing, and this draws it off screen, without a window,
// with the renderer the app's windows have (gioui.org/gpu/headless), so that the shell itself links none. The
// clipboard is each system's own (internal/desktop/clipimage).

func init() {
	addWiring(func(c *shell.Config, _ *desktop, _ *deskTab) { c.Images = deskImages{} })
}

// deskImages is the shell's Images.
type deskImages struct{}

// Render draws ops on a goroutine of its own, since a picture of a large grid takes a moment, and gives done
// the PNG. The ops are the snapshot's alone.
func (deskImages) Render(ops *op.Ops, size image.Point, _ image.Rectangle, done func(png []byte, err error)) {
	go func() { done(drawPNG(ops, size)) }()
}

func (deskImages) Copy(png []byte) error { return clipimage.Copy(png) }

func (deskImages) CanCopy() (bool, string) { return clipimage.Available() }

// drawPNG draws ops in an image of size px and encodes it.
func drawPNG(ops *op.Ops, size image.Point) ([]byte, error) {
	w, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		return nil, err
	}
	defer w.Release()
	if err := w.Frame(ops); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := w.Screenshot(img); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

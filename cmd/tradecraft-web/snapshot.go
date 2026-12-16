//go:build js && wasm

package main

import (
	"errors"
	"image"
	"sync"
	"syscall/js"

	"gioui.org/op"

	"tradecraft/internal/desktop/shell"
)

// The chart's picture in a page. A page has no renderer to draw the shell's ops with a second time, so the
// picture is read from Gio's canvas: the rectangle of the chart area, right after the frame that the shell
// asked in is drawn, while the canvas still holds it. It has what the page shows over the charts at that
// moment. Download image is the page's download (files.go); Copy image is the browser's ClipboardItem, which
// a page has at localhost and over https, and not at a LAN address.

func init() {
	addWiring(func(c *shell.Config, _ *pageParts) { c.Images = pageImages{} })
}

// capture is a picture that waits for its frame to be drawn.
type capture struct {
	rect image.Rectangle
	done func(png []byte, err error)
}

var (
	capturesMu sync.Mutex
	captures   []capture
)

// pageImages is the shell's Images.
type pageImages struct{}

// Render notes the rectangle: takeCaptures reads it once the frame is drawn.
func (pageImages) Render(_ *op.Ops, _ image.Point, rect image.Rectangle, done func(png []byte, err error)) {
	capturesMu.Lock()
	captures = append(captures, capture{rect, done})
	capturesMu.Unlock()
}

// takeCaptures reads the pictures asked for in the frame that was just drawn. It is called right after the
// frame, in the same turn of the browser's loop: later the canvas may be cleared.
func takeCaptures() {
	capturesMu.Lock()
	list := captures
	captures = nil
	capturesMu.Unlock()
	for _, c := range list {
		readCanvas(c)
	}
}

// readCanvas copies c's rectangle of Gio's canvas to a canvas of its own and encodes that as PNG.
func readCanvas(c capture) {
	doc := js.Global().Get("document")
	src := doc.Call("querySelector", "#giowindow canvas")
	if !src.Truthy() || c.rect.Empty() {
		c.done(nil, errors.New("the page has no canvas to read"))
		return
	}
	w, h := c.rect.Dx(), c.rect.Dy()
	part := doc.Call("createElement", "canvas")
	part.Set("width", w)
	part.Set("height", h)
	ctx := part.Call("getContext", "2d")
	if !ctx.Truthy() {
		c.done(nil, errors.New("the browser gave no canvas to draw the image in"))
		return
	}
	ctx.Call("drawImage", src, c.rect.Min.X, c.rect.Min.Y, w, h, 0, 0, w, h)
	var onBlob, onBuffer, onError js.Func
	free := func() {
		onBlob.Release()
		onBuffer.Release()
		onError.Release()
	}
	onBuffer = js.FuncOf(func(_ js.Value, args []js.Value) any {
		bytes := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, bytes.Get("length").Int())
		js.CopyBytesToGo(data, bytes)
		free()
		go c.done(data, nil)
		return nil
	})
	onError = js.FuncOf(func(_ js.Value, args []js.Value) any {
		free()
		go c.done(nil, errors.New("the browser couldn't encode the image"))
		return nil
	})
	onBlob = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 || !args[0].Truthy() {
			free()
			go c.done(nil, errors.New("the browser couldn't encode the image"))
			return nil
		}
		args[0].Call("arrayBuffer").Call("then", onBuffer, onError)
		return nil
	})
	part.Call("toBlob", onBlob, "image/png")
}

// CanCopy is whether the browser has ClipboardItem and the clipboard here.
func (pageImages) CanCopy() (bool, string) {
	g := js.Global()
	if g.Get("ClipboardItem").Truthy() && g.Get("navigator").Get("clipboard").Truthy() {
		return true, ""
	}
	return false, "This browser copies an image only from a page at localhost or over https."
}

// Copy writes the PNG to the clipboard and waits for the browser's answer.
func (p pageImages) Copy(png []byte) error {
	if ok, hint := p.CanCopy(); !ok {
		return errors.New(hint)
	}
	g := js.Global()
	bytes := g.Get("Uint8Array").New(len(png))
	js.CopyBytesToJS(bytes, png)
	blob := g.Get("Blob").New(js.ValueOf([]any{bytes}), map[string]any{"type": "image/png"})
	item := g.Get("ClipboardItem").New(map[string]any{"image/png": blob})
	result := make(chan error, 1)
	var ok, failed js.Func
	ok = js.FuncOf(func(js.Value, []js.Value) any { result <- nil; return nil })
	failed = js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "the browser refused the copy"
		if len(args) > 0 && args[0].Get("message").Truthy() {
			msg = args[0].Get("message").String()
		}
		result <- errors.New(msg)
		return nil
	})
	g.Get("navigator").Get("clipboard").Call("write", js.ValueOf([]any{item})).Call("then", ok, failed)
	err := <-result
	ok.Release()
	failed.Release()
	return err
}

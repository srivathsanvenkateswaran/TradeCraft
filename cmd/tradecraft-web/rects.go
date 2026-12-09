//go:build js && wasm

package main

import (
	"net/url"
	"reflect"
	"strings"
	"syscall/js"

	"gioui.org/io/input"
	"gioui.org/io/semantic"
)

// rects is window.tcRects(), which a page has when its address has ?debug=rects: the last frame's buttons and
// labels and where they are, to put beside getBoundingClientRect on tradingview.com. The chart's own texts
// aren't among them. Its methods do nothing on a nil one, which is the page without it.
type rects struct {
	router *input.Router // the window's
	ratio  func() float64
}

// newRects offers tcRects on window if the query of the page's address asks for it. ratio is the device
// pixels of a CSS pixel.
func newRects(window js.Value, query string, ratio func() float64) *rects {
	q, _ := url.ParseQuery(strings.TrimPrefix(query, "?"))
	if q.Get("debug") != "rects" {
		return nil
	}
	r := &rects{ratio: ratio}
	window.Set("tcRects", js.FuncOf(func(js.Value, []js.Value) any { return r.list() }))
	return r
}

// frame is told the source of each frame's events, whose router has the window's semantics. Gio has no other
// way to it: a router of our own that read the frame again would leave out everything that takes events.
func (r *rects) frame(src input.Source) {
	if r != nil {
		r.router = (*input.Router)(reflect.ValueOf(src).FieldByName("r").UnsafePointer())
	}
}

// list is the last frame's buttons, labels and other named things in the order they are drawn, each with its
// rectangle in CSS pixels.
func (r *rects) list() []any {
	out := []any{}
	if r.router == nil {
		return out
	}
	px := r.ratio()
	var add func(n input.SemanticNode)
	add = func(n input.SemanticNode) {
		d := n.Desc
		name, kind := d.Description, "named"
		if d.Class == semantic.Button {
			kind = "button"
		} else if d.Label != "" {
			name, kind = d.Label, "label"
		}
		if name != "" {
			out = append(out, map[string]any{
				"name": name, "kind": kind, "on": d.Selected,
				"x": float64(d.Bounds.Min.X) / px, "y": float64(d.Bounds.Min.Y) / px,
				"w": float64(d.Bounds.Dx()) / px, "h": float64(d.Bounds.Dy()) / px,
			})
		}
		for _, c := range n.Children {
			add(c)
		}
	}
	for _, n := range r.router.AppendSemantics(nil)[:1] {
		add(n)
	}
	return out
}

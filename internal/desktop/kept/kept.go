// Package kept keeps the paths of shapes that the window draws in frame after frame, so that Gio's renderer
// builds a vertex buffer for each once instead of in every frame.
//
// Gio v0.10.3 keeps a path's vertex buffer under the op list the path is recorded in, its place there and the
// list's version (gpu.go, opCache), and frees it after a frame that doesn't draw it. A path recorded into the
// frame's own ops is a new one in every frame, as the frame's ops are reset: with 16 charts that was some 150
// paths a frame, 4 s of 10 in Metal's newBuffer and CFRelease while the pointer moved
// (docs/desktop-perf.md, "Stage 3: many charts"). A path from here is recorded once, into an op list of its
// own that is never reset, and drawn with the same coordinates and transform as before, so its pixels are the
// same.
//
// Draw a kept path only at whole-pixel offsets. Gio bakes the fraction of an offset into a path's vertices but
// leaves it out of the key it keeps them under, so a path drawn at two different fractions would be drawn the
// second time with the vertices of the first.
package kept

import (
	"image"
	"sync"

	"gioui.org/op"
	"gioui.org/op/clip"
)

// Paths is a set of kept paths by a key that says everything the path is made from. It keeps those used since
// it last had max new ones, and those used in the max before; so a path that is drawn in every frame stays,
// and those of a label that moves go after a while. Its methods may be called from any goroutine: each
// window lays out on its own.
type Paths[K comparable] struct {
	max int

	mu       sync.Mutex
	cur, old map[K]clip.PathSpec
}

// New is a Paths that keeps the paths of at least the last max keys.
func New[K comparable](max int) *Paths[K] { return &Paths[K]{max: max} }

// Path is the path of key: the kept one, or else the one that build records into the op list it gets, which
// is then kept. build gets an op list of its own for each path, which nothing changes after it returns.
func (p *Paths[K]) Path(key K, build func(o *op.Ops) clip.PathSpec) clip.PathSpec {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.cur[key]; ok {
		return s
	}
	s, ok := p.old[key]
	if !ok {
		s = build(new(op.Ops))
	}
	if p.cur == nil || len(p.cur) >= p.max {
		p.old, p.cur = p.cur, make(map[K]clip.PathSpec, p.max)
	}
	p.cur[key] = s
	return s
}

// Len is how many paths it keeps.
func (p *Paths[K]) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.cur) + len(p.old)
}

// rrects are the kept rounded rectangles of the whole app. A window has a few hundred that stay where they
// are, and the labels on the axes move with the pointer, a few dozen new ones in a frame with 16 charts.
var rrects = New[clip.RRect](4096)

// RRect is rr.Op(ops) with rr's path kept: the same path, in the same place.
func RRect(rr clip.RRect) clip.Op {
	if rr.SE == 0 && rr.SW == 0 && rr.NW == 0 && rr.NE == 0 {
		return clip.Rect(rr.Rect).Op()
	}
	return clip.Outline{Path: rrects.Path(rr, rr.Path)}.Op()
}

// RRectPath is rr.Path(ops) kept: the outline of rr, as for a stroke along it.
func RRectPath(rr clip.RRect) clip.PathSpec { return rrects.Path(rr, rr.Path) }

// ellipses are the kept ellipses of the whole app: the loading dots and the tabs' colour marks.
var ellipses = New[image.Rectangle](256)

// Ellipse is clip.Ellipse(r).Op(ops) with its path kept.
func Ellipse(r image.Rectangle) clip.Op {
	return clip.Outline{Path: ellipses.Path(r, clip.Ellipse(r).Path)}.Op()
}

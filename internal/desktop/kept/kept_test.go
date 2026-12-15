package kept

import (
	"image"
	"sync"
	"testing"

	"gioui.org/op"
	"gioui.org/op/clip"
)

func box(i int) clip.RRect {
	return clip.RRect{Rect: image.Rect(i, 0, i+20, 10), NE: 2, SE: 2}
}

// A path is built once for its key, and the same one is given back after that.
func TestAPathIsBuiltOnce(t *testing.T) {
	p := New[clip.RRect](8)
	builds := 0
	build := func(rr clip.RRect) func(o *op.Ops) clip.PathSpec {
		return func(o *op.Ops) clip.PathSpec { builds++; return rr.Path(o) }
	}
	a := p.Path(box(1), build(box(1)))
	b := p.Path(box(1), build(box(1)))
	if builds != 1 || a != b {
		t.Fatalf("%d builds, the same path: %v", builds, a == b)
	}
	if c := p.Path(box(2), build(box(2))); c == a || builds != 2 {
		t.Fatalf("another key: %d builds, the same path: %v", builds, c == a)
	}
}

// A path that is used keeps being kept however many others come and go; one that isn't goes after twice max
// others.
func TestPathsInUseStay(t *testing.T) {
	const max = 8
	p := New[clip.RRect](max)
	builds := map[clip.RRect]int{}
	get := func(rr clip.RRect) clip.PathSpec {
		return p.Path(rr, func(o *op.Ops) clip.PathSpec { builds[rr]++; return rr.Path(o) })
	}
	get(box(-1)) // used once
	for i := range 100 {
		get(box(0)) // used in every frame
		get(box(i + 1))
	}
	if builds[box(0)] != 1 {
		t.Errorf("the path in use was built %d times", builds[box(0)])
	}
	get(box(-1))
	if builds[box(-1)] != 2 {
		t.Errorf("the path used once was built %d times, want it gone and built again", builds[box(-1)])
	}
	if n := p.Len(); n > 2*max {
		t.Errorf("%d paths kept, over %d", n, 2*max)
	}
}

// RRect is the rectangle's own op where it has no rounding, and its kept path where it has.
func TestRRect(t *testing.T) {
	r := image.Rect(1, 2, 30, 40)
	if got, want := RRect(clip.RRect{Rect: r}), clip.Rect(r).Op(); got != want {
		t.Errorf("a rectangle without rounding: %v, want %v", got, want)
	}
	if RRect(box(3)) != RRect(box(3)) {
		t.Error("the same rounded rectangle has another op")
	}
	if RRectPath(box(4)) != RRectPath(box(4)) {
		t.Error("the same rounded rectangle has another path")
	}
}

// Windows lay out on goroutines of their own and share the kept paths.
func TestPathsFromManyGoroutines(t *testing.T) {
	p := New[clip.RRect](16)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				rr := box((g + i) % 40)
				p.Path(rr, rr.Path)
			}
		})
	}
	wg.Wait()
}

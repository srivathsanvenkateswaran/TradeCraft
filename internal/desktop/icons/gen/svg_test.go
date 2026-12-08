package main

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"
)

// ends are the points the segments of a path end at, a closing one at its subpath's start.
func ends(segs []segment) []point {
	var out []point
	var start point
	for _, s := range segs {
		switch s.verb {
		case move:
			start = s.pts[0]
			out = append(out, start)
		case line:
			out = append(out, s.pts[0])
		case cubic:
			out = append(out, s.pts[2])
		case closePath:
			out = append(out, start)
		}
	}
	return out
}

func subpaths(segs []segment) int {
	n := 0
	for _, s := range segs {
		if s.verb == move {
			n++
		}
	}
	return n
}

func near(a, b point, tol float64) bool { return math.Hypot(a.x-b.x, a.y-b.y) <= tol }

func TestParsePath(t *testing.T) {
	t.Run("relative lines", func(t *testing.T) {
		segs, err := parsePath("M3 17l5-6 4 3 6-8 3 3")
		if err != nil {
			t.Fatal(err)
		}
		want := []point{{3, 17}, {8, 11}, {12, 14}, {18, 6}, {21, 9}}
		got := ends(segs)
		if len(got) != len(want) {
			t.Fatalf("%d points, want %d: %v", len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("point %d is %v, want %v", i, got[i], want[i])
			}
		}
	})
	t.Run("two subpaths", func(t *testing.T) {
		segs, err := parsePath("M12 4v11M7 10l5 5 5-5")
		if err != nil {
			t.Fatal(err)
		}
		if n := subpaths(segs); n != 2 {
			t.Fatalf("%d subpaths, want 2", n)
		}
		want := []point{{12, 4}, {12, 15}, {7, 10}, {12, 15}, {17, 10}}
		got := ends(segs)
		if len(got) != len(want) {
			t.Fatalf("%v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("point %d is %v, want %v", i, got[i], want[i])
			}
		}
	})
	t.Run("arcs", func(t *testing.T) {
		// The moon of web/index.html: a large arc and a small one the other way round.
		segs, err := parsePath("M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z")
		if err != nil {
			t.Fatal(err)
		}
		var cubics, closes int
		var last point
		for _, s := range segs {
			switch s.verb {
			case cubic:
				cubics++
				last = s.pts[2]
			case closePath:
				closes++
			case line:
				t.Errorf("a line to %v in a path of arcs", s.pts[0])
			}
		}
		// 8 units between the ends on a radius of 8 is more than three quarters of a turn the long way
		// round, and 6.5 on 6.5 less than a quarter.
		if cubics < 4 || cubics > 6 || closes != 1 {
			t.Errorf("%d cubics and %d closes", cubics, closes)
		}
		if !near(last, point{20, 14.5}, 1e-9) {
			t.Errorf("the arcs end at %v, want (20, 14.5)", last)
		}
		// Every piece stays on its circle: the first arc's centre is 8 from both of its ends.
		first := segs[1]
		mid := bezier(point{20, 14.5}, first.pts[0], first.pts[1], first.pts[2], 0.5)
		// The centre is on the chord's bisector, sqrt(8² - (chord/2)²) from its middle, on the side that
		// makes the long way round go clockwise.
		c := point{12.6434, 11.3566}
		if d := math.Hypot(mid.x-c.x, mid.y-c.y); math.Abs(d-8) > 0.01 {
			t.Errorf("the middle of the first piece is %.4f from the centre, want 8", d)
		}
	})
	t.Run("an arc's end", func(t *testing.T) {
		for _, d := range []string{
			"M4 12a8 8 0 1 0 3-6.2", "M6 16V11a6 6 0 1 1 12 0v5", "M2 2a3 5 30 0 1 7 4", "M2 2a1 1 0 0 0 20 0",
			"M10 10a2 2 0 01-2.8 2.8", // flags without a space between them
		} {
			segs, err := parsePath(d)
			if err != nil {
				t.Fatalf("%s: %v", d, err)
			}
			var want point
			switch d {
			case "M4 12a8 8 0 1 0 3-6.2":
				want = point{7, 5.8}
			case "M6 16V11a6 6 0 1 1 12 0v5":
				want = point{18, 16}
			case "M2 2a3 5 30 0 1 7 4":
				want = point{9, 6}
			case "M2 2a1 1 0 0 0 20 0":
				want = point{22, 2}
			default:
				want = point{7.2, 12.8}
			}
			got := ends(segs)
			if !near(got[len(got)-1], want, 1e-9) {
				t.Errorf("%s ends at %v, want %v", d, got[len(got)-1], want)
			}
			for _, s := range segs {
				for _, p := range s.pts {
					if math.IsNaN(p.x) || math.IsNaN(p.y) {
						t.Fatalf("%s has a point that isn't a number", d)
					}
				}
			}
		}
	})
	t.Run("a half circle is round", func(t *testing.T) {
		segs, err := parsePath("M2 12a10 10 0 0 1 20 0")
		if err != nil {
			t.Fatal(err)
		}
		from := point{2, 12}
		for _, s := range segs[1:] {
			for _, at := range []float64{0.25, 0.5, 0.75, 1} {
				p := bezier(from, s.pts[0], s.pts[1], s.pts[2], at)
				if d := math.Hypot(p.x-12, p.y-12); math.Abs(d-10) > 0.005 {
					t.Errorf("%v is %.4f from the centre, want 10", p, d)
				}
				if p.y > 12+1e-9 {
					t.Errorf("%v is below the ends: the arc goes the wrong way round", p)
				}
			}
			from = s.pts[2]
		}
	})
	t.Run("curves", func(t *testing.T) {
		// S mirrors the last control point; Q is the same curve as a cubic.
		segs, err := parsePath("M2 12s4-7 10-7 10 7 10 7M0 0q3 6 6 0Q9-6 12 0")
		if err != nil {
			t.Fatal(err)
		}
		want := []segment{
			{move, [3]point{{2, 12}}},
			{cubic, [3]point{{2, 12}, {6, 5}, {12, 5}}},
			{cubic, [3]point{{18, 5}, {22, 12}, {22, 12}}},
			{move, [3]point{{0, 0}}},
			{cubic, [3]point{{2, 4}, {4, 4}, {6, 0}}},
			{cubic, [3]point{{8, -4}, {10, -4}, {12, 0}}},
		}
		if len(segs) != len(want) {
			t.Fatalf("%v", segs)
		}
		for i := range want {
			for j := range want[i].pts {
				if segs[i].verb != want[i].verb || !near(segs[i].pts[j], want[i].pts[j], 1e-12) {
					t.Errorf("segment %d is %v, want %v", i, segs[i], want[i])
				}
			}
		}
	})
	t.Run("closing", func(t *testing.T) {
		// After z the pen is at the subpath's start, and a path that draws on from there has a new subpath.
		segs, err := parsePath("M4 4h4v4zl-2 2")
		if err != nil {
			t.Fatal(err)
		}
		got := ends(segs)
		want := []point{{4, 4}, {8, 4}, {8, 8}, {4, 4}, {4, 4}, {2, 6}}
		if len(got) != len(want) || subpaths(segs) != 2 {
			t.Fatalf("%v", segs)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("point %d is %v, want %v", i, got[i], want[i])
			}
		}
	})
	t.Run("numbers", func(t *testing.T) {
		segs, err := parsePath("M.5.5L1e1-2.5E-1,3 +4")
		if err != nil {
			t.Fatal(err)
		}
		want := []point{{0.5, 0.5}, {10, -0.25}, {3, 4}}
		got := ends(segs)
		if len(got) != len(want) {
			t.Fatalf("%v", got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("point %d is %v, want %v", i, got[i], want[i])
			}
		}
	})
	t.Run("errors", func(t *testing.T) {
		for _, d := range []string{
			"", "L3 4", "M3", "M3 4 5", "M3 4T5 6", "M3 4a2 2 0 2 0 4 4", "M3 4l", "M3 4zz 5 5", "M3 4x", "M3 4l1e 5",
			"M0 0h1e400", "M0 0L5 5 5", "3 4",
		} {
			if segs, err := parsePath(d); err == nil {
				t.Errorf("%q is read as %v", d, segs)
			}
		}
	})
}

func TestParseElements(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" stroke-width="1.6">`
	t.Run("the shapes", func(t *testing.T) {
		ic, err := parseSVG("x.svg", []byte(head+`
			<!-- a comment -->
			<line x1="4" y1="10" x2="20" y2="10"/>
			<polyline points="6 9 12,15 18 9"/>
			<circle cx="12" cy="12" r="3"/>
			<rect x="4" y="5" width="16" height="15" rx="2"/>
			<rect x="1" y="2" width="3" height="4"/>
		</svg>`))
		if err != nil {
			t.Fatal(err)
		}
		if ic.box != 24 || ic.stroke != 1.6 {
			t.Errorf("box %v, stroke %v", ic.box, ic.stroke)
		}
		var verbs strings.Builder
		for _, s := range ic.segs {
			verbs.WriteByte(s.verb)
		}
		// A line, a polyline, a circle of four quarters, a rectangle with four round corners and one without.
		if got, want := verbs.String(), "ML"+"MLL"+"MCCCCZ"+"MLCLCLCLCZ"+"MLLLZ"; got != want {
			t.Errorf("verbs %s, want %s", got, want)
		}
		// A shape with round corners ends exactly where it starts, so its stroke gets a join there and no
		// caps. The last side of one with square corners is the closing line.
		var start, at point
		var last byte
		for _, s := range ic.segs {
			switch s.verb {
			case move:
				start, at = s.pts[0], s.pts[0]
			case line:
				at = s.pts[0]
			case cubic:
				at = s.pts[2]
			case closePath:
				if (at == start) != (last == cubic) {
					t.Errorf("a shape closes from %v to %v after a %c", at, start, last)
				}
			}
			last = s.verb
		}
		// The circle is round.
		from := ic.segs[5].pts[0]
		for _, s := range ic.segs[6:10] {
			p := bezier(from, s.pts[0], s.pts[1], s.pts[2], 0.5)
			if d := math.Hypot(p.x-12, p.y-12); math.Abs(d-3) > 0.002 {
				t.Errorf("%v is %.4f from the circle's centre", p, d)
			}
			from = s.pts[2]
		}
	})
	t.Run("on the edge of the box", func(t *testing.T) {
		// A circle that touches the box all round, whose quarters come out a hair off.
		for _, src := range []string{
			head + `<circle cx="12" cy="12" r="12"/></svg>`,
			head + `<path d="M0 12a12 12 0 1 0 24 0a12 12 0 1 0-24 0z"/></svg>`,
			head + `<path d="M4 4l5 5zM0 0h24v24H0z"/></svg>`,
		} {
			if _, err := parseSVG("x.svg", []byte(src)); err != nil {
				t.Error(err)
			}
		}
	})
	t.Run("the 28 box", func(t *testing.T) {
		ic, err := parseSVG("x.svg", []byte(`<svg viewBox="0 0 28 28" stroke-width="1"><path d="M4.5 4.5h19"/></svg>`))
		if err != nil || ic.box != 28 || ic.stroke != 1 {
			t.Errorf("box %v, stroke %v, %v", ic.box, ic.stroke, err)
		}
	})
	t.Run("errors", func(t *testing.T) {
		for name, src := range map[string]string{
			"another box":            `<svg viewBox="0 0 16 16" stroke-width="1.6"><path d="M1 1h2"/></svg>`,
			"the other box's width":  `<svg viewBox="0 0 28 28" stroke-width="1.6"><path d="M1 1h2"/></svg>`,
			"no stroke width":        `<svg viewBox="0 0 24 24"><path d="M1 1h2"/></svg>`,
			"nothing drawn":          `<svg viewBox="0 0 24 24" stroke-width="1.6"></svg>`,
			"a transform":            head + `<path transform="rotate(45)" d="M1 1h2"/></svg>`,
			"a fill":                 head + `<path fill="red" d="M1 1h2"/></svg>`,
			"a group":                head + `<g><path d="M1 1h2"/></g></svg>`,
			"an ellipse":             head + `<ellipse cx="5" cy="5" rx="2" ry="3"/></svg>`,
			"a bad path":             head + `<path d="M1 1t2 2"/></svg>`,
			"no path data":           head + `<path/></svg>`,
			"a bad number":           head + `<circle cx="a" cy="5" r="2"/></svg>`,
			"no radius":              head + `<circle cx="5" cy="5"/></svg>`,
			"an odd polyline":        head + `<polyline points="1 2 3"/></svg>`,
			"a short polyline":       head + `<polyline points="1 2"/></svg>`,
			"an oval corner":         head + `<rect x="1" y="1" width="8" height="8" rx="2" ry="3"/></svg>`,
			"text between":           head + `hello<path d="M1 1h2"/></svg>`,
			"outside the box":        head + `<path d="M1 1h30"/></svg>`,
			"a point":                head + `<path d="M5 5h0"/></svg>`,
			"a lone move":            head + `<path d="M5 5"/></svg>`,
			"a move before another":  head + `<path d="M5 5M6 6h4"/></svg>`,
			"a closed point":         head + `<path d="M12 17z"/></svg>`,
			"a closed point, then":   head + `<path d="M12 17zM6 6h4"/></svg>`,
			"an arc to its start":    head + `<path d="M5 5a2 2 0 1 0 0 0"/></svg>`,
			"a curve out of the box": head + `<path d="M2 12C2-6 22-6 22 12"/></svg>`,
			"a point just outside":   head + `<path d="M1 1h23.001"/></svg>`,
			"not svg":                `<html></html>`,
			"not XML":                `<svg viewBox="0 0 24 24" stroke-width="1.6"><path d="M1 1h2">`,
		} {
			_, err := parseSVG("bad.svg", []byte(src))
			if err == nil {
				t.Errorf("%s is read", name)
			} else if !strings.Contains(err.Error(), "bad.svg") {
				t.Errorf("%s: the error doesn't name the file: %v", name, err)
			}
		}
	})
}

func TestUnknownElementIsAnError(t *testing.T) {
	_, err := parseSVG("label.svg", []byte(`<svg viewBox="0 0 24 24" stroke-width="1.6"><path d="M3 17l5-6"/><text x="2" y="9">A</text></svg>`))
	if err == nil {
		t.Fatal("a <text> is read")
	}
	if msg := err.Error(); !strings.Contains(msg, "label.svg") || !strings.Contains(msg, "text") {
		t.Errorf("the error names neither the file nor the element: %v", err)
	}
}

func TestGoName(t *testing.T) {
	for file, want := range map[string]string{"eye.svg": "Eye", "eye-off.svg": "EyeOff", "chevron-down.svg": "ChevronDown", "a1-b2.svg": "A1B2"} {
		if got, err := goName(file); got != want || err != nil {
			t.Errorf("%s is %q, %v; want %s", file, got, err, want)
		}
	}
	for _, file := range []string{"Eye.svg", "eye_off.svg", "-eye.svg", "eye-.svg", "eye--off.svg", "1eye.svg", ".svg"} {
		if got, err := goName(file); err == nil {
			t.Errorf("%s is named %s", file, got)
		}
	}
}

// icons_gen.go is what the generator writes from src today: nobody changed a drawing without running
// go generate, or the table by hand. The test reads the drawings itself, so a changed one runs it again.
func TestGeneratedFileIsCurrent(t *testing.T) {
	got, err := generate("../src")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../icons_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("icons_gen.go isn't what the generator writes from src: run go generate ./internal/desktop/icons")
	}
}

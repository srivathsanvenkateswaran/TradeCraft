package drawings

import (
	"image/color"
	"math"
	"slices"
)

// Look is how a drawing is shown in a frame.
type Look struct {
	Selected, Hover, Preview bool
	Locked                   bool    // it can't be changed: its own lock or Lock all; it shows no "Add text"
	Dark                     bool    // the theme, for the few colours TradingView gives per theme (a range's label, a Note)
	LastClose                float64 // the last bar's close, for positions; NaN without one
	LastIndex                int
	Data                     uint64 // the bars' version, which a change of a bar changes; 0 for unknown
}

// Scene is what a drawing's tool builds for the chart to draw: lines, fills, labels, dots and marks on the
// axes, in dp in the price pane. The chart draws a scene's fills, then its lines, dots and labels.
type Scene struct {
	Lines  []Line
	Fills  []Fill
	Labels []Label
	Dots   []Dot
	Marks  []Mark
	pts    []Pt // the corners of fills that a tool took from points, kept for the next frame
}

// Reset empties the scene and keeps its memory for the next frame.
func (s *Scene) Reset() {
	s.Lines, s.Fills, s.Labels, s.Dots, s.Marks = s.Lines[:0], s.Fills[:0], s.Labels[:0], s.Dots[:0], s.Marks[:0]
	s.pts = s.pts[:0]
}

// points is room for n corners of a fill, from memory the scene keeps from one frame to the next, so that a
// tool with many fills, a Fib's bands, allocates none once the scene has been built. A slice it gave before
// in the same frame keeps its corners when the memory grows.
func (s *Scene) points(n int) []Pt {
	from := len(s.pts)
	s.pts = slices.Grow(s.pts, n)[:from+n]
	return s.pts[from : from+n : from+n]
}

// Line is a straight stroke. A tool may append it with its ends anywhere: Build cuts it to the pane, adds to
// Phase how far on from the tool's A the drawn A is, and drops Head if B was cut off. With a Pattern, Build
// then brings Phase within one period, as a ray from a point years off the pane is millions of dp on and a
// float32 would lose the dashes' place; for a Dash the chart does the same with its own pattern, in float64.
type Line struct {
	A, B    Pt // inside the pane grown by Bleed, after Build
	Color   color.NRGBA
	Width   float64    // dp
	Dash    Dash       // Dashed and Dotted take the chart's patterns for the width
	Pattern [2]float64 // on and off in dp when not zero, for the lines TradingView dashes its own way
	Phase   float64    // dp into the dash pattern at A, so that the dashes stay put when A is clipped
	Head    float64    // an arrow head at B of two strokes this long; 0 for none
	Body    bool       // a press on it is a press on the drawing
	// Joined is a side of a box, flat or upright, drawn as a stroked rectangle's side is: solid, its ends
	// square, the flat sides reaching over the corners and the upright ones stopping at their inner edges, so
	// that the corners are square and no pixel is painted twice. A dashed side is drawn as any dashed line.
	Joined bool
	// Panes has the chart draw an upright line once more in each indicator pane, at the same x from the
	// pane's top to its bottom, outside the price pane's clip: a Vertical line's (overview, decision 17).
	// It is hit in the price pane only.
	Panes bool
}

// Fill is a filled area.
type Fill struct {
	P     []Pt // a convex polygon inside the pane (ClipPoly)
	Color color.NRGBA
	Body  bool
}

// Dot is a filled circle with a ring around it: a Note's point.
type Dot struct {
	At          Pt
	R           float64
	Color, Ring color.NRGBA
}

// Align is where a label's point is along one of its sides.
type Align uint8

const (
	AlignStart Align = iota
	AlignMiddle
	AlignEnd
)

// Label is text, with or without a box behind it.
type Label struct {
	At                          Pt
	Lines                       []string
	H, V                        Align // which point of the label is At
	Align                       Align // how its lines line up in it: AlignStart left (a Note, the browser's Text), AlignMiddle centred
	Color                       color.NRGBA
	Size                        float64 // sp
	Box                         bool    // a filled box behind the text
	BoxFill, BoxLine            color.NRGBA
	Radius, PadX, PadY, LineGap float64 // dp
	MinWidth                    float64
	Angle                       float64 // radians; the text is turned about At
	Body                        bool
	// Editable is the drawing's text, or what stands in its place while it has none ("Add text"): the text
	// box on the chart opens over it, and while the drawing is Typing the chart draws its box but not its
	// lines, which the box shows.
	Editable bool
	// Hint is the "Add text" of a selected line under the pointer (measurements 25.1): a press on it asks for
	// the text box, and the pointer over it is a text cursor.
	Hint bool
	Rect [4]Pt // where the chart drew it, corners in order; the chart fills this in, Hit reads it
}

// Mark is something a drawing shows on an axis: a price on the price axis or a time on the time axis.
type Mark struct {
	Price, Time float64
	OnTime      bool
	Color       color.NRGBA
	Stay        bool // shown while the drawing isn't selected (measurements 25.4, "Axes")
}

// Shape is the pointer's shape over a part of a drawing (measurements 25.1).
type Shape uint8

const (
	ShapePointer Shape = iota // over a body
	ShapeDefault              // over a round handle
	ShapeNS                   // over a square handle on a top or bottom edge
	ShapeEW                   // over a square handle on a side
	ShapeText                 // over "Add text"
	ShapeNWSE                 // over a box's top left or bottom right corner
	ShapeNESW                 // over a box's top right or bottom left corner
)

// Handle is a place a drawing's point or size is dragged by. Its index among its drawing's handles is the
// tool's number for it, which Behaviour.Drag gets.
type Handle struct {
	At     Pt
	Square bool
	Shape  Shape
	Off    bool // the space can't place it (a log scale's price at or below zero): not drawn, not hit, At zero
}

// The handles' sizes in dp (measurements 25.3), which the chart draws them with. A selected drawing's round
// handle has radius HandleR and a line of HandleLine; a square one is HandleSquare across with corners of
// HandleSquareRadius. A drawing under the pointer that isn't selected shows them a little larger with a
// thinner line. The handle under the pointer has a ring around it.
const (
	HandleR                = 5.25
	HandleLine             = 1.5
	HandleHoverR           = 5.5
	HandleHoverLine        = 1.0
	HandleSquare           = 10.5
	HandleHoverSquare      = 11.0
	HandleSquareRadius     = 3.0
	HandleRingR            = 7.5
	HandleRingLine         = 3.0
	HandleRingSquare       = 15.0
	HandleRingSquareRadius = 4.5
)

// How far from a drawing a press or the pointer still takes it, in dp (measurements 30.2, decision 15): a body
// line within half its width and BodyReach (4 dp at width 2), a handle within HandleReach of its centre.
const (
	BodyReach   = 3.0
	HandleReach = 8.0
)

// What a finger takes in place of those (stage 2, Task D70; (P): TradingView's touch targets weren't
// measured): a tap takes a drawing whose line is within TouchTolerance of the finger, measured from the line's
// middle as the mouse's is from its edge plus BodyReach, and a drag starts on a handle within TouchHandle.
const (
	TouchTolerance = 12.0
	TouchHandle    = 16.0
)

// Build appends d's scene to out through its tool's Behaviour. A drawing that didn't decode, is hidden, or
// whose tool isn't built adds nothing. Whatever the tool adds is kept inside the pane and free of numbers
// that aren't finite: a line or fill is clipped to the pane, and anything with a NaN or an infinity, which a
// log scale gives for a price at or below zero, or a dot or label more than Far outside the pane, is left out.
func Build(d *Drawing, sp Space, st Look, out *Scene) {
	if d.Info == nil || d.Hidden() {
		return
	}
	b := behaviourOf(d.Info.ID)
	if b == nil || b.Build == nil {
		return
	}
	from := [5]int{len(out.Lines), len(out.Fills), len(out.Labels), len(out.Dots), len(out.Marks)}
	b.Build(d, sp, st, out)
	keepInPane(out, from, sp.Size())
}

// keepInPane cleans what a tool added to s after the counts in from.
func keepInPane(s *Scene, from [5]int, size Pt) {
	lines := s.Lines[:from[0]]
	for _, l := range s.Lines[from[0]:] {
		if !finite(l.Width) || !finite(l.Head) || !finite(l.Pattern[0]) || !finite(l.Pattern[1]) || !finite(l.Phase) {
			continue
		}
		a, b, ok := ClipSegment(l.A, l.B, size)
		if !ok {
			continue
		}
		if a != l.A {
			l.Phase += math.Hypot(a.X-l.A.X, a.Y-l.A.Y)
		}
		if b != l.B {
			l.Head = 0
		}
		l.A, l.B = a, b
		if period := l.Pattern[0] + l.Pattern[1]; period > 0 {
			l.Phase = math.Mod(l.Phase, period)
			if l.Phase < 0 {
				l.Phase += period
			}
		}
		if finite(l.Phase) {
			lines = append(lines, l)
		}
	}
	s.Lines = lines

	fills := s.Fills[:from[1]]
	for _, f := range s.Fills[from[1]:] {
		if !inside(f.P, size) {
			f.P = ClipPoly(nil, f.P, size)
		}
		if len(f.P) >= 3 && area(f.P) != 0 {
			fills = append(fills, f)
		}
	}
	s.Fills = fills

	labels := s.Labels[:from[2]]
	for _, l := range s.Labels[from[2]:] {
		if nearPane(l.At, size) && finite(l.Size) && finite(l.Angle) && finite(l.Radius) && finite(l.PadX) && finite(l.PadY) &&
			finite(l.LineGap) && finite(l.MinWidth) {
			labels = append(labels, l)
		}
	}
	s.Labels = labels

	dots := s.Dots[:from[3]]
	for _, d := range s.Dots[from[3]:] {
		if nearPane(d.At, size) && finite(d.R) {
			dots = append(dots, d)
		}
	}
	s.Dots = dots

	marks := s.Marks[:from[4]]
	for _, m := range s.Marks[from[4]:] {
		if m.OnTime && finite(m.Time) || !m.OnTime && finite(m.Price) {
			marks = append(marks, m)
		}
	}
	s.Marks = marks
}

// Far is how far outside the pane a dot, a label or a handle may be, in dp, and still be kept: well past any
// label's width, and far inside float32's range, which Gio draws in.
const Far = 1e5

// nearPane is whether p is finite and no more than Far outside the pane.
func nearPane(p Pt, size Pt) bool {
	return finitePt(p) && p.X >= -Far && p.X <= size.X+Far && p.Y >= -Far && p.Y <= size.Y+Far
}

// inside is whether p has three corners or more, all finite and inside the pane.
func inside(p []Pt, size Pt) bool {
	if len(p) < 3 {
		return false
	}
	for _, q := range p {
		if !finitePt(q) || q.X < 0 || q.X > size.X || q.Y < 0 || q.Y > size.Y {
			return false
		}
	}
	return true
}

// HandlesOf appends d's handles to dst: its tool's, or a round one on each point for a tool without its own.
// A drawing that didn't decode, is hidden or locked, or whose tool isn't built has none. A handle the space
// can't place, or that lies more than Far outside the pane, keeps its place in the list, Off, so that the
// others keep their numbers.
func HandlesOf(d *Drawing, sp Space, dst []Handle) []Handle {
	if d.Info == nil || d.Hidden() || d.Locked() {
		return dst
	}
	b := behaviourOf(d.Info.ID)
	if b == nil {
		return dst
	}
	from := len(dst)
	if b.Handles != nil {
		dst = b.Handles(d, sp, dst)
	} else {
		for _, p := range d.Points {
			dst = append(dst, Handle{At: Pt{sp.X(p.Time), sp.Y(p.Price)}, Shape: ShapeDefault})
		}
	}
	for i := range dst[from:] {
		if h := &dst[from+i]; !nearPane(h.At, sp.Size()) {
			h.At, h.Off = Pt{}, true
		}
	}
	return dst
}

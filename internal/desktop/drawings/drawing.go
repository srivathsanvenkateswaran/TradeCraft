package drawings

import (
	"encoding/json"
	"image/color"
	"math"

	"tradecraft/internal/state"
)

// Dash is a line's style.
type Dash uint8

// The styles of the Style menu (measurements 25.2): Line, Dashed line, Dotted line.
const (
	Solid Dash = iota
	Dashed
	Dotted
)

// dashes is how state.json writes them.
var dashes = map[string]Dash{"solid": Solid, "dashed": Dashed, "dotted": Dotted}

// Level is a Fib retracement's level.
type Level struct {
	Value   float64
	Color   color.NRGBA
	Visible bool
}

// Style is a drawing's style: its tool's defaults with what the drawing saved over them.
type Style struct {
	Line         color.NRGBA
	Width        float64 // 1 to 4 dp
	Dash         Dash
	Fill         color.NRGBA
	Text         color.NRGBA
	FontSize     float64 // sp
	Levels       []Level
	Stop, Target color.NRGBA // a position's fills
	// Aligned is whether the drawing saved its Text alignment ("textAlign", as "top center"); AlignV and
	// AlignH are then the two choices: -1 for Top and Left, 0 for Middle (a Rectangle's Inside) and Center, 1
	// for Bottom and Right. Without it a tool draws its text where it always has (text.go).
	Aligned        bool
	AlignV, AlignH int
	// NoFill is a fill that isn't drawn: the dialog's Background check box unticked, saved as the style's
	// "fillVisible": false (P: our key; the browser version doesn't read it). Fill keeps its colour.
	NoFill      bool
	BrowserText bool // a text the browser made: white on a box in Line
}

// browserBlue is the colour the browser draws a drawing in that has none (web/js/drawings.js, COLORS.line),
// and TradingView's default line colour.
var browserBlue = color.NRGBA{0x29, 0x62, 0xff, 0xff}

// fallback is the style of a tool that hasn't registered its defaults: a blue line 2 dp wide with a fill of
// it at 0.2, Rectangle's and Parallel channel's alpha.
func fallback() Style {
	fill := browserBlue
	fill.A = 51
	return Style{Line: browserBlue, Width: 2, Dash: Solid, Fill: fill, Text: browserBlue, FontSize: 14}
}

// Drawing is a saved drawing the app can draw.
type Drawing struct {
	Raw     state.Drawing // as saved; an edit changes this and nothing else is written
	Info    *Info
	Points  []Point
	style   *Style    // Style's result, worked out on its first call; Edit clears it
	fib     *fibTexts // a Fib retracement's labels' lines as last built (tool_levels.go)
	sums    *sumsMemo // a position's sums as last worked out (tool_positions.go)
	lines   []string  // its text's lines as last split (textLines), shared by its copies and only read
	linesOf string    // the text they are of
	// Typing is whether its text is being typed in the box on the chart (Task D54): its Editable label is
	// placed as for its text, and the chart leaves the text out, which the box shows. Decode and Edit leave it
	// false.
	Typing bool
}

// Text is the drawing's saved text, "" without one.
func (d *Drawing) Text() string {
	if d.Raw.Text == nil {
		return ""
	}
	return *d.Raw.Text
}

// Decode reads a saved drawing. It is false for one the app can't draw, which is neither drawn nor hit and
// is written back as it was: no type, or one the catalogue doesn't have as a saved tool; fewer points than
// its tool keeps; a point without a finite time and price. Raw is d either way.
func Decode(d state.Drawing) (Drawing, bool) {
	out := Drawing{Raw: d}
	if d.Type == nil {
		return out, false
	}
	info, ok := InfoOf(*d.Type)
	if !ok || !info.Saved {
		return out, false
	}
	points, ok := readPoints(d.Points)
	if !ok || len(points) < pointsOf(info) {
		return out, false
	}
	out.Info, out.Points = info, points
	return out, true
}

// readPoints is ps as points, and false if one hasn't a finite time and price.
func readPoints(ps []state.Point) ([]Point, bool) {
	out := make([]Point, len(ps))
	for i, p := range ps {
		if p.Time == nil || p.Price == nil || !finite(*p.Time) || !finite(*p.Price) {
			return nil, false
		}
		out[i] = Point{*p.Time, *p.Price}
	}
	return out, true
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// ID is the drawing's id, or "" without one.
func (d *Drawing) ID() string {
	if d.Raw.ID == nil {
		return ""
	}
	return *d.Raw.ID
}

// Locked is whether the drawing is locked: it is selected but not moved, and shows no handles.
func (d *Drawing) Locked() bool { return d.Raw.Locked != nil && *d.Raw.Locked }

// Pane is the uid of the indicator whose pane the drawing is in, "" for the price pane (Task D68b).
func (d *Drawing) Pane() string {
	if d.Raw.Pane == nil {
		return ""
	}
	return *d.Raw.Pane
}

// Hidden is whether the drawing is hidden: it is neither drawn nor hit.
func (d *Drawing) Hidden() bool { return d.Raw.Hidden != nil && *d.Raw.Hidden }

// Style is the drawing's style. It starts from the tool's defaults, or a blue line 2 dp wide for a tool
// without them. The line is the saved color when it parses, and otherwise the browser's blue for every tool
// but Fib retracement and the positions, which have colours of their own (overview, decision 4). Each key
// of the saved style that holds a value it can have replaces the default. A fill that isn't saved follows
// the line at the alpha of the tool's default fill (decision 5), unless that fill is opaque, as a Note's
// label is. A width is clamped to 1 to 4.
//
// It is worked out on the first call and kept; its Levels are shared between calls and mustn't be changed.
func (d *Drawing) Style() Style {
	if d.style == nil {
		s := d.readStyle()
		d.style = &s
	}
	return *d.style
}

func (d *Drawing) readStyle() Style {
	s := fallback()
	id := ""
	if d.Info != nil {
		id = d.Info.ID
	}
	if b := behaviourOf(id); b != nil && b.Defaults != nil {
		s = b.Defaults()
		s.Levels = append([]Level(nil), s.Levels...)
	}
	defaultLevels, defaultLine := s.Levels, s.Line

	if c, ok := parseSaved(d.Raw.Color); ok {
		s.Line = c
	} else if id != "fib" && id != "long" && id != "short" {
		s.Line = browserBlue
	}

	st := d.Raw.Style
	if st == nil {
		st = &state.Style{}
	}
	if st.Width != nil && finite(*st.Width) {
		s.Width = *st.Width
	}
	s.Width = math.Max(1, math.Min(4, s.Width))
	if st.Dash != nil {
		s.Dash = dashes[*st.Dash] // an unknown one is Solid
	}
	if c, ok := parseSaved(st.Fill); ok {
		s.Fill = c
	} else if s.Fill.A < 255 {
		a := s.Fill.A
		s.Fill = s.Line
		s.Fill.A = a
	}
	if c, ok := parseSaved(st.TextColor); ok {
		s.Text = c
	}
	if st.FontSize != nil && *st.FontSize > 0 && finite(*st.FontSize) {
		s.FontSize = *st.FontSize
	}
	if st.Levels != nil {
		s.Levels = readLevels(st.Levels, defaultLevels, defaultLine)
	}
	if c, ok := parseSaved(st.StopColor); ok {
		s.Stop = c
	}
	if c, ok := parseSaved(st.TargetColor); ok {
		s.Target = c
	}
	s.BrowserText = id == "text" && st.TextColor == nil
	if st.TextAlign != nil {
		s.AlignV, s.AlignH, s.Aligned = readAlign(*st.TextAlign)
	}
	if raw, ok := st.Extra["fillVisible"]; ok {
		var on bool
		s.NoFill = json.Unmarshal(raw, &on) == nil && !on
	}
	return s
}

// FillShown is the fill as it is drawn: Fill, or no colour for NoFill.
func (s Style) FillShown() color.NRGBA {
	if s.NoFill {
		return color.NRGBA{}
	}
	return s.Fill
}

// readLevels is the saved levels that have a value. A level without a colour that parses has the default
// level's of its value, or else line, the tool's default line colour (a Fib's #808080), not the saved one,
// which a colour pick changes; one without "visible" is shown.
func readLevels(saved []state.FibLevel, defaults []Level, line color.NRGBA) []Level {
	out := make([]Level, 0, len(saved))
	for _, l := range saved {
		if lv, ok := readLevel(l, defaults, line); ok {
			out = append(out, lv)
		}
	}
	return out
}

// readLevel is one saved level as readLevels reads it, and false when it has no finite value; its colour
// and visibility are read either way.
func readLevel(l state.FibLevel, defaults []Level, line color.NRGBA) (Level, bool) {
	lv := Level{Color: line, Visible: l.Visible == nil || *l.Visible}
	ok := l.Value != nil && finite(*l.Value)
	if ok {
		lv.Value = *l.Value
	}
	if c, good := parseSaved(l.Color); good {
		lv.Color = c
	} else if ok {
		for _, d := range defaults {
			if d.Value == lv.Value {
				lv.Color = d.Color
				break
			}
		}
	}
	return lv, ok
}

func parseSaved(s *string) (color.NRGBA, bool) {
	if s == nil {
		return color.NRGBA{}, false
	}
	return ParseColor(*s)
}

// SetPoints gives the drawing the points p. Each point keeps the keys it had besides time and price. It
// refuses a point without a finite time and price, which state.json would hold as null, and is false then,
// leaving the drawing as it was.
func (d *Drawing) SetPoints(p []Point) bool {
	for _, q := range p {
		if !finite(q.Time) || !finite(q.Price) {
			return false
		}
	}
	pts := make([]state.Point, len(p))
	for i, q := range p {
		if i < len(d.Raw.Points) {
			pts[i].Extra = withoutPlace(d.Raw.Points[i].Extra)
		}
		pts[i].Time, pts[i].Price = new(q.Time), new(q.Price)
	}
	d.Raw.Points = pts
	d.Points = append([]Point(nil), p...)
	return true
}

// withoutPlace is a point's Extra without a time or a price that didn't fit, which the new ones replace.
func withoutPlace(extra map[string]json.RawMessage) map[string]json.RawMessage {
	_, t := extra["time"]
	_, p := extra["price"]
	if !t && !p {
		return extra
	}
	out := make(map[string]json.RawMessage, len(extra))
	for k, v := range extra {
		if k != "time" && k != "price" {
			out[k] = v
		}
	}
	return out
}

// Edit changes the saved drawing with fn, which gets a copy that shares nothing with what was decoded, and
// reads it again as Decode does. It is false when fn leaves a drawing the app can't draw, which then has no
// Info and no Points, as one that didn't decode.
func (d *Drawing) Edit(fn func(raw *state.Drawing)) bool {
	raw := cloneRaw(d.Raw)
	fn(&raw)
	var ok bool
	*d, ok = Decode(raw)
	return ok
}

// cloneRaw is a copy of d that shares nothing with it.
func cloneRaw(d state.Drawing) state.Drawing {
	s := &state.State{Drawings: state.NewOrdered[[]state.Drawing]()}
	s.Drawings.Set("", []state.Drawing{d})
	ds, _ := s.Clone().Drawings.Get("")
	return ds[0]
}

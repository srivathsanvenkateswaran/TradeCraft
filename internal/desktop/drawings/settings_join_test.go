package drawings

import (
	"encoding/json"
	"image/color"
	"math"
	"slices"
	"testing"

	"tradecraft/internal/state"
)

// What the settings dialog (PR 5) needs of the tools of PR 6 to 9.

// The dialog's Background check box writes the style's "fillVisible" (the key of a RowCheckColor's row and
// "Visible"). Off, the tool draws no fill, and its inside isn't a hit; the fill's colour is kept for when it is
// ticked again.
func TestAnUntickedBackgroundDrawsNoFill(t *testing.T) {
	sp := smallSpace()
	off := func() *state.Style {
		return &state.Style{Fill: new("rgba(255, 0, 0, 0.5)"), Extra: map[string]json.RawMessage{"fillVisible": json.RawMessage("false")}}
	}
	on := &state.Style{Fill: new("rgba(255, 0, 0, 0.5)"), Extra: map[string]json.RawMessage{"fillVisible": json.RawMessage("true")}}
	a, b, c := small(100, 200), small(250, 80), small(100, 120)
	for _, tc := range []struct {
		tool string
		pts  []Point
	}{
		{"rect", []Point{a, b}}, {"channel", []Point{a, b, c}},
		{"pricerange", []Point{a, b}}, {"daterange", []Point{a, b}}, {"measure", []Point{a, b}},
	} {
		shown := sceneOf(drawingOf(t, tc.tool, on, tc.pts...), sp, Look{Selected: true})
		if len(shown.Fills) == 0 || shown.Fills[0].Color != (color.NRGBA{255, 0, 0, 128}) {
			t.Errorf("%s with the box ticked: fills %+v", tc.tool, shown.Fills)
		}
		d := drawingOf(t, tc.tool, off(), tc.pts...)
		for _, f := range sceneOf(d, sp, Look{Selected: true}).Fills {
			if f.Color.A != 0 || f.Body {
				t.Errorf("%s with the box unticked has the fill %+v", tc.tool, f)
			}
		}
		if st := d.Style(); !st.NoFill || st.Fill != (color.NRGBA{255, 0, 0, 128}) {
			t.Errorf("%s: the style is %+v, want the colour kept and NoFill", tc.tool, st)
		}
	}
	// A Note's is its label's box.
	note := sceneOf(drawingOf(t, "note", off(), a, b), sp, Look{})
	if len(note.Labels) == 0 || note.Labels[len(note.Labels)-1].BoxFill.A != 0 {
		t.Errorf("a Note with Label background unticked: %+v", note.Labels)
	}
	// A value that isn't a bool is as if the key weren't there.
	odd := &state.Style{Extra: map[string]json.RawMessage{"fillVisible": json.RawMessage(`"no"`)}}
	if d := drawingOf(t, "rect", odd, a, b); d.Style().NoFill {
		t.Error(`"fillVisible": "no" hid the fill`)
	}
}

// Every row a dialog has to draw is one it knows how to: a text colour's row has its font sizes, a select its
// options, a number's units come in a pair with their saved names, and no tool lists a line's Style select,
// which is in the Line row's popup.
func TestEveryToolsRowsAreWhole(t *testing.T) {
	for _, info := range Catalogue() {
		b := behaviourOf(info.ID)
		if b == nil {
			continue
		}
		for _, tab := range b.Settings {
			if len(tab.Rows) == 0 {
				t.Errorf("%s: the tab %s is empty", info.ID, tab.Name)
			}
			line := false
			for _, r := range tab.Rows {
				line = line || r.Kind == RowLine
			}
			for _, r := range tab.Rows {
				switch r.Kind {
				case RowTextStyle, RowTextColor:
					if !slices.Equal(r.Options, fontSizes) {
						t.Errorf("%s, %s: the text colour's row has the sizes %v", info.ID, tab.Name, r.Options)
					}
					if (r.Kind == RowTextColor) != (r.Label != "") {
						t.Errorf("%s, %s: a %v row named %q", info.ID, tab.Name, r.Kind, r.Label)
					}
				case RowSelect:
					if len(r.Options) == 0 {
						t.Errorf("%s, %s: the select %s has no options", info.ID, tab.Name, r.Label)
					}
					if r.Key == "style.dash" && line {
						t.Errorf("%s, %s: a Style select beside a Line row, whose popup has the style", info.ID, tab.Name)
					}
				case RowNumber:
					if len(r.Options) > 0 && len(UnitValues(r.Key)) != len(r.Options) {
						t.Errorf("%s, %s: %s has the units %v and the saved names %v", info.ID, tab.Name, r.Label, r.Options, UnitValues(r.Key))
					}
				case RowAlign:
					if len(r.Options) != 2 && len(r.Options) != 5 {
						t.Errorf("%s, %s: Text alignment's defaults are %v", info.ID, tab.Name, r.Options)
					}
				}
				if r.Kind != RowHeader && r.Key == "" {
					t.Errorf("%s, %s: the row %q has no key", info.ID, tab.Name, r.Label)
				}
			}
		}
	}
	// Where each tool draws its text is what its Text alignment starts as (25.4).
	for tool, want := range map[string][]string{
		"trend": {"Top", "Center"}, "rect": {"Inside", "Center", "Top", "Inside", "Bottom"}, "channel": {"Top", "Left"},
		"pricerange": nil, "daterange": nil, "measure": nil, // a range's Text tab has no alignment
	} {
		var got []string
		for _, tab := range behaviourOf(tool).Settings {
			for _, r := range tab.Rows {
				if r.Kind == RowAlign {
					got = r.Options
				}
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: Text alignment starts as %v, want %v", tool, got, want)
		}
	}
}

// Scene.Empty is what Bounds is false for: nothing in the pane, a Hint label not counted.
func TestEmptyIsNoBounds(t *testing.T) {
	sp := smallSpace()
	a, b, c := small(100, 200), small(250, 80), small(100, 120)
	scenes := []Scene{
		{}, {Marks: []Mark{{Price: 1}}}, {Labels: []Label{{Hint: true, Lines: []string{"Add text"}}}},
		{Labels: []Label{{Lines: []string{"x"}}}}, {Dots: []Dot{{R: 2}}}, {Fills: []Fill{{}}}, {Fills: []Fill{{P: []Pt{{1, 1}}}}},
		{Lines: []Line{{}}},
	}
	for _, tool := range []string{"trend", "rect", "channel", "fib", "long", "measure", "text", "note"} {
		pts := []Point{a, b}
		if tool == "channel" {
			pts = append(pts, c)
		}
		if tool == "text" {
			pts = pts[:1]
		}
		scenes = append(scenes, sceneOf(drawingOf(t, tool, nil, pts...), sp, Look{}), sceneOf(drawingOf(t, tool, nil, pts...), sp, Look{Selected: true, Hover: true}))
	}
	for i := range scenes {
		if _, _, ok := Bounds(&scenes[i]); ok == scenes[i].Empty() {
			t.Errorf("scene %d: Bounds says %v and Empty %v", i, ok, scenes[i].Empty())
		}
	}
}

// editableLabel is the Editable label of d's scene, selected, and fails without one.
func editableLabel(t *testing.T, d Drawing, sp Space) Label {
	t.Helper()
	for _, l := range sceneOf(d, sp, Look{Selected: true}).Labels {
		if l.Editable {
			return l
		}
	}
	t.Fatalf("the %s has no text", d.Info.ID)
	return Label{}
}

// aligned is a drawing of tool with a text and the saved Text alignment align, "" for none.
func aligned(t *testing.T, tool, align string, pts ...Point) Drawing {
	t.Helper()
	var st *state.Style
	if align != "" {
		st = &state.Style{TextAlign: &align}
	}
	d := drawingOf(t, tool, st, pts...)
	d.Edit(func(raw *state.Drawing) { raw.Text = new("level") })
	return d
}

// A line's saved Text alignment moves its text (25.4): Top is above the line and Bottom under it, each 4 dp
// away, Middle on it; Left starts at the end the text reads from, Right ends at the other, Center is about the
// middle. Without a saved alignment the text is where it always was, above the middle.
func TestALinesTextAlignment(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(300, 200) // level, left to right
	pa, pb := Pt{sp.X(a.Time), sp.Y(a.Price)}, Pt{sp.X(b.Time), sp.Y(b.Price)}
	mid := (pa.X + pb.X) / 2
	for _, tc := range []struct {
		align string
		at    Pt
		h, v  Align
	}{
		{"", Pt{mid, pa.Y - 4}, AlignMiddle, AlignEnd},
		{"top center", Pt{mid, pa.Y - 4}, AlignMiddle, AlignEnd},
		{"middle center", Pt{mid, pa.Y}, AlignMiddle, AlignMiddle},
		{"bottom center", Pt{mid, pa.Y + 4}, AlignMiddle, AlignStart},
		{"top left", Pt{pa.X, pa.Y - 4}, AlignStart, AlignEnd},
		{"bottom right", Pt{pb.X, pa.Y + 4}, AlignEnd, AlignStart},
		{"Right Middle", Pt{pb.X, pa.Y}, AlignEnd, AlignMiddle}, // either order, any case
	} {
		for _, pts := range [][]Point{{a, b}, {b, a}} { // drawn either way, it reads left to right
			l := editableLabel(t, aligned(t, "trend", tc.align, pts...), sp)
			if math.Abs(l.At.X-tc.at.X) > 1e-9 || math.Abs(l.At.Y-tc.at.Y) > 1e-9 || l.H != tc.h || l.V != tc.v || l.Align != tc.h {
				t.Errorf("%q: the text is at %v, %v and %v; want %v, %v and %v", tc.align, l.At, l.H, l.V, tc.at, tc.h, tc.v)
			}
		}
	}
	// A Horizontal line's runs across the pane: Left is at the pane's left edge.
	h := editableLabel(t, aligned(t, "hline", "bottom left", a), sp)
	if h.At != (Pt{0, pa.Y + 4}) || h.H != AlignStart || h.V != AlignStart {
		t.Errorf("a Horizontal line's text, bottom left, is at %v, %v and %v", h.At, h.H, h.V)
	}
	// A Vertical line's reads upwards: Left is at the pane's foot, and Top is left of the line.
	v := editableLabel(t, aligned(t, "vline", "top left", a), sp)
	if v.At != (Pt{pa.X - 4, sp.Size().Y}) || v.H != AlignStart || v.V != AlignEnd || v.Angle != -math.Pi/2 {
		t.Errorf("a Vertical line's text, top left, is at %v, %v and %v, turned %v", v.At, v.H, v.V, v.Angle)
	}
}

// A Rectangle's: Inside is its middle, Top above it and Bottom under it; Left and Right at its sides.
func TestARectanglesTextAlignment(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(300, 80)
	x0, x1 := sp.X(a.Time), sp.X(b.Time)
	y0, y1 := sp.Y(b.Price), sp.Y(a.Price) // top, bottom
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for _, tc := range []struct {
		align string
		at    Pt
		h, v  Align
	}{
		{"", Pt{(x0 + x1) / 2, (y0 + y1) / 2}, AlignMiddle, AlignMiddle},
		{"inside center", Pt{(x0 + x1) / 2, (y0 + y1) / 2}, AlignMiddle, AlignMiddle},
		{"middle center", Pt{(x0 + x1) / 2, (y0 + y1) / 2}, AlignMiddle, AlignMiddle},
		{"inside left", Pt{x0 + 4, (y0 + y1) / 2}, AlignStart, AlignMiddle},
		{"top center", Pt{(x0 + x1) / 2, y0 - 4}, AlignMiddle, AlignEnd},
		{"top left", Pt{x0, y0 - 4}, AlignStart, AlignEnd},
		{"bottom right", Pt{x1, y1 + 4}, AlignEnd, AlignStart},
	} {
		l := editableLabel(t, aligned(t, "rect", tc.align, a, b), sp)
		if l.At != tc.at || l.H != tc.h || l.V != tc.v {
			t.Errorf("%q: the text is at %v, %v and %v; want %v, %v and %v", tc.align, l.At, l.H, l.V, tc.at, tc.h, tc.v)
		}
	}
}

// A Parallel channel's: Top is along its upper line, where it is without a saved alignment, Middle along its
// middle line and Bottom under its lower line; Right ends at the lines' right end.
func TestAChannelsTextAlignment(t *testing.T) {
	sp := smallSpace()
	a, b, c := small(100, 200), small(300, 200), small(100, 120) // the second line above the first
	ya, yc := sp.Y(a.Price), sp.Y(c.Price)
	upper, lower := min(ya, yc), max(ya, yc)
	def := editableLabel(t, aligned(t, "channel", "", a, b, c), sp)
	top := editableLabel(t, aligned(t, "channel", "top left", a, b, c), sp)
	if def.At != top.At || def.H != top.H || def.V != top.V || top.H != AlignStart || top.V != AlignEnd || top.At.X != sp.X(a.Time) || top.At.Y >= upper {
		t.Errorf("without an alignment the text is at %v, with top left at %v; the upper line is at %v", def.At, top.At, upper)
	}
	if m := editableLabel(t, aligned(t, "channel", "middle center", a, b, c), sp); m.At != (Pt{(sp.X(a.Time) + sp.X(b.Time)) / 2, (upper + lower) / 2}) || m.V != AlignMiddle {
		t.Errorf("middle center is at %v, %v", m.At, m.V)
	}
	if r := editableLabel(t, aligned(t, "channel", "bottom right", a, b, c), sp); r.At.X != sp.X(b.Time) || r.At.Y <= lower || r.V != AlignStart || r.H != AlignEnd {
		t.Errorf("bottom right is at %v, %v and %v; the lower line is at %v", r.At, r.H, r.V, lower)
	}
}

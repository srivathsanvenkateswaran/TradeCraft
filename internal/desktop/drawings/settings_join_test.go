package drawings

import (
	"encoding/json"
	"image/color"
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
					if len(r.Options) != 2 {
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
		"trend": {"Top", "Center"}, "rect": {"Middle", "Center"}, "channel": {"Top", "Left"},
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

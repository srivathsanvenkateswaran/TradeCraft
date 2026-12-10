package drawings

import (
	"encoding/json"
	"image/color"
	"math"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// textOf is a Text at p with the text s ("" for none), made by the app (with style.textColor) or, with
// browser, by the browser (a color alone).
func textOf(t *testing.T, p Point, s string, browser bool) Drawing {
	t.Helper()
	raw := state.Drawing{ID: new("x"), Type: new("text"), Color: new("#2962ff"),
		Points: []state.Point{{Time: new(p.Time), Price: new(p.Price)}}}
	if !browser {
		raw.Style = &state.Style{TextColor: new("#2962ff")}
	}
	if s != "" {
		raw.Text = new(s)
	}
	d, ok := Decode(raw)
	if !ok {
		t.Fatal("the text doesn't decode")
	}
	return d
}

var textBlue = color.NRGBA{0x29, 0x62, 0xff, 0xff}

// One body label, its first line's middle 10 dp below the point and its left 2.5 dp right of the point's
// bar, 14 sp, in the text colour, without a box; Editable, so the box opens over it.
func TestTextScene(t *testing.T) {
	sp := smallSpace()
	p := small(200, 150)
	d := textOf(t, p, "Retest", false)
	s := sceneOf(d, sp, Look{})
	if len(s.Labels) != 1 || len(s.Lines)+len(s.Fills)+len(s.Dots)+len(s.Marks) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	l := s.Labels[0]
	if l.At != (Pt{202.5, 160 - 7}) || l.H != AlignStart || l.V != AlignStart || l.Align != AlignStart {
		t.Errorf("the label is at %v, %d %d", l.At, l.H, l.V)
	}
	if l.Size != 14 || l.Color != textBlue || l.Box || !l.Body || !l.Editable || len(l.Lines) != 1 || l.Lines[0] != "Retest" {
		t.Errorf("the label is %+v", l)
	}
	// Its first line's middle: the label's top and half its size.
	if mid := l.At.Y + l.Size/2; mid != 160 {
		t.Errorf("the first line's middle is at %v", mid)
	}
}

// A Text the browser made, with a color and no style.textColor, is drawn as the browser draws it: white 13 sp
// text 5 dp inside a box 18 dp high in its colour, from the point on, its middle on the point.
func TestABrowserTextKeepsItsBox(t *testing.T) {
	sp := smallSpace()
	p := small(200, 150)
	d := textOf(t, p, "Retest", true)
	l := sceneOf(d, sp, Look{}).Labels[0]
	if !l.Box || l.BoxFill != textBlue || l.Color != (color.NRGBA{0xff, 0xff, 0xff, 0xff}) || l.Size != 13 {
		t.Errorf("the label is %+v", l)
	}
	// Its first line's middle on the point: the box's top 9 dp above it.
	if l.At != (Pt{200, 141}) || l.H != AlignStart || l.V != AlignStart || l.PadX != 5 || 2*l.PadY+l.Size != 18 {
		t.Errorf("the label is at %v, %d %d, padded %v, %v", l.At, l.H, l.V, l.PadX, l.PadY)
	}
	// Of several lines, the first stays there and the others go below it, as the browser has its one line.
	if l := sceneOf(textOf(t, p, "one\ntwo\nthree", true), sp, Look{}).Labels[0]; l.At != (Pt{200, 141}) || len(l.Lines) != 3 {
		t.Errorf("three lines: at %v, %q", l.At, l.Lines)
	}
	// Without a text, the browser's "Note".
	if l := sceneOf(textOf(t, p, "", true), sp, Look{}).Labels[0]; len(l.Lines) != 1 || l.Lines[0] != "Note" {
		t.Errorf("an empty browser Text shows %q", l.Lines)
	}
}

// A text of several lines is a label of several lines, 1.2 em apart, as the text box has them.
func TestTextOfSeveralLines(t *testing.T) {
	l := sceneOf(textOf(t, small(200, 150), "one\ntwo\n\nfour", false), smallSpace(), Look{}).Labels[0]
	if strings.Join(l.Lines, "|") != "one|two||four" || math.Abs(l.LineGap-16.8) > 1e-9 {
		t.Errorf("the lines are %q, %v apart", l.Lines, l.LineGap)
	}
}

// 5,000 characters with a tab, an emoji, letters written right to left and forty lines are kept as they were
// saved, and drawn as a label from the point; the chart cuts what is off the pane.
func TestALongTextIsClippedAndKept(t *testing.T) {
	var b strings.Builder
	for i := 0; b.Len() < 5000; i++ {
		b.WriteString("line\t😀 שלום مرحبا ")
		if i%3 == 2 && strings.Count(b.String(), "\n") < 39 {
			b.WriteString("\n")
		}
	}
	text := b.String()
	js, _ := json.Marshal(text)
	input := `{"id":"x","type":"text","points":[{"time":1404000,"price":10}],"text":` + string(js) +
		`,"color":"#2962ff","style":{"textColor":"#2962ff"}}`
	st, err := state.Parse([]byte(`{"drawings":{"S":[` + input + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ds, _ := st.Drawings.Get("S")
	d, ok := Decode(ds[0])
	if !ok || d.Text() != text {
		t.Fatal("the text doesn't decode as it was saved")
	}
	sameJSON(t, written(t, d.Raw), []byte("["+input+"]"))
	s := sceneOf(d, smallSpace(), Look{})
	if len(s.Labels) != 1 || strings.Join(s.Labels[0].Lines, "\n") != text || len(s.Labels[0].Lines) != 40 {
		t.Fatalf("the label has %d lines", len(s.Labels[0].Lines))
	}
	if _, _, ok := Bounds(&s); !ok {
		t.Error("the label near the pane's corner isn't kept")
	}
}

// Text has no handles.
func TestTextHasNoHandles(t *testing.T) {
	d := textOf(t, small(200, 150), "x", false)
	if hs := HandlesOf(&d, smallSpace(), nil); len(hs) != 0 {
		t.Errorf("the handles are %+v", hs)
	}
}

// Selected, a Text marks its point's price and bar, in its colour; not selected, nothing.
func TestTextMarks(t *testing.T) {
	p := small(200, 150)
	d := textOf(t, p, "x", false)
	sameMarks(t, sceneOf(d, smallSpace(), Look{Selected: true}).Marks,
		[]Mark{{Price: p.Price, Color: textBlue}, {Time: p.Time, OnTime: true, Color: textBlue}})
	if m := sceneOf(d, smallSpace(), Look{}).Marks; len(m) != 0 {
		t.Errorf("not selected: %+v", m)
	}
}

// Without a text a Text shows "Add text" at half its colour's opacity, only while it is selected or typed in.
func TestAnEmptyTextShowsItsPlaceholderWhileSelected(t *testing.T) {
	d := textOf(t, small(200, 150), "", false)
	if s := sceneOf(d, smallSpace(), Look{}); len(s.Labels) != 0 {
		t.Errorf("not selected: %+v", s.Labels)
	}
	l := sceneOf(d, smallSpace(), Look{Selected: true}).Labels
	if len(l) != 1 || l[0].Lines[0] != "Add text" || l[0].Color != (color.NRGBA{0x29, 0x62, 0xff, 0x7f}) || !l[0].Editable {
		t.Errorf("selected: %+v", l)
	}
	d.Typing = true
	if l := sceneOf(d, smallSpace(), Look{}).Labels; len(l) != 1 {
		t.Errorf("typed in: %+v", l)
	}
}

// Text's toolbar and dialog: Text color and Font size; a Text tab with the colour and size on a row without
// a name, as TradingView's, and the text.
func TestTextToolbarAndSettings(t *testing.T) {
	b := behaviourOf("text")
	want := []Control{{TextColor, "Text color", "style.textColor"}, {FontSizeMenu, "Font size", "style.fontSize"}}
	if len(b.Toolbar) != 2 || b.Toolbar[0] != want[0] || b.Toolbar[1] != want[1] {
		t.Errorf("the toolbar is %+v", b.Toolbar)
	}
	if len(b.Settings) != 1 || b.Settings[0].Name != "Text" || len(b.Settings[0].Rows) != 2 ||
		b.Settings[0].Rows[0].Kind != RowTextStyle || b.Settings[0].Rows[0].Key != "style.textColor" ||
		b.Settings[0].Rows[1].Kind != RowText || b.Settings[0].Rows[1].Key != "text" {
		t.Errorf("the settings are %+v", b.Settings)
	}
	if !b.Text || !AsksForText("text") {
		t.Error("Text doesn't ask for its text")
	}
}

// A Text's colour from its toolbar writes style.textColor and color, so the browser's box has it too.
func TestTextColourWritesBothKeys(t *testing.T) {
	d := textOf(t, small(200, 150), "x", false)
	raw := d.Raw
	red := color.NRGBA{0xf2, 0x36, 0x45, 0xff}
	if !SetKey(&raw, "style.textColor", red) {
		t.Fatal("SetKey refused the text colour")
	}
	if raw.Color == nil || *raw.Color != "#f23645" || raw.Style == nil || raw.Style.TextColor == nil || *raw.Style.TextColor != "#f23645" {
		t.Errorf("wrote %+v", raw)
	}
	if *d.Raw.Style.TextColor != "#2962ff" {
		t.Error("SetKey changed the drawing it was copied from")
	}
}

// A Text placed at the fixture's point, with the fixture's text, is the fixture's Text.
func TestTextFixture(t *testing.T) {
	want := byID(t, fixture(t), "v2txt0001")
	sp := fixtureSpace(t)
	p := start(t, "text")
	pt := want.Points[0]
	p.Click(sp, Pt{sp.X(*pt.Time), sp.Y(*pt.Price)}, Magnet{}, Mods{})
	got := finish(t, p, sp, *want.ID)
	got.Text = want.Text
	sameJSON(t, written(t, got), written(t, want))
}

// noteOf is a Note from a to b with the text s, as the app writes one in the dark theme.
func noteOf(t *testing.T, a, b Point, s string) Drawing {
	t.Helper()
	raw := state.Drawing{ID: new("n"), Type: new("note"), Color: new("#dbdbdb"),
		Style:  &state.Style{Fill: new("#222222"), TextColor: new("#dbdbdb")},
		Points: []state.Point{{Time: new(a.Time), Price: new(a.Price)}, {Time: new(b.Time), Price: new(b.Price)}}}
	if s != "" {
		raw.Text = new(s)
	}
	d, ok := Decode(raw)
	if !ok {
		t.Fatal("the note doesn't decode")
	}
	return d
}

var (
	noteGrey  = color.NRGBA{0xdb, 0xdb, 0xdb, 0xff}
	noteLabel = color.NRGBA{0x22, 0x22, 0x22, 0xff}
)

// A Note: a body line 1 dp wide from the spot to the label, a dot of radius 2 on the spot ringed in the pane's
// colour, and a body label in a box of radius 4, 26 dp high for a line, its text 8 dp in, the middle of its
// left side on the second point.
func TestNoteScene(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(200, 120)
	d := noteOf(t, a, b, "Earnings next week")
	s := sceneOf(d, sp, Look{Dark: true})
	if len(s.Lines) != 1 || len(s.Dots) != 1 || len(s.Labels) != 1 || len(s.Fills) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	l := s.Lines[0]
	if l.A != (Pt{100, 200}) || l.B != (Pt{200, 120}) || l.Width != 1 || l.Color != noteGrey || !l.Body {
		t.Errorf("the line is %+v", l)
	}
	if dt := s.Dots[0]; dt.At != (Pt{100, 200}) || dt.R != 2 || dt.Color != noteGrey || dt.Ring != (color.NRGBA{A: 0xff}) {
		t.Errorf("the dot is %+v", dt)
	}
	lb := s.Labels[0]
	if lb.At != (Pt{200, 120}) || lb.H != AlignStart || lb.V != AlignMiddle || !lb.Box || lb.BoxFill != noteLabel || lb.Radius != 4 ||
		lb.PadX != 8 || 2*lb.PadY+lb.Size != 26 || lb.Color != noteGrey || lb.Size != 14 || !lb.Body || !lb.Editable {
		t.Errorf("the label is %+v", lb)
	}
	if light := sceneOf(d, sp, Look{}).Dots[0]; light.Ring != (color.NRGBA{0xff, 0xff, 0xff, 0xff}) {
		t.Errorf("in the light theme the ring is %v", light.Ring)
	}
}

// A new Note writes the three colours of the theme it is made in.
func TestNoteDefaultsFollowTheTheme(t *testing.T) {
	sp := smallSpace()
	for _, tc := range []struct {
		dark              bool
		line, fill, color string
	}{{true, "#dbdbdb", "#222222", "#dbdbdb"}, {false, "#000000", "#ffffff", "#000000"}} {
		p := start(t, "note")
		p.Dark = tc.dark
		p.Click(sp, Pt{100, 200}, Magnet{}, Mods{})
		p.Click(sp, Pt{200, 120}, Magnet{}, Mods{})
		raw := finish(t, p, sp, "n")
		if raw.Color == nil || *raw.Color != tc.line || raw.Style == nil || raw.Style.Fill == nil || *raw.Style.Fill != tc.fill ||
			raw.Style.TextColor == nil || *raw.Style.TextColor != tc.color {
			t.Errorf("dark %v: wrote %s", tc.dark, written(t, raw))
		}
	}
}

// A Note made in the dark theme keeps its colours in the light one.
func TestASavedNoteKeepsItsColours(t *testing.T) {
	d := noteOf(t, small(100, 200), small(200, 120), "x")
	s := sceneOf(d, smallSpace(), Look{})
	if s.Lines[0].Color != noteGrey || s.Labels[0].BoxFill != noteLabel || s.Labels[0].Color != noteGrey {
		t.Errorf("in the light theme: the line %v, the label %v with text %v", s.Lines[0].Color, s.Labels[0].BoxFill, s.Labels[0].Color)
	}
}

// Two round handles: on the spot and on the label's left side.
func TestNoteHandles(t *testing.T) {
	d := noteOf(t, small(100, 200), small(200, 120), "x")
	hs := HandlesOf(&d, smallSpace(), nil)
	if len(hs) != 2 || hs[0].At != (Pt{100, 200}) || hs[1].At != (Pt{200, 120}) || hs[0].Square || hs[1].Square {
		t.Errorf("the handles are %+v", hs)
	}
}

// Without a text a Note's label shows "Add text" at half the text's opacity while it is selected; its box
// stays when it isn't.
func TestAnEmptyNoteShowsItsPlaceholderWhileSelected(t *testing.T) {
	d := noteOf(t, small(100, 200), small(200, 120), "")
	if l := sceneOf(d, smallSpace(), Look{Selected: true}).Labels[0]; len(l.Lines) != 1 || l.Lines[0] != "Add text" || l.Color.A != 0x7f {
		t.Errorf("selected: %+v", l)
	}
	if l := sceneOf(d, smallSpace(), Look{}).Labels[0]; len(l.Lines) != 0 || !l.Box {
		t.Errorf("not selected: %+v", l)
	}
}

// Note's toolbar and dialog (25.2, 25.4).
func TestNoteToolbarAndSettings(t *testing.T) {
	b := behaviourOf("note")
	want := []Control{
		{LineColor, "Line tool colors", "color"},
		{FillColor, "Line tool backgrounds", "style.fill"},
		{TextColor, "Line tool text colors", "style.textColor"},
	}
	if len(b.Toolbar) != len(want) {
		t.Fatalf("the toolbar is %+v", b.Toolbar)
	}
	for i := range want {
		if b.Toolbar[i] != want[i] {
			t.Errorf("control %d is %+v", i, b.Toolbar[i])
		}
	}
	type row struct {
		kind RowKind
		key  string
	}
	tabs := []struct {
		name string
		rows []row
	}{
		{"Style", []row{{RowCheckColor, "style.fill"}, {RowColor, "color"}}},
		{"Text", []row{{RowTextColor, "style.textColor"}, {RowText, "text"}}},
		{"Coordinates", []row{{RowPoint, "points.0"}, {RowPoint, "points.1"}}},
	}
	if len(b.Settings) != len(tabs) {
		t.Fatalf("the settings are %+v", b.Settings)
	}
	for i, tab := range tabs {
		got := b.Settings[i]
		if got.Name != tab.name || len(got.Rows) != len(tab.rows) {
			t.Errorf("tab %d is %+v", i, got)
			continue
		}
		for j, r := range tab.rows {
			if got.Rows[j].Kind != r.kind || got.Rows[j].Key != r.key {
				t.Errorf("tab %s row %d is %+v", tab.name, j, got.Rows[j])
			}
		}
	}
	if !b.Text {
		t.Error("Note doesn't ask for its text")
	}
}

// A Note placed in the dark theme at the fixture's points, with its text, is the fixture's Note.
func TestNoteFixture(t *testing.T) {
	want := byID(t, fixture(t), "v2not0001")
	sp := fixtureSpace(t)
	p := start(t, "note")
	p.Dark = true
	for _, pt := range want.Points {
		p.Click(sp, Pt{sp.X(*pt.Time), sp.Y(*pt.Price)}, Magnet{}, Mods{})
	}
	got := finish(t, p, sp, *want.ID)
	got.Text = want.Text
	sameJSON(t, written(t, got), written(t, want))
}

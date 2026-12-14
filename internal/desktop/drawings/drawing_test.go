package drawings

import (
	"encoding/json"
	"image/color"
	"math"
	"os"
	"testing"

	"tradecraft/internal/state"
)

const fixtureSymbol = "BINANCE:BTCUSDT"

// fixture is the drawings of internal/state's schema v2 fixture.
func fixture(t *testing.T) []state.Drawing {
	t.Helper()
	b, err := os.ReadFile("../../state/testdata/drawings-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := state.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	ds, ok := s.Drawings.Get(fixtureSymbol)
	if !ok {
		t.Fatal("the fixture has no drawings")
	}
	return ds
}

// byID is the fixture's drawing with that id.
func byID(t *testing.T, ds []state.Drawing, id string) state.Drawing {
	t.Helper()
	for _, d := range ds {
		if d.ID != nil && *d.ID == id {
			return d
		}
	}
	t.Fatalf("the fixture has no %s", id)
	return state.Drawing{}
}

// parse reads a list of drawings as state.json holds them.
func parse(t *testing.T, list string) []state.Drawing {
	t.Helper()
	s, err := state.Parse([]byte(`{"drawings": {"S": ` + list + `}}`))
	if err != nil {
		t.Fatal(err)
	}
	ds, ok := s.Drawings.Get("S")
	if !ok {
		t.Fatalf("%s isn't a list of drawings", list)
	}
	return ds
}

// written is the JSON that state.json gets for ds.
func written(t *testing.T, ds ...state.Drawing) []byte {
	t.Helper()
	s := &state.State{Drawings: state.NewOrdered[[]state.Drawing]()}
	s.Drawings.Set("S", ds)
	_, parts, err := s.Parts()
	if err != nil {
		t.Fatal(err)
	}
	return parts["drawings"]["S"]
}

func sameJSON(t *testing.T, got, want []byte) {
	t.Helper()
	if same, err := state.SameJSON(got, want); err != nil || !same {
		t.Errorf("wrote\n%s\nwant\n%s (%v)", got, want, err)
	}
}

func TestDecode(t *testing.T) {
	ds := fixture(t)
	types := map[string]bool{}
	for _, raw := range ds {
		d, ok := Decode(raw)
		if *raw.Type == "pitchfork" {
			if ok {
				t.Error("a pitchfork decodes")
			}
			continue
		}
		if !ok {
			t.Errorf("%s doesn't decode", *raw.ID)
			continue
		}
		types[*raw.Type] = true
		if d.Info == nil || d.Info.ID != *raw.Type {
			t.Errorf("%s: Info %+v", *raw.ID, d.Info)
		}
		if d.ID() != *raw.ID {
			t.Errorf("ID() = %q, want %q", d.ID(), *raw.ID)
		}
		if len(d.Points) != len(raw.Points) {
			t.Errorf("%s: %d points, want %d", *raw.ID, len(d.Points), len(raw.Points))
			continue
		}
		for i, p := range raw.Points {
			if d.Points[i] != (Point{*p.Time, *p.Price}) {
				t.Errorf("%s: point %d is %v", *raw.ID, i, d.Points[i])
			}
		}
	}
	if len(types) != 17 {
		t.Errorf("%d types decoded, want 17: %v", len(types), types)
	}

	trend, _ := Decode(byID(t, ds, "i1k9x2a0"))
	if trend.Locked() || trend.Hidden() {
		t.Error("the design's trend is locked or hidden")
	}
	trend.Raw.Locked, trend.Raw.Hidden = new(true), new(true)
	if !trend.Locked() || !trend.Hidden() {
		t.Error("Locked or Hidden doesn't read true")
	}
}

func TestAnOddDrawingIsKept(t *testing.T) {
	for _, c := range []struct{ why, in string }{
		{"no type", `{"id": "a", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]}`},
		{"a type that isn't a string", `{"id": "a", "type": 7, "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]}`},
		{"an unknown type", `{"id": "a", "type": "pitchfork", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}, {"time": 5, "price": 6}]}`},
		{"a tool that isn't saved", `{"id": "a", "type": "tool:measure", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]}`},
		{"points absent", `{"id": "a", "type": "trend", "color": "#2962ff"}`},
		{"points not a list", `{"id": "a", "type": "trend", "points": {"time": 1}}`},
		{"one point for a trend", `{"id": "a", "type": "trend", "points": [{"time": 1, "price": 2}]}`},
		{"one point for a long", `{"id": "a", "type": "long", "points": [{"time": 1, "price": 2}], "target": 9}`},
		{"two points for a channel", `{"id": "a", "type": "channel", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]}`},
		{"no point for an hline", `{"id": "a", "type": "hline", "points": []}`},
		{"a price of null", `{"id": "a", "type": "trend", "points": [{"time": 1, "price": null}, {"time": 3, "price": 4}]}`},
		{"a price that is text", `{"id": "a", "type": "trend", "points": [{"time": 1, "price": "2"}, {"time": 3, "price": 4}]}`},
		{"a time of NaN text", `{"id": "a", "type": "trend", "points": [{"time": 1, "price": 2}, {"time": "NaN", "price": 4}]}`},
		{"a point without a time", `{"id": "a", "type": "hline", "points": [{"price": 4}]}`},
		{"a point that isn't an object", `{"id": "a", "type": "hline", "points": [4]}`},
	} {
		ds := parse(t, "["+c.in+"]")
		if len(ds) != 1 {
			t.Fatalf("%s: %d drawings", c.why, len(ds))
		}
		d, ok := Decode(ds[0])
		if ok {
			t.Errorf("%s: decodes", c.why)
		}
		sameJSON(t, written(t, d.Raw), []byte("["+c.in+"]"))
	}
}

func TestStyleDefaults(t *testing.T) {
	blue := color.NRGBA{41, 98, 255, 255}
	ds := parse(t, `[
		{"id": "t", "type": "trend", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]},
		{"id": "r", "type": "rect", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]},
		{"id": "x", "type": "text", "points": [{"time": 1, "price": 2}], "text": "hi"},
		{"id": "y", "type": "text", "points": [{"time": 1, "price": 2}], "text": "hi", "style": {"textColor": "#131722"}},
		{"id": "p", "type": "rect", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}], "color": "#9c27b0"},
		{"id": "b", "type": "trend", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}], "color": "blue"}
	]`)
	style := func(i int) Style {
		d, ok := Decode(ds[i])
		if !ok {
			t.Fatalf("%s doesn't decode", *ds[i].ID)
		}
		return d.Style()
	}
	if s := style(0); s.Line != blue || s.Width != 2 || s.Dash != Solid || s.BrowserText {
		t.Errorf("v1 trend: %+v", s)
	}
	if s := style(1); s.Line != blue || s.Fill != (color.NRGBA{41, 98, 255, 51}) {
		t.Errorf("v1 rect without colour: line %v, fill %v", s.Line, s.Fill)
	}
	if s := style(2); !s.BrowserText {
		t.Error("a v1 text isn't BrowserText")
	}
	if s := style(3); s.BrowserText || s.Text != (color.NRGBA{0x13, 0x17, 0x22, 255}) {
		t.Errorf("a text with textColor: %+v", s)
	}
	// The fill follows the line it was saved with (decision 5).
	if s := style(4); s.Line != (color.NRGBA{0x9c, 0x27, 0xb0, 255}) || s.Fill != (color.NRGBA{0x9c, 0x27, 0xb0, 51}) {
		t.Errorf("a rect in #9c27b0: line %v, fill %v", s.Line, s.Fill)
	}
	// A colour that doesn't parse is the browser's blue.
	if s := style(5); s.Line != blue {
		t.Errorf("a trend in \"blue\": %v", s.Line)
	}
}

func TestStyleTakesTheToolsDefaults(t *testing.T) {
	defaults := Style{
		Line: color.NRGBA{1, 2, 3, 255}, Width: 1, Dash: Dotted, Fill: color.NRGBA{4, 5, 6, 38},
		Text: color.NRGBA{7, 8, 9, 255}, FontSize: 12,
		Levels: []Level{{Value: 0.5, Color: color.NRGBA{10, 11, 12, 255}, Visible: true}},
		Stop:   color.NRGBA{13, 14, 15, 51}, Target: color.NRGBA{16, 17, 18, 51},
	}
	for _, id := range []string{"trend", "fib", "text"} {
		override(t, id, Behaviour{Defaults: func() Style { return defaults }})
		points := `[{"time": 1, "price": 2}, {"time": 3, "price": 4}]`
		d, ok := Decode(parse(t, `[{"type": "`+id+`", "points": `+points+`}]`)[0])
		if !ok {
			t.Fatalf("%s doesn't decode", id)
		}
		s := d.Style()
		want := defaults
		if id != "fib" {
			want.Line = color.NRGBA{41, 98, 255, 255} // the browser's blue (decision 4)
		}
		want.Fill = want.Line
		want.Fill.A = 38
		want.BrowserText = id == "text"
		if s.Line != want.Line || s.Width != want.Width || s.Dash != want.Dash || s.Fill != want.Fill || s.Text != want.Text ||
			s.FontSize != want.FontSize || len(s.Levels) != 1 || s.Levels[0] != want.Levels[0] || s.Stop != want.Stop ||
			s.Target != want.Target || s.BrowserText != want.BrowserText {
			t.Errorf("%s:\n got %+v\nwant %+v", id, s, want)
		}
	}
}

func TestAnOpaqueDefaultFillStays(t *testing.T) {
	id := "note"
	label := color.NRGBA{0x22, 0x22, 0x22, 255} // a Note's label
	override(t, id, Behaviour{Defaults: func() Style { return Style{Line: color.NRGBA{1, 2, 3, 255}, Width: 1, Fill: label} }})
	d, _ := Decode(parse(t, `[{"type": "`+id+`", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}, {"time": 5, "price": 6}]}]`)[0])
	if s := d.Style(); s.Fill != label {
		t.Errorf("fill %v, want %v", s.Fill, label)
	}
}

func TestStyleReadsV2(t *testing.T) {
	d, ok := Decode(byID(t, fixture(t), "i1k9x2a0"))
	if !ok {
		t.Fatal("the design's trend doesn't decode")
	}
	s := d.Style()
	if s.Line != (color.NRGBA{41, 98, 255, 255}) || s.Width != 2 || s.Dash != Dashed ||
		s.Fill != (color.NRGBA{41, 98, 255, 51}) || s.Text != (color.NRGBA{0x13, 0x17, 0x22, 255}) || s.FontSize != 14 {
		t.Errorf("%+v", s)
	}

	long, _ := Decode(byID(t, fixture(t), "v2lng0001"))
	if s := long.Style(); s.Stop != (color.NRGBA{242, 54, 69, 51}) || s.Target != (color.NRGBA{8, 153, 129, 51}) ||
		s.Line != (color.NRGBA{0x80, 0x80, 0x80, 255}) {
		t.Errorf("long: %+v", s)
	}

	levels, _ := Decode(byID(t, fixture(t), "v2unk0001"))
	if s := levels.Style(); len(s.Levels) != 1 || s.Levels[0] != (Level{0.5, color.NRGBA{0xff, 0x98, 0, 255}, true}) || s.Width != 1 {
		t.Errorf("levels: %+v", s)
	}

}

func TestALevelWithoutAColour(t *testing.T) {
	id := "fib"
	teal := color.NRGBA{0x08, 0x99, 0x81, 255}
	override(t, id, Behaviour{Defaults: func() Style {
		return Style{Line: color.NRGBA{0x80, 0x80, 0x80, 255}, Width: 2, Levels: []Level{{0.618, teal, true}}}
	}})
	ds := parse(t, `[{"type": "`+id+`", "color": "#ff0000",
		"points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}, {"time": 5, "price": 6}],
		"style": {"levels": [
			{"value": 0.618, "visible": false},
			{"color": "#ffffff"},
			{"value": 1, "color": "nope"}
		]}}]`)
	d, _ := Decode(ds[0])
	// The default level's colour for its value, else the tool's default line colour, not the saved one; a
	// level without a value is left out.
	want := []Level{{0.618, teal, false}, {1, color.NRGBA{0x80, 0x80, 0x80, 255}, true}}
	if got := d.Style().Levels; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("levels: %+v, want %+v", got, want)
	}
}

func TestStyleClamps(t *testing.T) {
	for _, c := range []struct {
		style string
		width float64
		dash  Dash
	}{
		{`{"width": 9}`, 4, Solid},
		{`{"width": 0}`, 1, Solid},
		{`{"width": -3}`, 1, Solid},
		{`{"width": 3}`, 3, Solid},
		{`{"width": "2"}`, 2, Solid},
		{`{"dash": "wavy"}`, 2, Solid},
		{`{"dash": "dotted"}`, 2, Dotted},
		{`{"dash": "dashed"}`, 2, Dashed},
		{`{"dash": "solid"}`, 2, Solid},
		{`{"fontSize": 0}`, 2, Solid},
	} {
		d, _ := Decode(parse(t, `[{"type": "trend", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}], "style": `+c.style+`}]`)[0])
		if s := d.Style(); s.Width != c.width || s.Dash != c.dash || !(s.FontSize > 0) {
			t.Errorf("%s: width %v, dash %v, font size %v", c.style, s.Width, s.Dash, s.FontSize)
		}
	}
}

func TestSetPointsKeepsExtra(t *testing.T) {
	ds := fixture(t)
	raw := byID(t, ds, "v2unk0001")
	d, _ := Decode(raw)
	d.SetPoints([]Point{{1718841600, 65000}, {1719446400, 67000.25}})

	var want []map[string]any
	if err := json.Unmarshal(written(t, raw), &want); err != nil {
		t.Fatal(err)
	}
	pts := want[0]["points"].([]any)
	p0, p1 := pts[0].(map[string]any), pts[1].(map[string]any)
	p0["time"], p0["price"] = 1718841600, 65000
	p1["time"], p1["price"] = 1719446400, 67000.25
	exp, _ := json.Marshal(want)
	sameJSON(t, written(t, d.Raw), exp)
	if d.Points[1] != (Point{1719446400, 67000.25}) {
		t.Errorf("Points: %v", d.Points)
	}
	// The drawing it was decoded from is as it was.
	if *raw.Points[0].Time != 1718755200 || *raw.Points[1].Price != 66500 {
		t.Errorf("SetPoints changed the drawing it was decoded from: %v %v", *raw.Points[0].Time, *raw.Points[1].Price)
	}

	// A price that didn't fit is replaced; the other keys stay.
	odd := parse(t, `[{"type": "hline", "points": [{"time": 1, "price": 2, "x": {"y": 1}}]}]`)[0]
	h, _ := Decode(odd)
	h.Raw.Points[0].Extra["price"] = json.RawMessage(`"2"`)
	h.Raw.Points[0].Price = nil
	h.SetPoints([]Point{{5, 6}})
	sameJSON(t, written(t, h.Raw), []byte(`[{"type": "hline", "points": [{"time": 5, "price": 6, "x": {"y": 1}}]}]`))

	// More points than there were.
	h.SetPoints([]Point{{5, 6}, {7, 8}})
	sameJSON(t, written(t, h.Raw), []byte(`[{"type": "hline", "points": [{"time": 5, "price": 6, "x": {"y": 1}}, {"time": 7, "price": 8}]}]`))
}

func TestEditChangesOnlyItsKeys(t *testing.T) {
	raw := byID(t, fixture(t), "v2unk0001")
	var want []map[string]any
	if err := json.Unmarshal(written(t, raw), &want); err != nil {
		t.Fatal(err)
	}
	d, _ := Decode(raw)
	d.Edit(func(r *state.Drawing) {
		r.Color = new("#f23645")
	})
	want[0]["color"] = "#f23645"
	exp, _ := json.Marshal(want)
	sameJSON(t, written(t, d.Raw), exp)
	if d.Style().Line != (color.NRGBA{0xf2, 0x36, 0x45, 255}) {
		t.Errorf("Style after Edit: %v", d.Style().Line)
	}
	if *raw.Color != "#2962ff" {
		t.Errorf("Edit changed the drawing it was decoded from: %s", *raw.Color)
	}

	// Edit reads the points again.
	d.Edit(func(r *state.Drawing) {
		r.Points[0].Price = new(1.5)
	})
	if d.Points[0].Price != 1.5 {
		t.Errorf("Points after Edit: %v", d.Points)
	}
}

// A point that isn't finite would be written as null, and the drawing couldn't be read again: SetPoints
// refuses it and leaves the drawing as it was.
func TestSetPointsRefusesNaN(t *testing.T) {
	raw := parse(t, `[{"type": "trend", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]}]`)[0]
	d, _ := Decode(raw)
	before := written(t, d.Raw)
	for _, p := range [][]Point{{{5, 6}, {math.NaN(), 8}}, {{math.Inf(1), 6}, {7, 8}}, {{5, math.Inf(-1)}, {7, 8}}} {
		if d.SetPoints(p) {
			t.Errorf("SetPoints(%v) is true", p)
		}
		sameJSON(t, written(t, d.Raw), before)
		if d.Points[0] != (Point{1, 2}) {
			t.Errorf("Points after a refused SetPoints: %v", d.Points)
		}
	}
	if !d.SetPoints([]Point{{5, 6}, {7, 8}}) {
		t.Error("SetPoints of finite points is false")
	}
}

// Edit reads the drawing again as Decode does: its Info follows its type, and one it leaves unreadable has
// no Info and no points, so that it is neither drawn nor hit, as a drawing that didn't decode.
func TestEditDecodesAgain(t *testing.T) {
	raw := parse(t, `[{"type": "trend", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]}]`)[0]
	d, _ := Decode(raw)
	if !d.Edit(func(r *state.Drawing) { r.Type = new("rect") }) || d.Info == nil || d.Info.ID != "rect" {
		t.Errorf("after a change of type: Info %+v", d.Info)
	}
	if d.Edit(func(r *state.Drawing) { r.Points[1].Price = nil }) {
		t.Error("Edit is true for a drawing it left without a price")
	}
	if d.Info != nil || d.Points != nil || d.Raw.Points[1].Price != nil {
		t.Errorf("an unreadable drawing: Info %+v, Points %v", d.Info, d.Points)
	}
	if !d.Edit(func(r *state.Drawing) { r.Points[1].Price = new(9.0) }) || d.Info.ID != "rect" || d.Points[1] != (Point{3, 9}) {
		t.Errorf("readable again: Info %+v, Points %v", d.Info, d.Points)
	}
}

// A drawing's style is worked out once, not in every frame, and again after an Edit.
func TestStyleIsReadOnce(t *testing.T) {
	calls := 0
	override(t, "trend", Behaviour{Defaults: func() Style { calls++; return fallback() }})
	d, _ := Decode(parse(t, `[{"type": "trend", "color": "#f23645", "points": [{"time": 1, "price": 2}, {"time": 3, "price": 4}]}]`)[0])
	d.Style()
	if s := d.Style(); calls != 1 || s.Line != (color.NRGBA{0xf2, 0x36, 0x45, 255}) {
		t.Errorf("%d reads, line %v", calls, s.Line)
	}
	d.Edit(func(r *state.Drawing) { r.Color = new("#089981") })
	if s := d.Style(); calls != 2 || s.Line != (color.NRGBA{0x08, 0x99, 0x81, 255}) {
		t.Errorf("after Edit: %d reads, line %v", calls, s.Line)
	}
}

// Pane is the saved "pane", "" without one (Task D68b).
func TestDrawingPane(t *testing.T) {
	pane := "r1"
	d, ok := Decode(state.Drawing{ID: new("a"), Type: new("trend"), Pane: &pane,
		Points: []state.Point{{Time: new(1.0), Price: new(2.0)}, {Time: new(3.0), Price: new(4.0)}}})
	if !ok || d.Pane() != "r1" {
		t.Errorf("the pane is %q (%v)", d.Pane(), ok)
	}
	d.Raw.Pane = nil
	if d.Pane() != "" {
		t.Errorf("without one it is %q", d.Pane())
	}
}

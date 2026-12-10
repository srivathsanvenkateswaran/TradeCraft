package shell

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// rawOne is a saved drawing from its JSON, as the state reads it.
func rawOne(t *testing.T, js string) state.Drawing {
	t.Helper()
	st, err := state.Parse([]byte(`{"drawings":{"s":[` + js + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ds, _ := st.Drawings.Get("s")
	return ds[0]
}

// decodeOne is a drawing from its JSON.
func decodeOne(t *testing.T, js string) drawings.Drawing {
	t.Helper()
	d, ok := drawings.Decode(rawOne(t, js))
	if !ok {
		t.Fatalf("%s doesn't decode", js)
	}
	return d
}

// A key that isn't saved reads as the tool's default: a Trendline is #2962ff, 2 px, solid, with text in the
// same blue at 14; a saved key reads as saved.
func TestStyleValueDefaults(t *testing.T) {
	d := decodeOne(t, `{"id":"A","type":"trend","points":[{"time":1,"price":2},{"time":3,"price":4}]}`)
	blue := color.NRGBA{0x29, 0x62, 0xff, 0xff}
	for _, c := range []struct {
		key  string
		want any
	}{
		{"color", blue}, {"style.textColor", blue}, {"style.width", 2.0}, {"style.dash", "solid"},
		{"style.fontSize", 14.0}, {"text", ""}, {"points.1.price", 4.0}, {"points.0.time", 1.0},
		{"inputs.accountSize", 1000.0}, {"inputs.risk", 25.0}, {"inputs.riskUnit", "percent"},
		{"inputs.leverage", 10000.0}, // PR 8's positions (30.4, P)
	} {
		if got := styleValue(&d, c.key); got != c.want {
			t.Errorf("%s reads %v (%T), want %v", c.key, got, got, c.want)
		}
	}
	d = decodeOne(t, `{"id":"A","type":"trend","points":[{"time":1,"price":2},{"time":3,"price":4}],"color":"rgba(242, 54, 69, 0.5)","text":"hi","style":{"width":3,"dash":"dotted"}}`)
	for _, c := range []struct {
		key  string
		want any
	}{
		{"color", color.NRGBA{242, 54, 69, 128}}, {"style.width", 3.0}, {"style.dash", "dotted"}, {"text", "hi"},
	} {
		if got := styleValue(&d, c.key); got != c.want {
			t.Errorf("saved: %s reads %v, want %v", c.key, got, c.want)
		}
	}
}

// setStyle writes the key it is given and keeps every other key of the drawing, its style and its points,
// known or not; the drawing it was given a copy of doesn't change. A value equal to the default is written.
func TestSetStyleKeepsUnknownKeys(t *testing.T) {
	js := `{"id":"A","type":"trend","points":[{"time":1,"price":2,"bar":7},{"time":3,"price":4}],"color":"#2962ff","mine":1,"style":{"width":3,"glow":true}}`
	orig := rawOne(t, js)
	raw := orig
	setStyle(&raw, "style.dash", "dashed")
	setStyle(&raw, "color", color.NRGBA{242, 54, 69, 128})
	setStyle(&raw, "points.0.price", 9.5)
	setStyle(&raw, "style.width", 2.0)
	got := oneJSON(t, raw)
	want := `[{"id":"A","type":"trend","points":[{"time":1,"price":9.5,"bar":7},{"time":3,"price":4}],"color":"rgba(242, 54, 69, 0.5)","style":{"width":2,"dash":"dashed","glow":true},"mine":1}]`
	if got != want {
		t.Errorf("after setStyle:\n%s\nwant\n%s", got, want)
	}
	if b := oneJSON(t, orig); b != `[{"id":"A","type":"trend","points":[{"time":1,"price":2,"bar":7},{"time":3,"price":4}],"color":"#2962ff","style":{"width":3,"glow":true},"mine":1}]` {
		t.Errorf("the original changed: %s", b)
	}
}

// placeTool places a drawing of tool id with two clicks and returns it as the state has it.
func (ts *testShell) placeTool(t *testing.T, id string) state.Drawing {
	t.Helper()
	before := len(ts.savedDrawings(btc))
	ts.armTool(id)
	x0, y0 := ts.inChart(0.3, 0.3)
	x1, y1 := ts.inChart(0.45, 0.4)
	ts.w.Click(x0, y0)
	ts.w.Click(x1, y1)
	ts.w.Frame()
	ds := ts.savedDrawings(btc)
	if len(ds) != before+1 {
		t.Fatalf("placing a %s left %v", id, drawingIDs(ds))
	}
	return ds[len(ds)-1]
}

// A colour and a width changed from the toolbar are the next Trendline's (30.3).
func TestAStyleChangeIsTheToolsNextStyle(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.clickToolbar(t, "Line tool width")
	ts.clickText(t, "4px")
	ts.w.Frame()
	d := ts.placeTool(t, "trend")
	if d.Color == nil || *d.Color != "#f23645" || d.Style == nil || d.Style.Width == nil || *d.Style.Width != 4 {
		t.Errorf("the next Trendline is %s", oneJSON(t, d))
	}
}

// The dialog's Ok sets the tool's style; Cancel leaves it.
func TestTheDialogsOkSetsTheToolsStyle(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.pickWidth(t, 3)
	ts.clickButton(t, "Ok")
	d := ts.placeTool(t, "trend")
	if d.Style == nil || d.Style.Width == nil || *d.Style.Width != 3 {
		t.Errorf("after Ok the next Trendline is %s", oneJSON(t, d))
	}
}

func TestCancelLeavesTheToolsStyle(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.pickWidth(t, 3)
	ts.clickButton(t, "Cancel")
	d := ts.placeTool(t, "trend")
	if d.Style != nil && d.Style.Width != nil {
		t.Errorf("after Cancel the next Trendline is %s", oneJSON(t, d))
	}
	var styles map[string]ToolStyle
	ts.prefs.view(func(p *Prefs) { styles = p.Draw.Styles })
	if len(styles) != 0 {
		t.Errorf("the prefs keep %v", styles)
	}
}

// A Ray placed after a Trendline's change has the Ray's own defaults.
func TestAnotherToolKeepsItsOwn(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	d := ts.placeTool(t, "ray")
	if d.Color == nil || *d.Color != "#2962ff" || d.Style != nil {
		t.Errorf("the Ray is %s", oneJSON(t, d))
	}
}

// The tool's style is in the prefs, which a new window reads.
func TestTheToolsStyleSurvivesARestart(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Style")
	ts.clickText(t, "Dotted line")
	ts.w.Frame()
	ts.Close()
	again := openTestShell(t, string(ts.store.Raw()), ts.mem, image.Pt(1280, 800), 1)
	waitForLoad(t, again.Shell, again.w, again.data)
	again.w.Frame()
	d := again.placeTool(t, "trend")
	if d.Style == nil || d.Style.Dash == nil || *d.Style.Dash != "dotted" {
		t.Errorf("after a restart the Trendline is %s", oneJSON(t, d))
	}
	if !strings.Contains(string(ts.mem.b), `"styles":{"trend":{"style":{"dash":"dotted"}}}`) {
		t.Errorf("the prefs are %s", ts.mem.b)
	}
}

// Only the style is kept: never the points, the text or a position's inputs.
func TestPointsAndTextArentPartOfTheStyle(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.pickTab(t, "Text")
	ts.typeInRow(t, 2, 0, "note")
	ts.pickTab(t, "Coordinates")
	ts.typeInRow(t, 0, 0, "107.5")
	ts.clickButton(t, "Ok")
	var styles map[string]ToolStyle
	ts.prefs.view(func(p *Prefs) { styles = p.Draw.Styles })
	if len(styles) != 0 {
		t.Errorf("the prefs keep %v after a text and a point", styles)
	}
	d := ts.placeTool(t, "trend")
	if d.Text != nil {
		t.Errorf("the next Trendline has the text %q", *d.Text)
	}
}

// The remembered style shows from the first point of placing: the preview is in the remembered colour.
func TestThePlacingPreviewHasTheToolsStyle(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.armTool("trend")
	x0, y0 := ts.inChart(0.3, 0.3)
	x1, y1 := ts.inChart(0.45, 0.4)
	ts.w.Click(x0, y0)
	ts.w.Move(x1, y1)
	ts.w.Frame()
	d, ok := ts.chart.Preview()
	if !ok || d.Style().Line != theme.Hex("#f23645") {
		t.Errorf("the preview is %v in %v", ok, d.Style().Line)
	}
}

// A tool's remembered style is a type of its own in the prefs: the line colour beside the style, never in
// it, so that a style copied into a drawing has no "color" of the drawing's own level.
func TestAToolStyleKeepsTheColourApart(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	var ts0 ToolStyle
	ts.prefs.view(func(p *Prefs) { ts0 = p.Draw.Styles["trend"] })
	if ts0.Color == nil || *ts0.Color != "#f23645" {
		t.Errorf("the tool style's colour is %v", ts0.Color)
	}
	if _, ok := ts0.Style.Extra["color"]; ok {
		t.Error("the colour is in the style")
	}
	ts.Close()
	if !strings.Contains(string(ts.mem.b), `"styles":{"trend":{"color":"#f23645"}}`) {
		t.Errorf("the prefs are %s", ts.mem.b)
	}
	var back ToolStyle
	if err := back.UnmarshalJSON([]byte(`{"color":"#089981","style":{"width":3},"later":1}`)); err != nil || back.Color == nil || *back.Color != "#089981" || back.Style.Width == nil || *back.Style.Width != 3 {
		t.Errorf("read %+v, %v", back, err)
	}
	if b, _ := back.MarshalJSON(); string(b) != `{"color":"#089981","style":{"width":3},"later":1}` {
		t.Errorf("wrote %s", b)
	}
}

// The fill a first line colour writes (decision 5) is remembered with the colour: the next drawing of the
// tool has the new line and the old fill apart, as on TradingView, and not a fill following its line.
func TestTheRememberedStyleKeepsTheWrittenFill(t *testing.T) {
	ts, _ := drawShell(t, boxTool(t))
	ts.selectDrawing(t, "R")
	ts.clickToolbar(t, "Line tool colors")
	ts.clickButton(t, "#f23645")
	var got ToolStyle
	ts.prefs.view(func(p *Prefs) { got = p.Draw.Styles["rect"] })
	if got.Color == nil || *got.Color != "#f23645" || got.Style.Fill == nil || *got.Style.Fill != "rgba(156, 39, 176, 0.2)" {
		t.Errorf("the rectangle's remembered style is %+v, %v", got.Color, got.Style.Fill)
	}
}

// fakeToolKeys has the tool-key hook read and write a test key, "offset", as PR 7's drawings.KeyValue and
// SetKey will for a Parallel channel: read from the text, written as a width in the style.
func fakeToolKeys(t *testing.T) {
	t.Helper()
	kv, sk := toolKeyValue, toolSetKey
	t.Cleanup(func() { toolKeyValue, toolSetKey = kv, sk })
	toolKeyValue = func(d *drawings.Drawing, key string) (any, bool) {
		if key != "offset" {
			return nil, false
		}
		return 42.0, true
	}
	toolSetKey = func(raw *state.Drawing, key string, v any) bool {
		f, ok := v.(float64)
		if key != "offset" || !ok {
			return false
		}
		if raw.Style == nil {
			raw.Style = &state.Style{}
		}
		raw.Style.Width = new(f)
		return true
	}
}

// A key a tool has of its own is read and written through the one hook, which PR 7's functions replace.
func TestToolKeysGoThroughOneHook(t *testing.T) {
	fakeToolKeys(t)
	d := decodeOne(t, `{"id":"A","type":"trend","points":[{"time":1,"price":2},{"time":3,"price":4}]}`)
	if got := styleValue(&d, "offset"); got != 42.0 {
		t.Errorf("offset reads %v", got)
	}
	raw := d.Raw
	shared := &state.Style{}
	raw.Style = shared
	setStyle(&raw, "offset", 3.0)
	if raw.Style == nil || raw.Style.Width == nil || *raw.Style.Width != 3 || shared.Width != nil {
		t.Errorf("offset wrote %s; the style it shared %+v", oneJSON(t, raw), shared)
	}
}

// A style key schema v2 doesn't name is written as JSON a browser reads: a colour as its CSS text.
func TestAnUnknownStyleKeyIsWrittenAsCSS(t *testing.T) {
	raw := rawOne(t, `{"id":"A","type":"trend","points":[{"time":1,"price":2},{"time":3,"price":4}]}`)
	setStyle(&raw, "style.glowColor", color.NRGBA{242, 54, 69, 255})
	setStyle(&raw, "style.fillVisible", false)
	if got := oneJSON(t, raw); !strings.Contains(got, `"glowColor":"#f23645"`) || !strings.Contains(got, `"fillVisible":false`) {
		t.Errorf("wrote %s", got)
	}
}

// Only the style's named keys and what the tool-key hook writes into the style are remembered; a style key
// schema v2 doesn't name, and a tool key that writes points, aren't.
func TestOnlyStyleKeysAreRemembered(t *testing.T) {
	fakeToolKeys(t)
	ts, _ := drawShell(t)
	ts.rememberStyle("trend", "style.glowColor", color.NRGBA{242, 54, 69, 255})
	ts.rememberStyle("trend", "points.0.price", 5.0)
	var got map[string]ToolStyle
	ts.prefs.view(func(p *Prefs) { got = p.Draw.Styles })
	if len(got) != 0 {
		t.Errorf("remembered %+v", got)
	}
	ts.rememberStyle("trend", "offset", 3.0)
	ts.prefs.view(func(p *Prefs) { got = p.Draw.Styles })
	if st := got["trend"].Style; st.Width == nil || *st.Width != 3 {
		t.Errorf("the hook's write isn't remembered: %+v", got)
	}
}

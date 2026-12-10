package shell

import (
	"encoding/json"
	"image"
	"image/color"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// selectedShell is drawShell with Trendline A selected by a click on it.
func selectedShell(t *testing.T, more ...string) (*testShell, *int) {
	t.Helper()
	ts, writes := drawShell(t, more...)
	ts.selectDrawing(t, "A")
	return ts, writes
}

// selectDrawing clicks drawing id, which selects it.
func (ts *testShell) selectDrawing(t *testing.T, id string) {
	t.Helper()
	ts.w.Click(ts.onDrawing(t, id))
	ts.w.Frame()
	if sel, _ := ts.chart.Selected(); sel != id {
		t.Fatalf("a click on %s selected %q", id, sel)
	}
}

// toolbarNames is the toolbar's buttons left to right, by their names, or nil while it isn't shown.
func (ts *testShell) toolbarNames() []string {
	if !ts.tbar.shown {
		return nil
	}
	var names []string
	for _, c := range ts.tbar.controls {
		names = append(names, c.area.Label)
	}
	return names
}

// clickToolbar clicks the toolbar's button with that name.
func (ts *testShell) clickToolbar(t *testing.T, name string) {
	t.Helper()
	for _, c := range ts.tbar.controls {
		if c.area.Label == name {
			ts.w.Click(float32(c.rect.Min.X+c.rect.Dx()/2), float32(c.rect.Min.Y+c.rect.Dy()/2))
			ts.w.Frame()
			return
		}
	}
	t.Fatalf("the toolbar has no %q: %v", name, ts.toolbarNames())
}

// clickButton clicks the window's button with that name, as screen readers know it.
func (ts *testShell) clickButton(t *testing.T, name string) {
	t.Helper()
	r, ok := ts.w.FindButton(name)
	if !ok {
		t.Fatalf("no button %q", name)
	}
	ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	ts.w.Frame()
}

// saved is drawing id of BTCUSDT as the state has it.
func (ts *testShell) saved(t *testing.T, id string) state.Drawing {
	t.Helper()
	for _, d := range ts.savedDrawings(btc) {
		if d.ID != nil && *d.ID == id {
			return d
		}
	}
	t.Fatalf("the state has no drawing %s", id)
	return state.Drawing{}
}

// undoLabel is the label of the undo stack's top entry.
func (ts *testShell) undoLabel() string {
	e, _ := ts.undos.CanUndo()
	return e.Label
}

// The toolbar shows while a drawing is selected, goes when nothing is, and while a tool is placing a drawing.
func TestToolbarShowsForTheSelection(t *testing.T) {
	ts, _ := drawShell(t)
	if ts.tbar.shown {
		t.Fatal("the toolbar shows with nothing selected")
	}
	ts.selectDrawing(t, "A")
	if !ts.tbar.shown || ts.tbar.id != "A" {
		t.Fatalf("with A selected the toolbar shows %v for %q", ts.tbar.shown, ts.tbar.id)
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.tbar.shown {
		t.Error("the toolbar stays after Esc deselected")
	}
	ts.selectDrawing(t, "A")
	ts.armTool("trend")
	x, y := ts.inChart(0.2, 0.5)
	ts.w.Click(x, y)
	ts.w.Frame()
	if !ts.chart.Placing() || ts.tbar.shown {
		t.Errorf("placing %v, the toolbar shown %v while a Trendline's first point is set", ts.chart.Placing(), ts.tbar.shown)
	}
}

// In a 1280 × 800 window the card's left edge is at 640 and its top 10 dp under the chart's (25.2). With the
// side panel open the chart ends before the card would, and the card stays on the chart, its right edge on
// the chart's.
func TestToolbarPlace(t *testing.T) {
	ts := openTestShell(t, drawingsState(), &memPrefs{b: []byte(`{"sideOpen":false}`)}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	ts.selectDrawing(t, "A")
	r := ts.tbar.card.Rect()
	if r.Min.X != 640 || r.Min.Y != ts.regions.chart.Min.Y+10 || r.Dy() != 38 {
		t.Errorf("the toolbar is at %v; the chart is at %v", r, ts.regions.chart)
	}
	ts2, _ := selectedShell(t)
	if r, c := ts2.tbar.card.Rect(), ts2.regions.chart; r.Max.X != c.Max.X || r.Min.Y != c.Min.Y+10 {
		t.Errorf("with the panel open the toolbar is at %v; the chart is at %v", r, c)
	}
}

// Trendline's toolbar: the grip, Line tool colors, Line tool text colors, Line tool width, Style, Settings,
// Lock, Remove: 322 dp, the measured 360 less More's 38. A Crossline's has no text colour.
func TestToolbarButtonsFollowTheTool(t *testing.T) {
	ts, _ := selectedShell(t)
	want := []string{"Line tool colors", "Line tool text colors", "Line tool width", "Style", "Settings", "Lock", "Remove"}
	if got := ts.toolbarNames(); !slices.Equal(got, want) {
		t.Errorf("Trendline's toolbar is %v, want %v", got, want)
	}
	if w := ts.tbar.card.Rect().Dx(); w != 322 {
		t.Errorf("Trendline's toolbar is %d dp wide, want 322", w)
	}
	cross := `{"id":"X","type":"crossline","points":[{"time":` + strconv.FormatInt(openBarTime(450), 10) + `,"price":110}],"color":"#2962ff"}`
	ts2, _ := drawShell(t, cross)
	ts2.chart.Select("X") // the middle of its box, the pane's, isn't on its lines
	ts2.w.Frame()
	want = []string{"Line tool colors", "Line tool width", "Style", "Settings", "Lock", "Remove"}
	if got := ts2.toolbarNames(); !slices.Equal(got, want) {
		t.Errorf("Crossline's toolbar is %v, want %v", got, want)
	}
	if w := ts2.tbar.card.Rect().Dx(); w != 284 {
		t.Errorf("Crossline's toolbar is %d dp wide, want 284", w)
	}
}

// A click on a swatch writes the colour once, with one undo entry, and leaves the popup open.
func TestAColourPickWritesOnce(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	if !ts.tbar.palette.IsOpen(&ts.host) {
		t.Fatal("the colour popup didn't open")
	}
	ts.clickButton(t, "#f23645")
	if *writes != 1 {
		t.Errorf("%d writes", *writes)
	}
	if d := ts.saved(t, "A"); d.Color == nil || *d.Color != "#f23645" {
		t.Errorf("the colour is %v", d.Color)
	}
	if got := ts.undoLabel(); got != "change line tool(s) color" {
		t.Errorf("the undo entry is %q", got)
	}
	if !ts.tbar.palette.IsOpen(&ts.host) {
		t.Error("the popup closed")
	}
}

// The colour button's bar is in the drawing's colour, and follows a pick.
func TestTheBarShowsTheColour(t *testing.T) {
	ts, _ := selectedShell(t)
	if got := ts.tbar.controls[0].colour; got != theme.Hex("#2962ff") {
		t.Errorf("the bar is %v", got)
	}
	ts.clickToolbar(t, "Line tool colors")
	ts.clickButton(t, "#f23645")
	if got := ts.tbar.controls[0].colour; got != theme.Hex("#f23645") {
		t.Errorf("after the pick the bar is %v", got)
	}
}

// The width menu: 4px writes style.width 4, and the button reads 4px.
func TestWidthMenu(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Line tool width")
	if _, ok := ts.w.Find("2px"); !ok {
		t.Fatal("no width menu")
	}
	ts.clickText(t, "4px")
	ts.w.Frame()
	d := ts.saved(t, "A")
	if *writes != 1 || d.Style == nil || d.Style.Width == nil || *d.Style.Width != 4 {
		t.Errorf("%d writes, the style %+v", *writes, d.Style)
	}
	if got := ts.tbar.controls[2].text; got != "4px" {
		t.Errorf("the button reads %q", got)
	}
	if got := ts.undoLabel(); got != "change trendline" {
		t.Errorf("the undo entry is %q", got)
	}
}

// The style menu: Dashed line writes style.dash "dashed", labelled as TradingView's stack (30.6).
func TestStyleMenu(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Style")
	ts.clickText(t, "Dashed line")
	ts.w.Frame()
	d := ts.saved(t, "A")
	if d.Style == nil || d.Style.Dash == nil || *d.Style.Dash != "dashed" {
		t.Errorf("the style is %+v", d.Style)
	}
	if got := ts.undoLabel(); got != "change line tool(s) line style" {
		t.Errorf("the undo entry is %q", got)
	}
}

// textTool gives the Text tool a test behaviour with a text colour and a font size on its toolbar.
func textTool(t *testing.T) string {
	t.Helper()
	t.Cleanup(drawings.Override("text", drawings.Behaviour{
		Build: func(d *drawings.Drawing, sp drawings.Space, st drawings.Look, out *drawings.Scene) {
			p := drawings.Pt{X: sp.X(d.Points[0].Time), Y: sp.Y(d.Points[0].Price)}
			out.Lines = append(out.Lines, drawings.Line{A: p, B: drawings.Pt{X: p.X + 40, Y: p.Y}, Width: 2, Color: d.Style().Text, Body: true})
		},
		Toolbar: []drawings.Control{{Kind: drawings.TextColor, Name: "Text color", Key: "style.textColor"}, {Kind: drawings.FontSizeMenu, Name: "Font size", Key: "style.fontSize"}},
	}))
	return `{"id":"T","type":"text","points":[{"time":` + strconv.FormatInt(openBarTime(450), 10) + `,"price":110}],"text":"Hi","style":{"textColor":"#2962ff"}}`
}

// The font size menu: 20 writes style.fontSize 20.
func TestFontSizeMenu(t *testing.T) {
	ts, _ := drawShell(t, textTool(t))
	ts.selectDrawing(t, "T")
	ts.clickToolbar(t, "Font size")
	ts.clickText(t, "20")
	ts.w.Frame()
	d := ts.saved(t, "T")
	if d.Style == nil || d.Style.FontSize == nil || *d.Style.FontSize != 20 {
		t.Errorf("the style is %+v", d.Style)
	}
}

// 50% typed in the popup's field writes the colour as rgba.
func TestOpacityWritesRGBA(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	p := ts.tbar.palette.Rect()
	ts.w.Click(float32(p.Min.X+189+20), float32(p.Min.Y+280+13))
	ts.w.Frame()
	ts.w.Press("A", key.ModShortcut)
	ts.w.Type("50")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if d := ts.saved(t, "A"); *writes != 1 || d.Color == nil || *d.Color != "rgba(41, 98, 255, 0.5)" {
		t.Errorf("%d writes, the colour %v", *writes, d.Color)
	}
}

// Ten steps of the slider show on the chart ten times and write once, at the release.
func TestTheSliderWritesAtItsRelease(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	p := ts.tbar.palette.Rect()
	x0, y := float32(p.Min.X+12+6+157), float32(p.Min.Y+288+5)
	before := ts.tbar.overrides
	ts.w.Drag(x0, y, x0-150, y, 10)
	ts.w.Frame()
	if got := ts.tbar.overrides - before; got != 10 {
		t.Errorf("the chart was given %d previews, want 10", got)
	}
	if *writes != 1 {
		t.Errorf("%d writes", *writes)
	}
	if d := ts.saved(t, "A"); d.Color == nil || !strings.HasPrefix(*d.Color, "rgba(41, 98, 255, ") {
		t.Errorf("the colour is %v", d.Color)
	}
	if ts.chart.Overriding() {
		t.Error("the chart still draws the preview")
	}
}

// boxTool gives Rectangle a test behaviour with a fill at 0.2 that follows its line, and a line and a fill
// colour on its toolbar.
func boxTool(t *testing.T) string {
	t.Helper()
	t.Cleanup(drawings.Override("rect", drawings.Behaviour{
		Defaults: func() drawings.Style {
			return drawings.Style{Line: theme.Hex("#9c27b0"), Width: 2, Fill: color.NRGBA{0x9c, 0x27, 0xb0, 51}, Text: theme.Hex("#9c27b0"), FontSize: 14}
		},
		Build: func(d *drawings.Drawing, sp drawings.Space, st drawings.Look, out *drawings.Scene) {
			a := drawings.Pt{X: sp.X(d.Points[0].Time), Y: sp.Y(d.Points[0].Price)}
			b := drawings.Pt{X: sp.X(d.Points[1].Time), Y: sp.Y(d.Points[1].Price)}
			out.Lines = append(out.Lines, drawings.Line{A: a, B: b, Width: 2, Color: d.Style().Line, Body: true})
		},
		Toolbar: []drawings.Control{{Kind: drawings.LineColor, Name: "Line tool colors", Key: "color"}, {Kind: drawings.FillColor, Name: "Line tool backgrounds", Key: "style.fill"}},
	}))
	return `{"id":"R","type":"rect","points":[{"time":` + strconv.FormatInt(openBarTime(445), 10) + `,"price":112},{"time":` + strconv.FormatInt(openBarTime(470), 10) + `,"price":106}],"color":"#9c27b0"}`
}

// The first line colour of a drawing whose fill isn't saved writes the fill it had: the old colour at 0.2.
func TestTheFirstColourChangeKeepsTheFill(t *testing.T) {
	ts, _ := drawShell(t, boxTool(t))
	ts.selectDrawing(t, "R")
	ts.clickToolbar(t, "Line tool colors")
	ts.clickButton(t, "#f23645")
	d := ts.saved(t, "R")
	if d.Style == nil || d.Style.Fill == nil || *d.Style.Fill != "rgba(156, 39, 176, 0.2)" || *d.Color != "#f23645" {
		t.Errorf("the rectangle is %s", oneJSON(t, d))
	}
	// A Trendline has no fill of its own: none is written.
	ts2, _ := selectedShell(t)
	ts2.clickToolbar(t, "Line tool colors")
	ts2.clickButton(t, "#f23645")
	if d := ts2.saved(t, "A"); d.Style != nil {
		t.Errorf("the Trendline got a style: %s", oneJSON(t, d))
	}
}

// A drag of the grip moves the toolbar, the place is kept in Prefs.Draw.ToolbarAt, and a new shell puts it
// there.
func TestDraggingTheToolbarIsKept(t *testing.T) {
	ts, _ := selectedShell(t)
	r := ts.tbar.card.Rect()
	ts.w.Drag(float32(r.Min.X+12), float32(r.Min.Y+19), float32(r.Min.X+12-200), float32(r.Min.Y+19+100), 5)
	ts.w.Frame()
	want := r.Min.Add(image.Pt(-200, 100))
	if got := ts.tbar.card.Rect().Min; got != want {
		t.Fatalf("after the drag the toolbar is at %v, want %v", got, want)
	}
	var at *[2]int
	ts.prefs.view(func(p *Prefs) { at = p.Draw.ToolbarAt })
	c := ts.regions.chart.Min
	if at == nil || at[0] != want.X-c.X || at[1] != want.Y-c.Y {
		t.Fatalf("the prefs keep %v", at)
	}
	ts.Close()
	again := openTestShell(t, string(ts.store.Raw()), ts.mem, image.Pt(1280, 800), 1)
	waitForLoad(t, again.Shell, again.w, again.data)
	again.w.Frame()
	again.selectDrawing(t, "A")
	if got := again.tbar.card.Rect().Min; got != want {
		t.Errorf("a new window puts the toolbar at %v, want %v", got, want)
	}
}

// A removal elsewhere takes the selection, and the open popup closes without writing.
func TestThePopupClosesWhenTheSelectionGoes(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	ts.remote(t, trendJSON("B", 430, 118, 470, 103))
	if ts.tbar.palette.IsOpen(&ts.host) || ts.tbar.shown {
		t.Errorf("after A went: the popup open %v, the toolbar %v", ts.tbar.palette.IsOpen(&ts.host), ts.tbar.shown)
	}
	if *writes != 0 {
		t.Errorf("%d writes", *writes)
	}
	// And a menu: B selected, its width menu open, Esc on the chart deselects.
	ts.selectDrawing(t, "B")
	ts.clickToolbar(t, "Line tool width")
	if !ts.tbar.menu.IsOpen(&ts.host) {
		t.Fatal("the width menu didn't open")
	}
	ts.remote(t)
	if ts.tbar.menu.IsOpen(&ts.host) {
		t.Error("the menu stays open after its drawing went")
	}
}

// ⌫ removes the selected drawing while the toolbar shows.
func TestBackspaceStillRemovesWithTheToolbarShown(t *testing.T) {
	ts, _ := selectedShell(t)
	if !ts.tbar.shown {
		t.Fatal("no toolbar")
	}
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	if ids := drawingIDs(ts.savedDrawings(btc)); slices.Contains(ids, "A") || ts.tbar.shown {
		t.Errorf("after ⌫: %v, the toolbar %v", ids, ts.tbar.shown)
	}
}

// Lock writes "locked": true once; the button then reads Unlock and is shown on; the chart draws no handles,
// and a drag on the drawing pans the chart (25.1).
func TestLockADrawing(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Lock")
	d := ts.saved(t, "A")
	if *writes != 1 || d.Locked == nil || !*d.Locked {
		t.Fatalf("%d writes, the drawing %s", *writes, oneJSON(t, d))
	}
	names := ts.toolbarNames()
	if !slices.Contains(names, "Unlock") || slices.Contains(names, "Lock") {
		t.Errorf("the toolbar is %v", names)
	}
	for _, c := range ts.tbar.controls {
		if c.key == "lock" && !c.area.On {
			t.Error("Unlock isn't shown on")
		}
	}
	if n, _ := ts.chart.DrawingHandles("A"); n != 0 {
		t.Errorf("a locked drawing has %d handles", n)
	}
	before := oneJSON(t, d)
	from := ts.chart.RightOffset()
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x-120, y, 6)
	ts.w.Frame()
	if got := oneJSON(t, ts.saved(t, "A")); got != before {
		t.Errorf("a drag moved the locked drawing: %s", got)
	}
	if ts.chart.RightOffset() == from {
		t.Error("a drag on the locked drawing didn't pan the chart")
	}
}

// Unlock takes the key away: a drawing that was never locked has none, and one unlocked hasn't either.
func TestUnlockRemovesTheKey(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Lock")
	ts.clickToolbar(t, "Unlock")
	d := ts.saved(t, "A")
	if *writes != 2 || d.Locked != nil || strings.Contains(oneJSON(t, d), "locked") {
		t.Errorf("%d writes, the drawing %s", *writes, oneJSON(t, d))
	}
	if !slices.Contains(ts.toolbarNames(), "Lock") {
		t.Errorf("the toolbar is %v", ts.toolbarNames())
	}
}

// Locking is one undo entry, "lock trendline", and unlocking "unlock trendline" (30.6); ⌘Z unlocks.
func TestLockIsOneUndo(t *testing.T) {
	ts, _ := selectedShell(t)
	n := ts.undos.Len()
	ts.clickToolbar(t, "Lock")
	if ts.undos.Len() != n+1 || ts.undoLabel() != "lock trendline" {
		t.Errorf("after Lock: %d entries, the top %q", ts.undos.Len()-n, ts.undoLabel())
	}
	ts.clickToolbar(t, "Unlock")
	if ts.undoLabel() != "unlock trendline" {
		t.Errorf("after Unlock the top is %q", ts.undoLabel())
	}
	ts.undoKey()
	if d := ts.saved(t, "A"); d.Locked == nil || !*d.Locked {
		t.Errorf("⌘Z after Unlock: %s", oneJSON(t, d))
	}
}

// Remove takes the drawing away with one write and one undo entry, "remove trendline", and the toolbar goes.
func TestRemoveFromTheToolbar(t *testing.T) {
	ts, writes := selectedShell(t)
	n := ts.undos.Len()
	ts.clickToolbar(t, "Remove")
	if ids := drawingIDs(ts.savedDrawings(btc)); slices.Contains(ids, "A") || *writes != 1 {
		t.Errorf("after Remove: %v, %d writes", ids, *writes)
	}
	if ts.tbar.shown || ts.undos.Len() != n+1 || ts.undoLabel() != "remove trendline" {
		t.Errorf("the toolbar %v, %d entries, the top %q", ts.tbar.shown, ts.undos.Len()-n, ts.undoLabel())
	}
	// A locked drawing can be removed from its own toolbar too.
	ts.selectDrawing(t, "B")
	ts.clickToolbar(t, "Lock")
	ts.clickToolbar(t, "Remove")
	if ids := drawingIDs(ts.savedDrawings(btc)); slices.Contains(ids, "B") {
		t.Errorf("the locked B stays: %v", ids)
	}
}

// The saved JSON of a locked drawing has "locked": true and every other key it had, for the browser.
func TestALockedDrawingStillOpensInTheBrowser(t *testing.T) {
	odd := `{"id":"O","type":"trend","points":[{"time":` + strconv.FormatInt(openBarTime(445), 10) + `,"price":109,"bar":3},{"time":` + strconv.FormatInt(openBarTime(475), 10) + `,"price":113}],"color":"#2962ff","note":"mine","style":{"width":3,"glow":1}}`
	ts, _ := drawShell(t, odd)
	before := oneJSON(t, ts.saved(t, "O"))
	ts.selectDrawing(t, "O")
	ts.clickToolbar(t, "Lock")
	got := oneJSON(t, ts.saved(t, "O"))
	var g, w []map[string]any
	if json.Unmarshal([]byte(got), &g) != nil || json.Unmarshal([]byte(before), &w) != nil || len(g) != 1 || len(w) != 1 {
		t.Fatalf("%s, %s", got, before)
	}
	w[0]["locked"] = true
	if !reflect.DeepEqual(g, w) {
		t.Errorf("locked:\n%s\nwas\n%s", got, before)
	}
}

// Esc while the opacity slider is held closes the popup and ends the preview: the chart draws the saved
// drawing again, and nothing is written.
func TestEscWhileTheSliderIsHeldEndsThePreview(t *testing.T) {
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Line tool colors")
	p := ts.tbar.palette.Rect()
	x, y := float32(p.Min.X+12+6+157), float32(p.Min.Y+288+5)
	ts.w.Pointer(pointer.Press, x, y, pointer.ButtonPrimary)
	ts.w.Pointer(pointer.Move, x-60, y, pointer.ButtonPrimary)
	ts.w.Frame()
	if !ts.chart.Overriding() {
		t.Fatal("the slider's step isn't previewed")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.tbar.palette.IsOpen(&ts.host) || ts.chart.Overriding() || *writes != 0 {
		t.Errorf("after Esc: the popup %v, the preview %v, %d writes", ts.tbar.palette.IsOpen(&ts.host), ts.chart.Overriding(), *writes)
	}
}

// A colour control over several colours, as Fib retracement's (30.4): its bar is their gradient, its popup
// has no opacity and starts opaque, and a pick writes through the tool's key hook
// with the colour's undo label.
func TestAGradientColourButton(t *testing.T) {
	kv, sk := toolKeyValue, toolSetKey
	t.Cleanup(func() { toolKeyValue, toolSetKey = kv, sk })
	red, green := theme.Hex("#f23645"), theme.Hex("#089981")
	toolKeyValue = func(d *drawings.Drawing, key string) (any, bool) {
		if key != "style.levels.*.color" {
			return nil, false
		}
		return []color.NRGBA{red, green}, true
	}
	toolSetKey = func(raw *state.Drawing, key string, v any) bool {
		c, ok := v.(color.NRGBA)
		if key != "style.levels.*.color" || !ok {
			return false
		}
		raw.Color = new(drawings.FormatColor(c))
		return true
	}
	b, _ := drawings.BehaviourOf("trend")
	nb := *b
	nb.Toolbar = []drawings.Control{{Kind: drawings.LineColor, Name: "Line tool colors", Key: "style.levels.*.color"}}
	t.Cleanup(drawings.Override("trend", nb))
	ts, _ := selectedShell(t)
	if got := ts.tbar.controls[0].gradient; !slices.Equal(got, []color.NRGBA{red, green}) {
		t.Errorf("the bar's colours are %v", got)
	}
	ts.clickToolbar(t, "Line tool colors")
	p := &ts.tbar.palette
	if p.Opacity || p.Alpha != 255 || p.Rect().Dy() != 214 {
		t.Errorf("the popup has opacity %v at %d, %d high", p.Opacity, p.Alpha, p.Rect().Dy())
	}
	ts.clickButton(t, "#ff9800")
	if d := ts.saved(t, "A"); d.Color == nil || *d.Color != "#ff9800" {
		t.Errorf("the pick wrote %s", oneJSON(t, d))
	}
	if got := ts.undoLabel(); got != "change line tool(s) color" {
		t.Errorf("the label is %q", got)
	}
}

// The toolbar's own buttons draw icons of the toolbar's family, the 28 box with 1 px lines: the gear too,
// which was the header's heavier 24-box icon.
func TestTheToolbarsIconsAreOneFamily(t *testing.T) {
	for _, key := range []string{"settings", "lock", "remove"} {
		if ic := toolbarIcon(key, false); ic == nil || ic.Box() != 28 {
			t.Errorf("%s's icon is %v", key, ic)
		}
	}
}

// A button's tooltip stays inside the window's content: below the card while the card is too near the
// chart's top for it to show above without covering the header, above once the card is lower.
func TestTheToolbarsTooltipsStayOffTheHeader(t *testing.T) {
	ts, _ := selectedShell(t)
	if side := ts.tbar.controls[0].area.Tip.Side; side != kit.Below {
		t.Errorf("at the chart's top the tooltip is on side %v", side)
	}
	r := ts.tbar.card.Rect()
	ts.w.Drag(float32(r.Min.X+12), float32(r.Min.Y+19), float32(r.Min.X+12), float32(r.Min.Y+19+200), 5)
	ts.w.Frame()
	ts.w.Frame()
	if side := ts.tbar.controls[0].area.Tip.Side; side != kit.Above {
		t.Errorf("lower on the chart the tooltip is on side %v", side)
	}
}

// A colour button's bar is 22 × 4 at 8, 27, 4 dp under its 16 dp icon at 11, 7, as measured on 2026-12-09.
func TestTheColourBarIsUnderTheIcon(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		gtx := layout.Context{Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
		size := image.Pt(gtx.Dp(38), gtx.Dp(38))
		if got, want := colourBar(gtx, size), image.Rect(8, 27, 30, 31); got != (image.Rectangle{Min: want.Min.Mul(int(scale)), Max: want.Max.Mul(int(scale))}) {
			t.Errorf("at %v×: the bar is at %v, want %v", scale, got, want)
		}
	}
}

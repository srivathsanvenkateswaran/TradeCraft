package shell

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// everyRow gives Trendline a dialog with every row kind in three tabs, its drawing and toolbar kept.
func everyRow(t *testing.T) {
	t.Helper()
	b, ok := drawings.BehaviourOf("trend")
	if !ok {
		t.Fatal("Trendline isn't built")
	}
	nb := *b
	nb.Settings = []drawings.Tab{
		{Name: "Style", Rows: []drawings.Row{
			{Kind: drawings.RowLine, Label: "Line", Key: "color"},
			{Kind: drawings.RowSelect, Label: "Style", Key: "style.dash", Options: []string{"Line", "Dashed line", "Dotted line"}},
			{Kind: drawings.RowHeader, Label: "Info"},
			{Kind: drawings.RowCheckColor, Label: "Background", Key: "style.fill"},
			{Kind: drawings.RowNumber, Label: "Risk", Key: "inputs.risk"},
		}},
		{Name: "Text", Rows: []drawings.Row{
			{Kind: drawings.RowColor, Label: "Color", Key: "style.textColor"},
			{Kind: drawings.RowSelect, Label: "Size", Key: "style.fontSize", Options: []string{"10", "12", "14", "20"}},
			{Kind: drawings.RowText, Label: "Text", Key: "text"},
		}},
		{Name: "Coordinates", Rows: []drawings.Row{
			{Kind: drawings.RowPoint, Label: "#1", Key: "points.0"},
			{Kind: drawings.RowPoint, Label: "#2", Key: "points.1"},
		}},
	}
	t.Cleanup(drawings.Override("trend", nb))
}

// drawSettingsShell is selectedShell with every row kind on Trendline, and A's dialog open from the toolbar.
func drawSettingsShell(t *testing.T) (*testShell, *int) {
	t.Helper()
	everyRow(t)
	ts, writes := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	if !ts.dset.dialog.IsOpen(&ts.host) {
		t.Fatal("Settings didn't open the dialog")
	}
	return ts, writes
}

// rowControl is the window's rectangle of control part of row i of the shown tab: 0 the main one, 1 the
// second (a point's bar number, a check box's colour).
func (ts *testShell) rowControl(t *testing.T, i, part int) image.Rectangle {
	t.Helper()
	rows := ts.dset.shown()
	if i >= len(rows) || part >= len(rows[i].rects) {
		t.Fatalf("the tab has no row %d part %d", i, part)
	}
	return rows[i].rects[part].Add(ts.dset.dialog.BodyAt())
}

// clickRow clicks control part of row i.
func (ts *testShell) clickRow(t *testing.T, i, part int) {
	t.Helper()
	r := ts.rowControl(t, i, part)
	ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	ts.w.Frame()
}

// typeInRow clicks a field of row i, types s over its text and presses Enter; not in the text's field, where
// Enter starts a line and every letter is a change.
func (ts *testShell) typeInRow(t *testing.T, i, part int, s string) {
	t.Helper()
	ts.clickRow(t, i, part)
	ts.w.Press("A", key.ModShortcut)
	ts.w.Type(s)
	if ts.dset.shown()[i].row.Kind != drawings.RowText {
		ts.w.Press(key.NameReturn, 0)
	}
	ts.w.Frame()
}

// pickTab shows the dialog's tab name. The button is looked for in the dialog: the drawing column has a button
// Text too, the Text tool's.
func (ts *testShell) pickTab(t *testing.T, name string) {
	t.Helper()
	r, ok := ts.w.FindButtonIn(name, ts.dset.dialog.Rect())
	if !ok {
		t.Fatalf("the dialog has no tab %q", name)
	}
	ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	ts.w.Frame()
}

// The Settings button opens the dialog: the tool's name, its tabs, 380 dp wide.
func TestDialogOpensFromTheToolbar(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	if _, ok := ts.w.Find("Trendline"); !ok {
		t.Error("no title Trendline")
	}
	if got := ts.dset.tabs.Labels; !slices.Equal(got, []string{"Style", "Text", "Coordinates"}) {
		t.Errorf("the tabs are %v", got)
	}
	if w := ts.dset.dialog.Rect().Dx(); w != 380 {
		t.Errorf("the dialog is %d dp wide", w)
	}
}

// The controls of a tab start at one x, 20 dp after its widest name.
func TestRowsStartAtOneX(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	x := -1
	for i, r := range ts.dset.shown() {
		if r.row.Kind == drawings.RowHeader {
			continue
		}
		c := r.rects[0]
		if r.row.Kind == drawings.RowCheckColor {
			c = r.rects[1] // the check box goes before its name, and its colour at the column
		}
		if x < 0 {
			x = c.Min.X
		}
		if c.Min.X != x {
			t.Errorf("row %d starts at %d, the first at %d", i, c.Min.X, x)
		}
	}
	label, ok := ts.w.Find("Background")
	if !ok {
		t.Fatal("no row Background")
	}
	if got, want := x+ts.dset.dialog.BodyAt().X, label.Max.X+20; got != want {
		t.Errorf("the controls start at %d, want %d: 20 after the widest name", got, want)
	}
}

// Each row kind's control at its measured size (25.5).
func TestEachRowKind(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	size := func(i, part int) image.Point { return ts.rowControl(t, i, part).Size() }
	for _, c := range []struct {
		what    string
		i, part int
		want    image.Point
	}{
		{"the line's colour and width", 0, 0, image.Pt(75, 34)},
		{"a select of long options", 1, 0, image.Pt(180, 34)},
		{"the check box", 3, 0, image.Pt(18, 18)},
		{"the check box's colour", 3, 1, image.Pt(34, 34)},
		{"the number", 4, 0, image.Pt(70, 34)},
	} {
		if got := size(c.i, c.part); got != c.want {
			t.Errorf("%s is %v, want %v", c.what, got, c.want)
		}
	}
	if got := ts.dset.shown()[2].height; got != 32 {
		t.Errorf("the header's row is %d high", got)
	}
	ts.pickTab(t, "Text")
	for _, c := range []struct {
		what    string
		i, part int
		want    image.Point
	}{
		{"the colour", 0, 0, image.Pt(34, 34)},
		{"a select of short options", 1, 0, image.Pt(100, 34)},
		{"the text", 2, 0, image.Pt(334, 94)},
	} {
		if got := size(c.i, c.part); got != c.want {
			t.Errorf("%s is %v, want %v", c.what, got, c.want)
		}
	}
	ts.pickTab(t, "Coordinates")
	if got := size(0, 0); got.Y != 34 {
		t.Errorf("a point's price is %v", got)
	}
	if got := size(0, 1); got.Y != 34 {
		t.Errorf("a point's bar is %v", got)
	}
}

// pickWidth opens row 0's colour and width popup and picks width n, and closes the popup.
func (ts *testShell) pickWidth(t *testing.T, n int) {
	t.Helper()
	ts.clickRow(t, 0, 0)
	ts.clickButton(t, string(rune('0'+n))+"px")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
}

// A width picked in the dialog shows on the chart at once, and nothing is written.
func TestAChangeShowsAtOnceAndWritesNothing(t *testing.T) {
	ts, writes := drawSettingsShell(t)
	ts.pickWidth(t, 3)
	d, ok := ts.chart.OverrideDrawing()
	if !ok || d.Style().Width != 3 {
		t.Errorf("the chart shows %v, %v", ok, d.Style().Width)
	}
	if *writes != 0 {
		t.Errorf("%d writes", *writes)
	}
	if !ts.dset.dialog.IsOpen(&ts.host) {
		t.Error("the dialog closed")
	}
}

// Three changes on two tabs and Ok: one write with the three, and three undo entries.
func TestOkWritesOnce(t *testing.T) {
	ts, writes := drawSettingsShell(t)
	n := ts.undos.Len()
	ts.pickWidth(t, 3)
	ts.pickTab(t, "Text")
	ts.typeInRow(t, 2, 0, "hello")
	ts.clickRow(t, 0, 0)
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.clickButton(t, "Ok")
	d := ts.saved(t, "A")
	if *writes != 1 || d.Style == nil || d.Style.Width == nil || *d.Style.Width != 3 || d.Text == nil || *d.Text != "hello" || d.Style.TextColor == nil || *d.Style.TextColor != "#f23645" {
		t.Errorf("%d writes, the drawing %s", *writes, oneJSON(t, d))
	}
	if got := ts.undos.Len() - n; got != 3 {
		t.Errorf("%d undo entries", got)
	}
	if ts.dset.dialog.IsOpen(&ts.host) || ts.chart.Overriding() {
		t.Error("Ok left the dialog or the preview")
	}
}

// ⌘Z after Ok takes back the last change only (30.6).
func TestUndoAfterOkTakesBackOneChange(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	ts.pickWidth(t, 3)
	ts.pickTab(t, "Text")
	ts.typeInRow(t, 2, 0, "hello")
	ts.clickRow(t, 0, 0)
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.clickButton(t, "Ok")
	if got := ts.undoLabel(); got != "change trendline text color" {
		t.Errorf("the top entry is %q", got)
	}
	ts.undoKey()
	d := ts.saved(t, "A")
	if d.Style == nil || d.Style.TextColor != nil || d.Style.Width == nil || *d.Style.Width != 3 || d.Text == nil || *d.Text != "hello" {
		t.Errorf("after ⌘Z: %s", oneJSON(t, d))
	}
}

// Ten changes and Cancel: the state is as it was, the chart draws the saved drawing, the stack didn't grow.
func TestCancelWritesNothing(t *testing.T) {
	ts, writes := drawSettingsShell(t)
	before := ts.savedJSON(btc)
	n := ts.undos.Len()
	for _, w := range []int{3, 4, 1, 2, 3} {
		ts.pickWidth(t, w)
	}
	ts.typeInRow(t, 4, 0, "12")
	ts.typeInRow(t, 4, 0, "13")
	ts.pickTab(t, "Text")
	ts.typeInRow(t, 2, 0, "a")
	ts.typeInRow(t, 2, 0, "b")
	ts.typeInRow(t, 2, 0, "c")
	ts.clickButton(t, "Cancel")
	if ts.savedJSON(btc) != before || *writes != 0 || ts.undos.Len() != n {
		t.Errorf("%d writes, %d entries; the state changed: %v", *writes, ts.undos.Len()-n, ts.savedJSON(btc) != before)
	}
	if ts.chart.Overriding() || ts.dset.dialog.IsOpen(&ts.host) {
		t.Error("Cancel left the preview or the dialog")
	}
}

// Esc and the close button are Cancel.
func TestEscAndCloseAreCancel(t *testing.T) {
	ts, writes := drawSettingsShell(t)
	ts.pickWidth(t, 4)
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.dset.dialog.IsOpen(&ts.host) || ts.chart.Overriding() || *writes != 0 {
		t.Errorf("after Esc: open %v, preview %v, %d writes", ts.dset.dialog.IsOpen(&ts.host), ts.chart.Overriding(), *writes)
	}
	ts.clickToolbar(t, "Settings")
	ts.pickWidth(t, 4)
	ts.clickButton(t, "Close")
	if ts.dset.dialog.IsOpen(&ts.host) || ts.chart.Overriding() || *writes != 0 {
		t.Errorf("after the close button: open %v, preview %v, %d writes", ts.dset.dialog.IsOpen(&ts.host), ts.chart.Overriding(), *writes)
	}
}

// The bar number plus 5 puts the point five bars on; a price typed is the point's price.
func TestCoordinatesMoveThePoint(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	ts.pickTab(t, "Coordinates")
	bar := ts.dset.shown()[0].bar.Text()
	n, err := atoiTest(bar)
	if err != nil {
		t.Fatalf("the bar number reads %q", bar)
	}
	ts.typeInRow(t, 0, 1, itoaTest(n+5))
	ts.typeInRow(t, 0, 0, "107.5")
	ts.clickButton(t, "Ok")
	d := ts.saved(t, "A")
	if *d.Points[0].Time != float64(openBarTime(445)) || *d.Points[0].Price != 107.5 {
		t.Errorf("the point is at %v, %v; want bar 445's time %d and 107.5", *d.Points[0].Time, *d.Points[0].Price, openBarTime(445))
	}
}

// A point's bar number is the chart's own index: the last bar at the load is 299, the one before 298, and
// a bar after it 300 (30.4).
func TestBarNumbersCountFromTheLoad(t *testing.T) {
	ts, _ := drawShell(t)
	bars := ts.chart.Data().Bars
	last := bars[len(bars)-1].Time
	if got := ts.barNumber(float64(last)); got != 299 {
		t.Errorf("the last bar is %d", got)
	}
	if got := ts.barNumber(float64(bars[len(bars)-2].Time)); got != 298 {
		t.Errorf("the bar before it is %d", got)
	}
	step := last - bars[len(bars)-2].Time
	if got := ts.barNumber(float64(last + step)); got != 300 {
		t.Errorf("a bar after it is %d", got)
	}
	if got := ts.barTime(300); got != float64(last+step) {
		t.Errorf("bar 300 is at %v", got)
	}
	if got := ts.barTime(298); got != float64(bars[len(bars)-2].Time) {
		t.Errorf("bar 298 is at %v", got)
	}
	// Bars loaded before the first keep the numbers: the anchor is the last bar's time at the load.
	ts.dset.anchorTime = bars[len(bars)-3].Time
	if got := ts.barNumber(float64(last)); got != 301 {
		t.Errorf("with the load's last bar two before, the last bar is %d", got)
	}
}

// The dialog opens on the tab last used for that tool.
func TestTheDialogReopensOnItsLastTab(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	ts.pickTab(t, "Coordinates")
	ts.clickButton(t, "Cancel")
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	if got := ts.dset.tabs.Selected; got != 2 {
		t.Errorf("the dialog opens on tab %d", got)
	}
}

// The drawing removed by the other window: the dialog closes and nothing is written.
func TestTheDialogClosesWhenItsDrawingGoes(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	ts.pickWidth(t, 4)
	ts.remote(t, trendJSON("B", 430, 118, 470, 103))
	if ts.dset.dialog.IsOpen(&ts.host) || ts.chart.Overriding() {
		t.Error("the dialog stays after its drawing went")
	}
	if ids := drawingIDs(ts.savedDrawings(btc)); !slices.Equal(ids, []string{"B"}) {
		t.Errorf("the state has %v", ids)
	}
}

// The browser changes the colour while the dialog has a new width: Ok keeps both, writing only the keys
// changed in the dialog.
func TestOkAfterARemoteChangeKeepsIt(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	ts.pickWidth(t, 3)
	a := trendJSON("A", 440, 104, 480, 116)
	a = a[:len(a)-len(`"#2962ff"}`)] + `"#089981"}`
	ts.remote(t, a, trendJSON("B", 430, 118, 470, 103))
	ts.clickButton(t, "Ok")
	d := ts.saved(t, "A")
	if d.Color == nil || *d.Color != "#089981" || d.Style == nil || d.Style.Width == nil || *d.Style.Width != 3 {
		t.Errorf("after Ok: %s", oneJSON(t, d))
	}
}

// ⌫ in a field of the dialog deletes a character and not the drawing.
func TestNoShortcutUnderTheDialog(t *testing.T) {
	ts, _ := drawSettingsShell(t)
	ts.pickTab(t, "Text")
	ts.typeInRow(t, 2, 0, "abc")
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	if got := ts.dset.shown()[2].text.Text(); got != "ab" {
		t.Errorf("the field reads %q", got)
	}
	if !slices.Contains(drawingIDs(ts.savedDrawings(btc)), "A") {
		t.Error("⌫ removed the drawing")
	}
	_ = theme.Dark
}

func atoiTest(s string) (int, error) { return strconv.Atoi(s) }
func itoaTest(n int) string          { return strconv.Itoa(n) }

// A point row of one part: a Horizontal line's shows the price alone, a Vertical line's the bar number
// alone, and an edit of either keeps the other coordinate as saved.
func TestAPointRowOfOnePart(t *testing.T) {
	at := strconv.FormatInt(openBarTime(450), 10)
	h := `{"id":"H","type":"hline","points":[{"time":` + at + `,"price":110}],"color":"#2962ff"}`
	v := `{"id":"V","type":"vline","points":[{"time":` + at + `,"price":107}],"color":"#2962ff"}`
	ts, _ := drawShell(t, h, v)
	for _, c := range []struct {
		id, typed   string
		parts       int
		price, bars bool
		wantT       int64
		wantP       float64
	}{
		{"H", "112.5", 1, true, false, openBarTime(450), 112.5},
		{"V", "", 1, false, true, openBarTime(452), 107},
	} {
		ts.chart.Select(c.id)
		ts.w.Frame()
		ts.clickToolbar(t, "Settings")
		ts.w.Frame()
		ts.pickTab(t, "Coordinates")
		row := ts.dset.shown()[0]
		if len(row.rects) != c.parts {
			t.Fatalf("%s: the point row has %d fields", c.id, len(row.rects))
		}
		if c.price {
			ts.typeInRow(t, 0, 0, c.typed)
		} else {
			n, _ := strconv.Atoi(row.bar.Text())
			ts.typeInRow(t, 0, 0, strconv.Itoa(n+2))
		}
		ts.clickButton(t, "Ok")
		d := ts.saved(t, c.id)
		if *d.Points[0].Time != float64(c.wantT) || *d.Points[0].Price != c.wantP {
			t.Errorf("%s: the point is %v, %v; want %d, %v", c.id, *d.Points[0].Time, *d.Points[0].Price, c.wantT, c.wantP)
		}
	}
}

// oneTab gives Trendline a dialog of one tab with rows, its drawing kept.
func oneTab(t *testing.T, rows ...drawings.Row) {
	t.Helper()
	b, _ := drawings.BehaviourOf("trend")
	nb := *b
	nb.Settings = []drawings.Tab{{Name: "Style", Rows: rows}}
	t.Cleanup(drawings.Override("trend", nb))
}

// An undo label never shows a key: a row of a key the shell has no words for is named by the row's label,
// and its check box as the label's visibility.
func TestUndoLabelsNameTheRow(t *testing.T) {
	oneTab(t,
		drawings.Row{Kind: drawings.RowCheckColor, Label: "Glow", Key: "style.glowColor"},
		drawings.Row{Kind: drawings.RowNumber, Label: "Price offset", Key: "style.glowSize"},
	)
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.clickRow(t, 0, 0) // the check box
	ts.typeInRow(t, 1, 0, "12")
	ts.clickButton(t, "Ok")
	var labels []string
	for range 2 {
		labels = append(labels, ts.undoLabel())
		ts.undoKey()
	}
	if want := []string{"change trendline price offset", "change trendline glow visibility"}; !slices.Equal(labels, want) {
		t.Errorf("the labels are %q, want %q", labels, want)
	}
}

// A RowWidth is a width alone: a select of 1px to 4px, which writes style.width.
func TestAWidthRow(t *testing.T) {
	oneTab(t, drawings.Row{Kind: drawings.RowWidth, Label: "Levels line", Key: "style.width"})
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	if _, ok := ts.w.Find("Levels line"); !ok {
		t.Error("the row has no label")
	}
	if got := ts.rowControl(t, 0, 0).Size(); got != image.Pt(100, 34) {
		t.Errorf("the width's select is %v", got)
	}
	ts.clickRow(t, 0, 0)
	ts.clickText(t, "3px")
	ts.w.Frame()
	ts.clickButton(t, "Ok")
	if d := ts.saved(t, "A"); d.Style == nil || d.Style.Width == nil || *d.Style.Width != 3 {
		t.Errorf("the drawing is %s", oneJSON(t, d))
	}
	if got := ts.undoLabel(); got != "change trendline line width" {
		t.Errorf("the label is %q", got)
	}
}

// fakeLevels has the tool-key hook give Trendline three levels, as PR 7's drawings.KeyValue gives a Fib its
// 24: a check, a value and a colour each, read from the style's extra keys "lvN.part" or their defaults, and
// written there.
func fakeLevels(t *testing.T) {
	t.Helper()
	kv, sk := toolKeyValue, toolSetKey
	t.Cleanup(func() { toolKeyValue, toolSetKey = kv, sk })
	part := func(key string) (string, bool) {
		rest, ok := strings.CutPrefix(key, "style.levels.")
		if !ok {
			return "", false
		}
		return "lv" + rest, true
	}
	toolKeyValue = func(d *drawings.Drawing, key string) (any, bool) {
		if key == "style.levels" {
			return 3, true
		}
		name, ok := part(key)
		if !ok {
			return nil, false
		}
		if d.Raw.Style != nil {
			if b, ok := d.Raw.Style.Extra[name]; ok {
				var v any
				_ = json.Unmarshal(b, &v)
				return v, true
			}
		}
		switch {
		case strings.HasSuffix(key, ".visible"):
			return true, true
		case strings.HasSuffix(key, ".value"):
			return 0.5, true
		}
		return theme.Hex("#f23645"), true
	}
	toolSetKey = func(raw *state.Drawing, key string, v any) bool {
		name, ok := part(key)
		if !ok {
			return false
		}
		if c, ok := v.(color.NRGBA); ok {
			v = drawings.FormatColor(c)
		}
		if raw.Style == nil {
			raw.Style = &state.Style{}
		}
		if raw.Style.Extra == nil {
			raw.Style.Extra = map[string]json.RawMessage{}
		}
		raw.Style.Extra[name], _ = json.Marshal(v)
		return true
	}
}

// A RowLevels row is drawn from the tool's data: a check, a value and a colour for each level, in two
// columns; each writes its own key, and its undo label says levels.
func TestALevelsRow(t *testing.T) {
	fakeLevels(t)
	oneTab(t, drawings.Row{Kind: drawings.RowLevels, Label: "Levels", Key: "style.levels"})
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	r := ts.dset.shown()[0]
	if len(r.rects) != 9 || len(r.levels) != 3 {
		t.Fatalf("the row has %d controls for %d levels", len(r.rects), len(r.levels))
	}
	if r.rects[3].Min.Y != r.rects[0].Min.Y || r.rects[3].Min.X <= r.rects[2].Max.X {
		t.Errorf("the second level isn't beside the first: %v, %v", r.rects[0], r.rects[3])
	}
	if !r.levels[1].check.Value || r.levels[1].value.Text() != "0.5" {
		t.Errorf("level 1 reads %v, %q", r.levels[1].check.Value, r.levels[1].value.Text())
	}
	ts.clickRow(t, 0, 3) // level 1's check
	ts.typeInRow(t, 0, 7, "0.618")
	ts.clickButton(t, "Ok")
	js := oneJSON(t, ts.saved(t, "A"))
	if !strings.Contains(js, `"lv1.visible":false`) || !strings.Contains(js, `"lv2.value":0.618`) {
		t.Errorf("the drawing is %s", js)
	}
	if got := ts.undoLabel(); got != "change trendline levels" {
		t.Errorf("the label is %q", got)
	}
}

// A row that says so opens its colour popup without the opacity (30.4).
func TestARowWithoutOpacity(t *testing.T) {
	oneTab(t, drawings.Row{Kind: drawings.RowColor, Label: "Color", Key: "style.textColor", NoOpacity: true})
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.clickRow(t, 0, 0)
	if p := &ts.dset.palette; !p.IsOpen(&ts.host) || p.Opacity {
		t.Errorf("the popup is open %v with opacity %v", p.IsOpen(&ts.host), p.Opacity)
	}
}

// The Text tab of a line, as TradingView's (compared on 2026-12-09): the colour and the size on one row
// without a name, the text, and Text alignment with two selects, Top and Center for a Trendline.
func TestTheTextTab(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.pickTab(t, "Text")
	for _, name := range []string{"Color", "Size"} {
		if _, ok := ts.w.Find(name); ok {
			t.Errorf("a row is named %q", name)
		}
	}
	if got := ts.rowControl(t, 0, 0).Size(); got != image.Pt(34, 34) {
		t.Errorf("the colour is %v", got)
	}
	if got := ts.rowControl(t, 0, 1).Size(); got != image.Pt(100, 34) {
		t.Errorf("the size is %v", got)
	}
	if _, ok := ts.w.Find("Text alignment"); !ok {
		t.Error("no Text alignment row")
	}
	for part, want := range []string{"Top", "Center"} {
		if got := ts.rowControl(t, 2, part).Size(); got != image.Pt(100, 34) {
			t.Errorf("alignment %d is %v", part, got)
		}
		if _, ok := ts.w.Find(want); !ok {
			t.Errorf("no %q", want)
		}
	}
	ts.clickRow(t, 2, 0)
	ts.clickText(t, "Bottom")
	ts.w.Frame()
	ts.clickButton(t, "Ok")
	if d := ts.saved(t, "A"); d.Style == nil || d.Style.TextAlign == nil || *d.Style.TextAlign != "bottom center" {
		t.Errorf("the drawing is %s", oneJSON(t, d))
	}
	if got := ts.undoLabel(); got != "change trendline text alignment" {
		t.Errorf("the label is %q", got)
	}
}

// The Coordinates tab as TradingView's (compared on 2026-12-09): rows "#1 (price, bar)", the price with the
// chart's decimals and the bar number each in a 100 × 34 field with step buttons; a step of the price is a
// tick, of the bar one bar.
func TestTheCoordinatesTab(t *testing.T) {
	ts, _ := selectedShell(t)
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.pickTab(t, "Coordinates")
	if _, ok := ts.w.Find("#1 (price, bar)"); !ok {
		t.Error("no row #1 (price, bar)")
	}
	row := ts.dset.shown()[0]
	dec := ts.chart.Decimals()
	if text, want := row.price.Text(), strconv.FormatFloat(*ts.saved(t, "A").Points[0].Price, 'f', dec, 64); text != want {
		t.Errorf("the price reads %q, want %q (%d decimals)", text, want, dec)
	}
	for part := range 2 {
		if got := ts.rowControl(t, 0, part).Size(); got != image.Pt(100, 34) {
			t.Errorf("field %d is %v", part, got)
		}
	}
	if !row.price.Stepper || !row.bar.Stepper {
		t.Error("the fields have no step buttons")
	}
	before := ts.saved(t, "A")
	ts.clickRow(t, 0, 0)
	ts.w.Press(key.NameUpArrow, 0)
	ts.w.Frame()
	ts.clickRow(t, 0, 1)
	ts.w.Press(key.NameUpArrow, 0)
	ts.w.Frame()
	ts.clickButton(t, "Ok")
	d := ts.saved(t, "A")
	tick := math.Pow(10, -float64(dec))
	if got := *d.Points[0].Price - *before.Points[0].Price; math.Abs(got-tick) > tick/10 {
		t.Errorf("a step of the price moved it by %v, want %v", got, tick)
	}
	if *d.Points[0].Time != float64(openBarTime(441)) {
		t.Errorf("a step of the bar put the point at %v, want bar 441's %d", *d.Points[0].Time, openBarTime(441))
	}
}

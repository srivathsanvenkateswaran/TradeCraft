package shell

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
)

// The settings dialog (PR 5) on the tools of PR 6 to 9: the rows those tools list, read and written through the
// tools' own keys.

// toolJSON is a saved drawing "T" of tool on the test chart's bars, between 104 and 116.
func toolJSON(tool string) string {
	pt := func(i int, p float64) string { return fmt.Sprintf(`{"time":%d,"price":%v}`, openBarTime(i), p) }
	points := pt(440, 106) + "," + pt(470, 114)
	more := ""
	switch tool {
	case "hline", "hray", "vline", "crossline":
		points = pt(455, 110)
	case "channel":
		points += "," + pt(440, 110)
	case "long":
		points = pt(440, 110) + "," + pt(470, 105)
		more = `,"target":120`
	case "short":
		points = pt(440, 110) + "," + pt(470, 115)
		more = `,"target":100`
	case "text":
		points = pt(455, 110)
		more = `,"text":"hi","style":{"textColor":"#2962ff"}`
	case "note":
		more = `,"text":"hi"`
	}
	return fmt.Sprintf(`{"id":"T","type":%q,"points":[%s],"color":"#2962ff"%s}`, tool, points, more)
}

// toolDialog is a chart with a drawing T of tool, selected, and its settings dialog open.
func toolDialog(t *testing.T, tool string) (*testShell, *int) {
	t.Helper()
	ts, writes := drawShell(t, toolJSON(tool))
	ts.chart.Select("T")
	ts.w.Frame()
	ts.w.Frame()
	if !ts.tbar.shown {
		t.Fatalf("%s: the toolbar doesn't show", tool)
	}
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	if !ts.dset.dialog.IsOpen(&ts.host) {
		t.Fatalf("%s: Settings didn't open the dialog", tool)
	}
	return ts, writes
}

// dsRowOf is the place of the shown tab's row that writes key, and fails without one.
func (ts *testShell) dsRowOf(t *testing.T, key string) int {
	t.Helper()
	for i, r := range ts.dset.shown() {
		if r.row.Key == key {
			return i
		}
	}
	t.Fatalf("the tab has no row for %s", key)
	return -1
}

// pickIn opens the select that is control part of row i and picks option.
func (ts *testShell) pickIn(t *testing.T, i, part int, option string) {
	t.Helper()
	ts.clickRow(t, i, part)
	ts.clickText(t, option)
	ts.w.Frame()
}

// Every tool's dialog draws every row of every tab: each has its controls, inside the dialog. A row kind the
// dialog doesn't know draws nothing and has none.
func TestEveryToolsDialogDrawsItsRows(t *testing.T) {
	for _, info := range drawings.Catalogue() {
		b, ok := drawings.BehaviourOf(info.ID)
		if !ok || !info.Saved || len(b.Settings) == 0 {
			if info.Saved {
				t.Errorf("%s has no dialog", info.ID)
			}
			continue
		}
		ts, _ := toolDialog(t, info.ID)
		width := ts.dset.dialog.Rect().Dx()
		for _, tab := range b.Settings {
			ts.pickTab(t, tab.Name)
			ts.w.Frame()
			rows := ts.dset.shown()
			if len(rows) != len(tab.Rows) {
				t.Fatalf("%s, %s: %d rows shown of %d", info.ID, tab.Name, len(rows), len(tab.Rows))
			}
			for i, r := range rows {
				if r.height <= 0 {
					t.Errorf("%s, %s: row %d (%s) has no height", info.ID, tab.Name, i, r.row.Label)
				}
				if r.row.Kind == drawings.RowHeader {
					continue
				}
				want := 1
				switch r.row.Kind {
				case drawings.RowCheckColor, drawings.RowTextStyle, drawings.RowTextColor, drawings.RowAlign:
					want = 2
				case drawings.RowPoint:
					want = 2
					if r.row.Part != drawings.PointBoth {
						want = 1
					}
				case drawings.RowNumber:
					want = 1 + min(1, len(r.row.Options))
				case drawings.RowLevels:
					want = 3 * 24
				}
				if len(r.rects) != want {
					t.Errorf("%s, %s: row %d (%s) has %d controls, want %d", info.ID, tab.Name, i, r.row.Label, len(r.rects), want)
				}
				for _, c := range r.rects {
					if c.Empty() || c.Min.X < 0 || c.Max.X > width {
						t.Errorf("%s, %s: row %d (%s) has a control at %v in a dialog %d wide", info.ID, tab.Name, i, r.row.Label, c, width)
					}
				}
			}
		}
		ts.clickButton(t, "Cancel")
	}
}

// A position's Inputs tab: the levels read as prices and in price steps, Ticks and Price are one level two
// ways, a new entry takes the target and the stop with it, a level stays on its side of the entry, and Risk's
// unit is the select after its field. Ok writes once, an undo entry for each field changed.
func TestAPositionsInputsTab(t *testing.T) {
	ts, writes := toolDialog(t, "long")
	sp, ok := ts.chart.DrawingSpace("T")
	if !ok {
		t.Fatal("the chart has no space")
	}
	dec := ts.chart.Decimals()
	step := math.Pow(10, -float64(dec))
	price := func(f float64) string { return fmt.Sprintf("%.*f", dec, f) }
	field := func(key string) string { return ts.dset.shown()[ts.dsRowOf(t, key)].num.Text() }
	d := ts.dsPreview()
	ticks, _ := drawings.LevelKeyValue(&d, sp, "profitLevel")
	if got := []string{field("points.0.price"), field("target"), field("points.1.price"), field("profitLevel"), field("inputs.accountSize"), field("inputs.risk")}; strings.Join(got, " ") !=
		strings.Join([]string{price(110), price(120), price(105), fmt.Sprint(ticks), "1000", "25"}, " ") {
		t.Fatalf("the fields read %v", got)
	}
	if math.Abs(ticks-10/step) > 0.5 {
		t.Fatalf("the target is %v price steps of %v from the entry", ticks, step)
	}

	// With a price among them, the numbers are as wide as a point's price, and Risk's unit comes after its field.
	for _, key := range []string{"inputs.accountSize", "points.0.price", "profitLevel", "inputs.risk"} {
		if c := ts.rowControl(t, ts.dsRowOf(t, key), 0); c.Dx() != 100 || c.Dy() != 34 {
			t.Errorf("%s's field is %v", key, c.Size())
		}
	}
	if r := ts.dset.shown()[ts.dsRowOf(t, "inputs.risk")]; r.rects[1].Min.X != r.rects[0].Max.X+8 || r.rects[1].Dx() != 100 {
		t.Errorf("Risk's field is at %v and its unit at %v", r.rects[0], r.rects[1])
	}

	// Leaving fields as they are changes nothing.
	ts.clickRow(t, ts.dsRowOf(t, "inputs.accountSize"), 0)
	ts.clickRow(t, ts.dsRowOf(t, "profitLevel"), 0)
	ts.clickRow(t, ts.dsRowOf(t, "target"), 0)
	ts.clickRow(t, ts.dsRowOf(t, "inputs.lotSize"), 0)
	if len(ts.dset.edits) != 0 {
		t.Errorf("clicking through the fields made the edits %+v", ts.dset.edits)
	}

	// Ticks sets the price.
	ts.typeInRow(t, ts.dsRowOf(t, "profitLevel"), 0, "500")
	if got, want := field("target"), price(110+500*step); got != want {
		t.Errorf("after 500 ticks the target's price reads %q, want %q", got, want)
	}
	// A stop above a long's entry is kept a price step under it.
	ts.typeInRow(t, ts.dsRowOf(t, "points.1.price"), 0, "115")
	if got, want := field("points.1.price"), price(110-step); got != want {
		t.Errorf("a stop typed above the entry reads %q, want %q", got, want)
	}
	ts.typeInRow(t, ts.dsRowOf(t, "points.1.price"), 0, "108")
	// The entry takes both with it.
	ts.typeInRow(t, ts.dsRowOf(t, "points.0.price"), 0, "112")
	if got, want := field("target")+" "+field("points.1.price"), price(112+500*step)+" "+price(110); got != want {
		t.Errorf("after the entry moved by 2 the target and stop read %q, want %q", got, want)
	}
	// The chart shows it before anything is written.
	if o, ok := ts.chart.OverrideDrawing(); !ok || drawings.LevelsOf(&o).Entry != 112 || *writes != 0 {
		t.Errorf("the chart shows %v, after %d writes", ok, *writes)
	}
	// Risk in money.
	risk := ts.dsRowOf(t, "inputs.risk")
	ts.typeInRow(t, risk, 0, "50")
	ts.pickIn(t, risk, 1, "Money")

	n := ts.undos.Len()
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	if *writes != 1 || got.Target == nil || math.Abs(*got.Target-(112+500*step)) > 1e-9 || *got.Points[0].Price != 112 ||
		math.Abs(*got.Points[1].Price-110) > 1e-9 || got.RR == nil {
		t.Errorf("%d writes, the position is %s", *writes, oneJSON(t, got))
	}
	if got.Inputs == nil || got.Inputs.Risk == nil || *got.Inputs.Risk != 50 || got.Inputs.RiskUnit == nil || *got.Inputs.RiskUnit != "money" ||
		got.Inputs.AccountSize != nil {
		t.Errorf("the inputs are %s", oneJSON(t, got))
	}
	// Ticks, the stop, the entry, the risk and its unit: five fields, five entries, the last on top.
	if e := ts.undos.Len() - n; e != 5 {
		t.Errorf("%d undo entries", e)
	}
	if l := ts.undoLabel(); l != "change long position risk unit" {
		t.Errorf("the last entry is %q", l)
	}
	ts.undoKey()
	ts.undoKey()
	if l := ts.undoLabel(); l != "change long position entry price" {
		t.Errorf("the third entry is %q", l)
	}
}

// A position's Style tab: Text is a named colour with the font size after it.
func TestAPositionsTextRow(t *testing.T) {
	ts, _ := toolDialog(t, "short")
	ts.pickTab(t, "Style")
	i := ts.dsRowOf(t, "style.textColor")
	if _, ok := ts.w.FindButtonIn("Text color", ts.dset.dialog.Rect()); !ok {
		t.Error("no colour button")
	}
	r := ts.dset.shown()[i]
	if r.rects[0].Min.X == 0 || r.rects[1].Min.X <= r.rects[0].Max.X || r.rects[1].Min.Y != r.rects[0].Min.Y {
		t.Errorf("the colour is at %v and the size at %v: want them after the name, side by side", r.rects[0], r.rects[1])
	}
	ts.pickIn(t, i, 1, "20")
	ts.clickRow(t, i, 0)
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	if got.Style == nil || got.Style.FontSize == nil || *got.Style.FontSize != 20 || got.Style.TextColor == nil || *got.Style.TextColor != "#f23645" {
		t.Errorf("the position is %s", oneJSON(t, got))
	}
}

// A Fib retracement's dialog: the Trend line's check, the levels line's width, and a level's check, value and
// colour. The first change of a level writes all 24.
func TestAFibsDialog(t *testing.T) {
	ts, writes := toolDialog(t, "fib")
	if w := ts.dset.dialog.Rect().Dx(); w != 457 {
		t.Errorf("the dialog is %d wide", w)
	}
	levels := ts.dset.shown()[ts.dsRowOf(t, "style.levels")]
	if len(levels.levels) != 24 || levels.levels[4].value.Text() != "0.618" || !levels.levels[4].check.Value || levels.levels[11].check.Value {
		t.Fatalf("%d levels; the fifth reads %q", len(levels.levels), levels.levels[4].value.Text())
	}
	ts.clickRow(t, ts.dsRowOf(t, "color"), 0) // Trend line's check
	ts.pickIn(t, ts.dsRowOf(t, "style.width"), 0, "3px")
	li := ts.dsRowOf(t, "style.levels")
	ts.clickRow(t, li, 3*1)            // 0.236's check
	ts.typeInRow(t, li, 3*4+1, "0.65") // 0.618's value
	if o, ok := ts.chart.OverrideDrawing(); !ok || len(o.Style().Levels) != 24 || o.Style().Levels[1].Visible || o.Style().Levels[4].Value != 0.65 {
		t.Errorf("the chart shows %v", ok)
	}
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	st := got.Style
	if *writes != 1 || st == nil || st.TrendLine == nil || *st.TrendLine || st.Width == nil || *st.Width != 3 || len(st.Levels) != 24 ||
		*st.Levels[1].Visible || *st.Levels[4].Value != 0.65 || !*st.Levels[0].Visible {
		t.Errorf("%d writes, the Fib is %s", *writes, oneJSON(t, got))
	}
	if l := ts.undoLabel(); l != "change fib retracement levels" {
		t.Errorf("the last entry is %q", l)
	}
}

// A Parallel channel's Price offset is its second line's distance from the first, in price.
func TestAChannelsPriceOffset(t *testing.T) {
	ts, _ := toolDialog(t, "channel")
	ts.pickTab(t, "Coordinates")
	i := ts.dsRowOf(t, "offset")
	dec := ts.chart.Decimals()
	if got, want := ts.dset.shown()[i].num.Text(), fmt.Sprintf("%.*f", dec, 4.0); got != want {
		t.Fatalf("the offset reads %q, want %q", got, want)
	}
	ts.typeInRow(t, i, 0, "-2.5")
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	if len(got.Points) != 3 || math.Abs(*got.Points[2].Price-(106-2.5)) > 1e-9 || *got.Points[0].Price != 106 {
		t.Errorf("the channel is %s", oneJSON(t, got))
	}
	if l := ts.undoLabel(); l != "change parallel channel price offset" {
		t.Errorf("the entry is %q", l)
	}
}

// Background unticked in a Rectangle's dialog: the chart draws no fill at once, and Ok saves it with the
// fill's colour kept.
func TestAnUntickedBackgroundInTheDialog(t *testing.T) {
	ts, _ := toolDialog(t, "rect")
	ts.clickRow(t, ts.dsRowOf(t, "style.fill"), 0)
	if o, ok := ts.chart.OverrideDrawing(); !ok || !o.Style().NoFill {
		t.Errorf("the chart still draws the fill (%v)", ok)
	}
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	d, _ := drawings.Decode(got)
	if !d.Style().NoFill || !strings.Contains(oneJSON(t, got), `"fillVisible":false`) {
		t.Errorf("the Rectangle is %s", oneJSON(t, got))
	}
	if l := ts.undoLabel(); l != "change rectangle background visibility" {
		t.Errorf("the entry is %q", l)
	}
}

// A Text's dialog: one tab, the colour and size on a row without a name, and the text in a field 334 × 166 of
// several lines, where Enter starts a line. Its colour is written as the text's and as the drawing's, which
// the browser's box takes.
func TestATextsDialog(t *testing.T) {
	ts, writes := toolDialog(t, "text")
	if got := ts.dset.tabs.Labels; len(got) != 1 || got[0] != "Text" {
		t.Fatalf("the tabs are %v", got)
	}
	ti := ts.dsRowOf(t, "text")
	box := ts.rowControl(t, ti, 0)
	if box.Dx() != 334 || box.Dy() != 166 {
		t.Errorf("the text's field is %v", box.Size())
	}
	// A press in the field's empty part, far under its one line, takes the keyboard.
	ts.w.Click(float32(box.Min.X+200), float32(box.Max.Y-20))
	ts.w.Frame()
	if !ts.inField() {
		t.Fatal("a press in the text's box gave it no keyboard")
	}
	ts.w.Press("A", key.ModShortcut)
	ts.w.Type("one")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Type("two")
	ts.w.Frame()
	if !ts.dset.dialog.IsOpen(&ts.host) {
		t.Fatal("Enter in the text closed the dialog")
	}
	if o, ok := ts.chart.OverrideDrawing(); !ok || o.Text() != "one\ntwo" {
		t.Errorf("the chart shows %q", o.Text())
	}
	// More lines than the box has room for: the last, with the caret, is in view.
	for range 14 {
		ts.w.Press(key.NameReturn, 0)
		ts.w.Type("x")
	}
	ts.w.Frame()
	if r := ts.dset.shown()[ti]; r.textScroll <= 0 || r.text.CaretY()-r.textScroll > box.Dy() {
		t.Errorf("sixteen lines: scrolled %d, the caret %d under the text's top, the box %d high", r.textScroll, r.text.CaretY(), box.Dy())
	}
	ci := ts.dsRowOf(t, "style.textColor")
	ts.clickRow(t, ci, 0)
	ts.clickButton(t, "#f23645")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	if *writes != 1 || got.Text == nil || !strings.HasPrefix(*got.Text, "one\ntwo\nx") || strings.Count(*got.Text, "\n") != 15 ||
		got.Color == nil || *got.Color != "#f23645" || got.Style == nil || *got.Style.TextColor != "#f23645" {
		t.Errorf("%d writes, the Text is %s", *writes, oneJSON(t, got))
	}
}

// A Note's Text tab names its colour row, and its field is the tall one too.
func TestANotesTextTab(t *testing.T) {
	ts, _ := toolDialog(t, "note")
	ts.pickTab(t, "Text")
	if _, ok := ts.w.FindButtonIn("Text color", ts.dset.dialog.Rect()); !ok {
		t.Error("no colour button")
	}
	if box := ts.rowControl(t, ts.dsRowOf(t, "text"), 0); box.Dx() != 334 || box.Dy() != 166 {
		t.Errorf("the text's field is %v", box.Size())
	}
	ts.pickTab(t, "Style")
	ts.clickRow(t, ts.dsRowOf(t, "style.fill"), 0) // Label background off
	ts.clickButton(t, "Ok")
	if d, _ := drawings.Decode(ts.saved(t, "T")); !d.Style().NoFill {
		t.Error("Label background unticked is still drawn")
	}
}

// A price left as its field shows it isn't written: the field shows two decimals of a price that has more.
func TestAPointLeftAloneKeepsItsPrice(t *testing.T) {
	js := strings.Replace(toolJSON("trend"), `"price":106`, `"price":106.123456`, 1)
	ts, writes := drawShell(t, js)
	ts.chart.Select("T")
	ts.w.Frame()
	ts.w.Frame()
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.pickTab(t, "Coordinates")
	ts.clickRow(t, 0, 0)
	ts.clickRow(t, 0, 1)
	ts.clickRow(t, 1, 0)
	ts.clickButton(t, "Ok")
	if got := ts.saved(t, "T"); *writes != 0 || *got.Points[0].Price != 106.123456 {
		t.Errorf("%d writes, the first point's price is %v", *writes, *got.Points[0].Price)
	}
}

// Price and Ticks are one level: the field edited last wins, whichever it is, in the fields, on the chart and
// in what Ok saves, with one undo entry for the level.
func TestALevelsLastFieldWins(t *testing.T) {
	ts, _ := toolDialog(t, "long")
	sp, _ := ts.chart.DrawingSpace("T")
	dec := ts.chart.Decimals()
	price := func(f float64) string { return fmt.Sprintf("%.*f", dec, f) }
	field := func(key string) string { return ts.dset.shown()[ts.dsRowOf(t, key)].num.Text() }
	ts.typeInRow(t, ts.dsRowOf(t, "target"), 0, "125")
	ts.typeInRow(t, ts.dsRowOf(t, "profitLevel"), 0, "500")
	ts.typeInRow(t, ts.dsRowOf(t, "target"), 0, "130")
	if got := field("target"); got != price(130) {
		t.Errorf("after Price, Ticks, Price the Price field reads %q", got)
	}
	o, _ := ts.chart.OverrideDrawing()
	if ticks, _ := drawings.LevelKeyValue(&o, sp, "profitLevel"); field("profitLevel") != fmt.Sprint(ticks) || drawings.LevelsOf(&o).Target != 130 {
		t.Errorf("the chart shows a target of %v and the Ticks field %q", drawings.LevelsOf(&o).Target, field("profitLevel"))
	}
	// The stop the other way round: Ticks, Price, Ticks.
	ts.typeInRow(t, ts.dsRowOf(t, "stopLevel"), 0, "300")
	ts.typeInRow(t, ts.dsRowOf(t, "points.1.price"), 0, "104")
	ts.typeInRow(t, ts.dsRowOf(t, "stopLevel"), 0, "200")
	step := math.Pow(10, -float64(dec))
	n := ts.undos.Len()
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	if *got.Target != 130 || math.Abs(*got.Points[1].Price-(110-200*step)) > 1e-9 {
		t.Errorf("saved: %s", oneJSON(t, got))
	}
	if e := ts.undos.Len() - n; e != 2 {
		t.Errorf("%d undo entries for two levels", e)
	}
}

// Background unticked is part of the tool's style: the next Rectangle is drawn without its fill too.
func TestAnUntickedBackgroundIsRemembered(t *testing.T) {
	ts, _ := toolDialog(t, "rect")
	ts.clickRow(t, ts.dsRowOf(t, "style.fill"), 0)
	ts.clickButton(t, "Ok")
	ts.w.Press(key.NameEscape, 0)
	ts.armTool("rect")
	ts.w.Click(ts.inChart(0.2, 0.7))
	ts.w.Click(ts.inChart(0.3, 0.5))
	ts.w.Frame()
	list := ts.savedDrawings(btc)
	d, ok := drawings.Decode(list[len(list)-1])
	if !ok || d.Info.ID != "rect" || d.ID() == "T" || !d.Style().NoFill {
		t.Errorf("the next Rectangle is %s", oneJSON(t, list[len(list)-1]))
	}
}

// A Rectangle's Text alignment has TradingView's Inside for its middle (25.4). A choice moves the text on the
// chart at once and is saved as the two words.
func TestARectanglesTextAlignmentRow(t *testing.T) {
	js := strings.Replace(toolJSON("rect"), `"color"`, `"text":"zone","color"`, 1)
	ts, _ := drawShell(t, js)
	ts.chart.Select("T")
	ts.w.Frame()
	ts.w.Frame()
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	ts.pickTab(t, "Text")
	i := ts.dsRowOf(t, "style.textAlign")
	r := ts.dset.shown()[i]
	if got := r.sel.Options; len(got) != 3 || got[1] != "Inside" || r.sel.Value != 1 || r.sel2.Value != 1 {
		t.Fatalf("the vertical choices are %v, picked %d and %d", got, r.sel.Value, r.sel2.Value)
	}
	before, _ := ts.chart.TextRect("T")
	ts.pickIn(t, i, 0, "Top")
	ts.w.Frame()
	after, _ := ts.chart.TextRect("T")
	box, _ := ts.chart.DrawingBox("T")
	if after.Max.Y >= before.Min.Y || after.Min.X != before.Min.X {
		t.Errorf("with Top the text is at %v, it was at %v; the drawing's box is %v", after, before, box)
	}
	ts.pickIn(t, i, 1, "Left")
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "T")
	if got.Style == nil || got.Style.TextAlign == nil || *got.Style.TextAlign != "top left" {
		t.Errorf("saved: %s", oneJSON(t, got))
	}
	if l := ts.undoLabel(); l != "change rectangle text alignment" {
		t.Errorf("the entry is %q", l)
	}
}

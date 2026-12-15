package shell

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/state"
)

// twoTrendTemplates are two templates of Trendline: Red, with a key this build doesn't know in its style, and
// Blue.
const twoTrendTemplates = `{"trend":[` +
	`{"id":"t1","name":"Red","color":"#f23645","style":{"width":4,"dash":"dashed","zz":1},"future":true},` +
	`{"id":"t2","name":"Blue","color":"#2962ff","style":{"width":2}}]}`

// templatedDrawShell is drawSettingsShell with the two templates saved and A's dialog open.
func templatedDrawShell(t *testing.T) (*testShell, *int) {
	t.Helper()
	everyRow(t)
	ts, writes := selectedShell(t)
	patch(t, ts, "drawingTemplates", twoTrendTemplates)
	ts.w.Frame()
	ts.clickToolbar(t, "Settings")
	ts.w.Frame()
	if !ts.dset.dialog.IsOpen(&ts.host) {
		t.Fatal("Settings didn't open the dialog")
	}
	*writes = 0
	return ts, writes
}

func (ts *testShell) trendTemplates(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	ts.store.View(func(st *state.State) {
		list, _ := st.DrawingTemplates.Get("trend")
		for _, tp := range list {
			out = append(out, map[string]any{"id": str0(tp.ID), "name": str0(tp.Name), "color": str0(tp.Color), "style": tp.Style})
		}
	})
	return out
}

func TestTheDialogHasATemplateSelect(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	ts.w.Frame()
	if got := ts.dset.template.Options; !slices.Equal(got, []string{tplApplyDefault, tplSaveAs, "Red", "Blue"}) {
		t.Errorf("the select lists %v", got)
	}
	r, ok := ts.w.FindButtonIn("Template", ts.dset.dialog.Rect())
	if !ok || r.Min.X > ts.dset.dialog.Rect().Min.X+60 || r.Dx() != 100 || r.Dy() != 34 {
		t.Errorf("the select is at %v (found %v), want 100 × 34 at the foot's left", r, ok)
	}
}

func TestSaveADrawingTemplate(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	ts.pickWidth(t, 3) // the dialog's preview is what is saved
	n := countUpdates(t, ts)
	ts.saveDrawingTemplate("A", "Mine")
	if n.Load() != 1 {
		t.Errorf("%d updates", n.Load())
	}
	list := ts.trendTemplates(t)
	if len(list) != 3 || list[2]["name"] != "Mine" || list[2]["color"] != "#2962ff" || list[2]["id"] == "" || list[2]["id"] == "t1" {
		t.Fatalf("the templates are %v", list)
	}
	if st, _ := list[2]["style"].(*state.Style); st == nil || st.Width == nil || *st.Width != 3 {
		t.Errorf("the template's style is %v, want the previewed width 3", list[2]["style"])
	}
	// Under the same name it replaces, in its place and under its id.
	ts.saveDrawingTemplate("A", "Mine")
	if again := ts.trendTemplates(t); len(again) != 3 || again[2]["id"] != list[2]["id"] {
		t.Errorf("saving again: %v", again)
	}
}

func TestSaveAsInTheDialogAsksTheName(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	n := countUpdates(t, ts)
	ts.clickButton(t, "Template")
	r, ok := ts.w.FindButton(tplSaveAs)
	if !ok {
		t.Fatal("the select has no Save as…")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	if !ts.tpl.name.dialog.IsOpen(&ts.host) {
		t.Fatal("Save as… opened no dialog")
	}
	ts.w.Type("Mine")
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	list := ts.trendTemplates(t)
	if len(list) != 3 || list[2]["name"] != "Mine" || n.Load() != 1 {
		t.Errorf("the templates are %v after %d updates", list, n.Load())
	}
	if !ts.dset.dialog.IsOpen(&ts.host) {
		t.Error("the drawing's dialog closed")
	}
}

func TestApplyADrawingTemplatePreviewsThenOk(t *testing.T) {
	ts, writes := templatedDrawShell(t)
	n := ts.undos.Len()
	ts.applyDrawingTemplate("A", "t1")
	ts.w.Frame()
	d, ok := ts.chart.OverrideDrawing()
	if !ok || d.Style().Width != 4 || *d.Raw.Color != "#f23645" {
		t.Fatalf("the chart shows %v width %v", ok, d.Style().Width)
	}
	if *writes != 0 {
		t.Errorf("%d writes before Ok", *writes)
	}
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "A")
	if *writes != 1 || got.Style == nil || *got.Style.Width != 4 || *got.Style.Dash != "dashed" || *got.Color != "#f23645" {
		t.Errorf("%d writes, the drawing %s", *writes, oneJSON(t, got))
	}
	if ts.undos.Len()-n != 1 || ts.undoLabel() != "apply template" {
		t.Errorf("%d undo entries, the top is %q", ts.undos.Len()-n, ts.undoLabel())
	}
	// Its points stay.
	if len(got.Points) != 2 {
		t.Errorf("the points: %v", got.Points)
	}
	ts.undoKey()
	if back := ts.saved(t, "A"); back.Style != nil || *back.Color != "#2962ff" {
		t.Errorf("after ⌘Z: %s", oneJSON(t, back))
	}
}

func TestCancelDropsTheTemplate(t *testing.T) {
	ts, writes := templatedDrawShell(t)
	before := ts.savedJSON(btc)
	ts.applyDrawingTemplate("A", "t1")
	ts.clickButton(t, "Cancel")
	if ts.savedJSON(btc) != before || *writes != 0 || ts.chart.Overriding() {
		t.Errorf("after Cancel: %d writes, preview %v, changed %v", *writes, ts.chart.Overriding(), ts.savedJSON(btc) != before)
	}
}

func TestApplyDefault(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	ts.applyDrawingTemplate("A", "t1")
	ts.clickButton(t, "Ok")
	ts.clickToolbar(t, "Settings")
	ts.applyDrawingDefault("A")
	ts.clickButton(t, "Ok")
	got := ts.saved(t, "A")
	if got.Color != nil || got.Style != nil || len(got.Points) != 2 {
		t.Errorf("after Apply default: %s", oneJSON(t, got))
	}
	if ts.undoLabel() != "apply default" {
		t.Errorf("the top entry is %q", ts.undoLabel())
	}
}

func TestADrawingTemplateNameIsPerTool(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	if !ts.drawingTemplateTaken("trend", "Red") || ts.drawingTemplateTaken("rect", "Red") {
		t.Error("Red is taken by Trendline alone")
	}
	if got := ts.drawingTemplatesOf("rect"); len(got) != 0 {
		t.Errorf("a Rectangle is offered %d templates", len(got))
	}
	ty := "rect"
	ts.saveDrawingTemplateOf(state.Drawing{Type: &ty, Color: new("#9c27b0")}, "Red")
	if got := ts.trendTemplates(t); len(got) != 2 {
		t.Errorf("a Rectangle's template changed Trendline's: %v", got)
	}
	if got := ts.drawingTemplatesOf("rect"); len(got) != 1 || str0(got[0].Name) != "Red" {
		t.Errorf("the Rectangle's templates are %+v", got)
	}
}

func TestATemplatesUnknownStyleKeysAreKept(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	ts.applyDrawingTemplate("A", "t1")
	ts.clickButton(t, "Ok")
	if got := ts.saved(t, "A"); string(got.Style.Extra["zz"]) != "1" {
		t.Errorf("the drawing's style lacks the unknown key: %s", oneJSON(t, got))
	}
	if !strings.Contains(string(ts.store.Raw()), `"zz":1`) || !strings.Contains(string(ts.store.Raw()), `"future":true`) {
		t.Errorf("the template lost keys: %s", ts.store.Raw())
	}
}

func TestATemplateDeletedElsewhereIsntApplied(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	ts.w.Frame()
	if !slices.Equal(ts.dset.templateIDs, []string{"t1", "t2"}) {
		t.Fatalf("the select has %v", ts.dset.templateIDs)
	}
	patch(t, ts, "drawingTemplates", `{"trend":[{"id":"t2","name":"Blue","color":"#2962ff","style":{"width":2}}]}`)
	ts.w.Frame()
	ts.applyDrawingTemplate("A", "t1") // the one that went: nothing
	if ts.chart.Overriding() {
		d, _ := ts.chart.OverrideDrawing()
		if d.Style().Width == 4 {
			t.Error("a deleted template was applied")
		}
	}
	ts.applyDrawingTemplate("A", "t2")
	if d, ok := ts.chart.OverrideDrawing(); !ok || d.Style().Width != 2 {
		t.Errorf("the second template wasn't applied by its id: %v", ok)
	}
}

func TestADrawingTemplateKeepsThePane(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{}, `{"id":"P","type":"trend","pane":"r1","color":"#2962ff","points":[{"time":1,"price":2},{"time":2,"price":3}]}`)
	patch(t, ts, "drawingTemplates", twoTrendTemplates)
	ts.w.Frame()
	ts.saveDrawingTemplate("P", "FromPane")
	for _, tp := range ts.drawingTemplatesOf("trend") {
		if str0(tp.Name) == "FromPane" && (tp.Extra["pane"] != nil || str0(tp.Color) != "#2962ff") {
			t.Errorf("the template saved from a pane's drawing is %+v", tp)
		}
	}
	ts.applyDrawingTemplate("P", "t1")
	var got state.Drawing
	for _, d := range ts.savedDrawings(btc) {
		if str0(d.ID) == "P" {
			got = d
		}
	}
	if str0(got.Pane) != "r1" || str0(got.Color) != "#f23645" {
		t.Errorf("after applying: %s", oneJSON(t, got))
	}
	ts.undoKey()
	for _, d := range ts.savedDrawings(btc) {
		if str0(d.ID) == "P" && (str0(d.Pane) != "r1" || str0(d.Color) != "#2962ff") {
			t.Errorf("after ⌘Z: %s", oneJSON(t, d))
		}
	}
}

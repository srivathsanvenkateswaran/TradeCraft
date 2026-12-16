package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// treeWindow is a window 300 wide with a tree in all of it. A "select" event selects its row, as a caller does.
type treeWindow struct {
	*kittest.Window
	tree   *Tree
	rows   []TreeRow
	events []TreeEvent
}

func treeIcon(ic *icons.Icon) func(layout.Context, color.NRGBA) {
	return func(gtx layout.Context, c color.NRGBA) { ic.Draw(gtx, 18, c) }
}

func newTreeWindow(t *testing.T, rows []TreeRow) *treeWindow {
	tw := &treeWindow{tree: &Tree{}, rows: rows}
	th := NewTheme(theme.Dark, shaper)
	th.Host = &Host{}
	tw.Window = kittest.New(t, image.Pt(300, 400), 1, func(gtx layout.Context) {
		for _, e := range tw.tree.Events() {
			tw.events = append(tw.events, e)
			if e.Kind == TreeSelect {
				for i := range tw.rows {
					tw.rows[i].Selected = tw.rows[i].ID == e.Row
				}
			}
		}
		tw.tree.Layout(gtx, th, tw.rows)
		th.Host.Layout(gtx, th)
	})
	return tw
}

func treeRows() []TreeRow {
	eye := TreeButton{ID: "hide", Icon: treeIcon(icons.Eye), Tip: "Hide"}
	bin := TreeButton{ID: TreeRemove, Icon: treeIcon(icons.Trash), Tip: "Remove"}
	return []TreeRow{
		{ID: "pane0", Text: "Main pane"},
		{ID: "series", Depth: 1, Text: "AAPL, 1D", Bold: true, Buttons: []TreeButton{eye}},
		{ID: "vol", Depth: 1, Text: "Vol", Buttons: []TreeButton{eye, bin}},
		{ID: "line", Depth: 1, Text: "Trend line", Hint: "locked", Buttons: []TreeButton{eye, bin}},
	}
}

// Rows are 38 dp high and as wide as the tree; a row's name starts 36 dp after its icon's left, and each
// level of depth moves both right (measurements 32.3: the icon at 22, the name at 58).
func TestTreeRowsAndIndent(t *testing.T) {
	tw := newTreeWindow(t, treeRows())
	pane, ok := tw.Find("Main pane")
	if !ok {
		t.Fatal("the first row's name isn't drawn")
	}
	series, _ := tw.Find("AAPL, 1D")
	vol, _ := tw.Find("Vol")
	if pane.Min.X != 58 {
		t.Errorf("a row's name starts at %d, want 58", pane.Min.X)
	}
	if series.Min.X != 58+treeIndent || vol.Min.X != series.Min.X {
		t.Errorf("rows of depth 1 have their names at %d and %d, want %d", series.Min.X, vol.Min.X, 58+treeIndent)
	}
	mid := func(r image.Rectangle) int { return (r.Min.Y + r.Max.Y) / 2 }
	if mid(pane) != 19 || mid(series) != 19+38 || mid(vol) != 19+2*38 {
		t.Errorf("the names' middles are at %d, %d and %d, want 38 apart from 19", mid(pane), mid(series), mid(vol))
	}
	if _, ok := tw.Find("locked"); !ok {
		t.Error("a row's hint isn't drawn")
	}
	// A click selects: the event names the row, and the row drawn selected is the caller's.
	tw.Click(150, 38+19)
	tw.Frame()
	if len(tw.events) != 1 || tw.events[0] != (TreeEvent{Row: "series", Kind: TreeSelect}) {
		t.Fatalf("a click on the second row gave %v", tw.events)
	}
	if !tw.rows[1].Selected {
		t.Error("the row isn't selected")
	}
}

// A row's buttons are there only under the pointer, 22 dp large and 30 apart, the last 8 from the right; one
// that is On stays. A click on one is its event and doesn't select the row.
func TestTreeButtonsShowUnderThePointer(t *testing.T) {
	rows := treeRows()
	rows[3].Buttons[0].On = true // the trend line is hidden: its eye stays
	tw := newTreeWindow(t, rows)
	if _, ok := tw.FindButton("Remove"); ok {
		t.Fatal("a row has its buttons without the pointer")
	}
	if r, ok := tw.FindButton("Hide"); !ok || r.Min.Y < 3*38 {
		t.Fatalf("the button that is on isn't drawn in its row: %v %v", r, ok)
	}
	tw.Move(100, 2*38+19)
	tw.Frame()
	bin, ok := tw.FindButtonIn("Remove", image.Rect(0, 2*38, 300, 3*38))
	if !ok {
		t.Fatal("the row under the pointer has no Remove")
	}
	if want := image.Rect(300-8-22, 2*38+8, 300-8, 2*38+30); bin != want {
		t.Errorf("Remove is at %v, want %v", bin, want)
	}
	eye, _ := tw.FindButtonIn("Hide", image.Rect(0, 2*38, 300, 3*38))
	if eye.Min.X != bin.Min.X-30 {
		t.Errorf("Hide is at %v, want 30 left of Remove at %v", eye, bin)
	}
	tw.Click(float32(eye.Min.X+11), float32(eye.Min.Y+11))
	tw.Frame()
	if len(tw.events) != 1 || tw.events[0] != (TreeEvent{Row: "vol", Button: "hide", Kind: TreeButtonClick}) {
		t.Fatalf("a click on Hide gave %v", tw.events)
	}
	// A right click asks for the row's menu.
	tw.events = nil
	tw.RightClick(100, 19)
	tw.Frame()
	if len(tw.events) != 1 || tw.events[0] != (TreeEvent{Row: "pane0", Kind: TreeMenu}) {
		t.Errorf("a right click on the first row gave %v", tw.events)
	}
}

// With the keyboard after a click: the arrows select the row above and below, and Delete is the selected
// row's Remove button, for a row that has one.
func TestTreeKeyboard(t *testing.T) {
	tw := newTreeWindow(t, treeRows())
	tw.Click(150, 38+19)
	tw.Frame()
	if !tw.tree.Focused() {
		t.Fatal("a click on a row doesn't give the tree the keyboard")
	}
	tw.events = nil
	tw.Press(key.NameDownArrow, 0)
	tw.Frame()
	if len(tw.events) != 1 || tw.events[0] != (TreeEvent{Row: "vol", Kind: TreeSelect}) {
		t.Fatalf("the down arrow gave %v", tw.events)
	}
	tw.Press(key.NameDeleteForward, 0)
	tw.Frame()
	if n := len(tw.events); n != 2 || tw.events[1] != (TreeEvent{Row: "vol", Button: TreeRemove, Kind: TreeButtonClick}) {
		t.Fatalf("Delete gave %v", tw.events)
	}
	tw.Press(key.NameUpArrow, 0)
	tw.Press(key.NameUpArrow, 0)
	tw.Press(key.NameUpArrow, 0) // the first row is the end
	tw.Frame()
	if !tw.rows[0].Selected {
		t.Errorf("after three arrows up the selected rows are %+v", tw.rows)
	}
	// The first row has no Remove: Delete does nothing.
	n := len(tw.events)
	tw.Press(key.NameDeleteBackward, 0)
	tw.Frame()
	if len(tw.events) != n {
		t.Errorf("Delete on a row without Remove gave %v", tw.events[n:])
	}
}

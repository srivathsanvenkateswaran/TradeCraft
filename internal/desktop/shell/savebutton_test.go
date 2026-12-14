package shell

import (
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/state"
)

// itemTexts is the labels of the last frame inside the header item id.
func (ts *testShell) itemTexts(id string) (out []string) {
	r := ts.headerItemRect(id)
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(r) {
			out = append(out, x.Text)
		}
	}
	return out
}

// clickItem clicks the middle of the header item id and lays out a frame.
func (ts *testShell) clickItem(t *testing.T, id string) {
	t.Helper()
	r := ts.headerItemRect(id)
	if r.Empty() {
		t.Fatalf("the header has no %q", id)
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
}

// layoutsMenuRows is the labels of the Manage layouts menu's rows, "" for a line and "# name" for a header.
func (ts *testShell) layoutsMenuRows() (out []string) {
	for _, it := range ts.book.button.menu.Items {
		switch {
		case it.Header != "":
			out = append(out, "# "+it.Header)
		default:
			out = append(out, it.Label)
		}
	}
	return out
}

// The Save button is right of Layout setup, 65 × 38 with its word, and the Manage layouts chevron, 24 × 38,
// right of it (31.1). A layout with a name shows its name (P until [A]).
func TestTheSaveButton(t *testing.T) {
	ts, _ := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	grid, save, more := ts.headerItemRect("layout"), ts.headerItemRect("save"), ts.headerItemRect("layouts")
	if save.Min.X != grid.Max.X || save.Dx() != 65 || save.Dy() != 38 || more.Min.X != save.Max.X || more.Dx() != 24 || more.Dy() != 38 {
		t.Errorf("Layout setup %v, Save %v, Manage layouts %v", grid, save, more)
	}
	if got := ts.itemTexts("save"); !slices.Equal(got, []string{"Save"}) {
		t.Errorf("an Unnamed layout's button says %q", got)
	}
	ts, _ = bookShell(t, twoLayouts)
	if got := ts.itemTexts("save"); !slices.Equal(got, []string{"Alpha"}) {
		t.Errorf("Alpha's button says %q", got)
	}
	if ts.headerItemRect("save").Dx() != 65 {
		t.Errorf("Alpha's button is %v", ts.headerItemRect("save"))
	}
}

// While autosave is off and the layout has changes that aren't saved, a second "Save" in blue is under its
// name; with autosave on there is never one.
func TestTheUnsavedMark(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"autosave":false},`+twoLayouts[1:])
	if got := ts.itemTexts("save"); !slices.Equal(got, []string{"Alpha"}) {
		t.Fatalf("before a change the button says %q", got)
	}
	ts.setTf("4h")
	ts.w.Frame()
	if got := ts.itemTexts("save"); !slices.Equal(got, []string{"Alpha", "Save"}) || !ts.unsaved() {
		t.Errorf("with a change the button says %q", got)
	}
	ts.clickItem(t, "save")
	if got := ts.itemTexts("save"); !slices.Equal(got, []string{"Alpha"}) || ts.unsaved() {
		t.Errorf("after Save the button says %q", got)
	}
	ts, _ = bookShell(t, twoLayouts)
	ts.setTf("4h")
	ts.w.Frame()
	if got := ts.itemTexts("save"); !slices.Equal(got, []string{"Alpha"}) || ts.unsaved() {
		t.Errorf("with autosave on the button says %q", got)
	}
}

func TestTheMenuRows(t *testing.T) {
	ts, _ := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	ts.clickItem(t, "layouts")
	if !ts.book.button.menu.IsOpen(&ts.host) {
		t.Fatal("the chevron didn't open the menu")
	}
	want := []string{menuSaveLayout, menuRename, menuCopy, "", menuAutosave, "", menuNewLayout, "", menuOpenLayout}
	if got := ts.layoutsMenuRows(); !slices.Equal(got, want) {
		t.Errorf("the menu has %q, want %q", got, want)
	}
	// Its left is on the chevron's, or as far left as the window's edge needs.
	if r := ts.book.button.menu.Rect(); r.Dx() < layoutsMenuWidth || r.Min.X > ts.headerItemRect("layouts").Min.X || r.Max.X > 1280 || r.Min.Y != 40 {
		t.Errorf("the menu is at %v", r)
	}
	ts.clickItem(t, "layouts")
	if ts.book.button.menu.IsOpen(&ts.host) {
		t.Error("the chevron didn't close the menu")
	}
}

func TestAutosaveSwitchWrites(t *testing.T) {
	ts, n := bookShell(t, twoLayouts)
	ts.clickItem(t, "layouts")
	r, ok := ts.w.FindButtonIn(menuAutosave, ts.book.button.menu.Rect())
	if !ok {
		t.Fatalf("no Autosave row in %q", ts.layoutsMenuRows())
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	var autosave *bool
	ts.store.View(func(st *state.State) { autosave = st.Settings.Autosave })
	if n.Load() != 1 || autosave == nil || *autosave {
		t.Fatalf("after %d updates settings.autosave is %v", n.Load(), autosave)
	}
	if !ts.book.button.menu.IsOpen(&ts.host) || ts.book.button.menu.Items[ts.book.button.autosave].On {
		t.Error("the switch didn't turn off in the open menu")
	}
	// Turned on again, the draft is saved in the same update.
	ts.setTf("4h")
	n.Store(0)
	ts.setAutosave(true)
	if l, _ := ts.layoutOf("A"); n.Load() != 1 || l.Draft != nil || *l.Panes[0].TF != "4h" {
		t.Errorf("after %d updates A is %s", n.Load(), ts.layoutJSON(t, "A"))
	}
}

func TestRecentlyUsedInTheMenu(t *testing.T) {
	ts, _ := bookShell(t, `{"layoutId":"A","layouts":{"A":{"name":"Alpha","opened":9},"B":{"name":"Beta","opened":5},"C":{"opened":7}}}`)
	ts.clickItem(t, "layouts")
	rows := ts.layoutsMenuRows()
	if i := slices.Index(rows, "# "+menuRecent); i < 0 || !slices.Equal(rows[i+1:], []string{"Unnamed", "Beta"}) {
		t.Fatalf("the menu has %q", rows)
	}
	r, _ := ts.w.FindButtonIn("Beta", ts.book.button.menu.Rect())
	ts.w.Click(centre(r))
	ts.w.Frame()
	if ts.layoutID != "B" || ts.openID() != "B" {
		t.Errorf("Beta's row bound the window to %q, layoutId %q", ts.layoutID, ts.openID())
	}
}

func TestCmdSSaves(t *testing.T) {
	ts, n := bookShell(t, `{"settings":{"autosave":false},`+twoLayouts[1:])
	ts.setTf("4h")
	n.Store(0)
	ts.w.Press("S", key.ModCommand)
	ts.w.Frame()
	if l, _ := ts.layoutOf("A"); n.Load() != 1 || l.Draft != nil || *l.Panes[0].TF != "4h" {
		t.Errorf("after ⌘S and %d updates A is %s", n.Load(), ts.layoutJSON(t, "A"))
	}
}

func TestDotOpensLoad(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	ts.w.Press(".", 0)
	ts.w.Frame()
	if !ts.book.load.dialog.IsOpen(&ts.host) {
		t.Error(`"." didn't open the Load layout dialog`)
	}
}

// While a text field has the keyboard, ⌘S and "." are the field's.
func TestTheKeysNotInAField(t *testing.T) {
	ts, n := bookShell(t, `{"settings":{"autosave":false},`+twoLayouts[1:])
	ts.setTf("4h")
	n.Store(0)
	ts.askLayoutName(nameRenameLayout)
	ts.w.Frame()
	ts.w.Press(".", 0)
	ts.w.Press("S", key.ModCommand)
	ts.w.Frame()
	if ts.book.load.dialog.IsOpen(&ts.host) || n.Load() != 0 {
		t.Errorf("in a field the keys opened Load %v and wrote %d times", ts.book.load.dialog.IsOpen(&ts.host), n.Load())
	}
}

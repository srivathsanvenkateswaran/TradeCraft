package shell

import (
	"testing"

	"gioui.org/io/key"
)

func TestTheSaveDialogNamesANewLayout(t *testing.T) {
	ts, n := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	ts.clickItem(t, "save")
	d := &ts.book.name
	if !d.dialog.IsOpen(&ts.host) || d.dialog.Title != "Save layout" || d.field.Text() != "" || n.Load() != 0 {
		t.Fatalf("Save on an Unnamed layout opened %q (%v), wrote %d times", d.dialog.Title, d.dialog.IsOpen(&ts.host), n.Load())
	}
	ts.w.Type("Mine")
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if o := ts.shownLayout(); d.dialog.IsOpen(&ts.host) || o.Name != "Mine" || n.Load() != 1 {
		t.Errorf("after Enter the window shows %q in %d updates", o.Name, n.Load())
	}
	// Save again saves, without asking.
	ts.clickItem(t, "save")
	if d.dialog.IsOpen(&ts.host) {
		t.Error("Save on a named layout asked for a name")
	}
}

func TestAnEmptyNameIsRefused(t *testing.T) {
	ts, n := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	ts.askLayoutName(nameSaveLayout)
	ts.w.Frame()
	ts.w.Type("   ")
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if d := &ts.book.name; !d.dialog.IsOpen(&ts.host) || !d.ok.Disabled || n.Load() != 0 {
		t.Errorf("an empty name: open %v, button off %v, %d updates", d.dialog.IsOpen(&ts.host), d.ok.Disabled, n.Load())
	}
}

func TestTheRenameDialogStartsWithTheName(t *testing.T) {
	ts, n := bookShell(t, twoLayouts)
	ts.clickItem(t, "layouts")
	r, _ := ts.w.FindButtonIn(menuRename, ts.book.button.menu.Rect())
	ts.w.Click(centre(r))
	ts.w.Frame()
	d := &ts.book.name
	if !d.dialog.IsOpen(&ts.host) || d.field.Text() != "Alpha" {
		t.Fatalf("Rename opened %v with %q", d.dialog.IsOpen(&ts.host), d.field.Text())
	}
	ts.w.Type("Gamma") // the name is selected: typing replaces it
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if o := ts.shownLayout(); o.Name != "Gamma" || n.Load() != 1 {
		t.Errorf("renamed to %q in %d updates", o.Name, n.Load())
	}
}

func TestCreateNewLayoutAsksItsName(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	ts.clickItem(t, "layouts")
	r, _ := ts.w.FindButtonIn(menuNewLayout, ts.book.button.menu.Rect())
	ts.w.Click(centre(r))
	ts.w.Frame()
	ts.w.Type("Fresh")
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if o := ts.shownLayout(); o.Name != "Fresh" || ts.layoutID == "A" || len(o.Panes) != 1 {
		t.Errorf("the window shows %+v", o)
	}
}

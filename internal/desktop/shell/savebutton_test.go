package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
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

// The Save button is right of Layout setup, 38 high, and the Manage layouts chevron, 24 × 38, right of it
// (31.1). It shows the layout's name, "Unnamed" too, in a box of at least 54 with 5 and 6 around it (35.1).
func TestTheSaveButton(t *testing.T) {
	ts, _ := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	grid, save, more := ts.headerItemRect("layout"), ts.headerItemRect("save"), ts.headerItemRect("layouts")
	if save.Min.X != grid.Max.X || save.Dy() != 38 || more.Min.X != save.Max.X || more.Dx() != 24 || more.Dy() != 38 {
		t.Errorf("Layout setup %v, Save %v, Manage layouts %v", grid, save, more)
	}
	if got := ts.itemTexts("save"); !slices.Equal(got, []string{"Unnamed"}) {
		t.Errorf("an Unnamed layout's button says %q", got)
	}
	// Its width is the name's own plus 11, without the 12 that TradeCraft's guess added: TradingView's is 73.1.
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	if want := ts.th.Measure(gtx, "Unnamed", kit.Roomy).X + 11; save.Dx() != want {
		t.Errorf("the Unnamed button is %d px wide, want %d", save.Dx(), want)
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
	want := []string{menuSaveLayout, menuAutosave, menuCopy, menuRename, "", menuNewLayout, "# " + menuRecent, "Unnamed", "", menuOpenLayout}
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
	if i := slices.Index(rows, "# "+menuRecent); i < 0 || !slices.Equal(rows[i+1:], []string{"Alpha", "Unnamed", "Beta", "", menuOpenLayout}) {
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

// Neither AppKit nor a Mac's browser sends the release of S while ⌘ is down. ⌘'s own release ends the press, so
// that the next ⌘S saves too: as NameCommand from AppKit, and from a page under the one name that Gio has there.
func TestCmdSSavesAgain(t *testing.T) {
	for _, up := range []key.Name{key.NameCommand, key.NameSuper} {
		ts, n := bookShell(t, `{"settings":{"autosave":false},`+twoLayouts[1:])
		n.Store(0)
		for i, tf := range []string{"4h", "1D"} {
			ts.setTf(tf)
			ts.w.Send(key.Event{Name: "S", Modifiers: key.ModCommand, State: key.Press})
			ts.w.Send(key.Event{Name: "S", Modifiers: key.ModCommand, State: key.Press}) // a repeat
			ts.w.Send(key.Event{Name: up, State: key.Release})
			ts.w.Frame()
			if l, _ := ts.layoutOf("A"); l.Draft != nil || *l.Panes[0].TF != tf {
				t.Errorf("%s: after ⌘S number %d A is %s", up, i+1, ts.layoutJSON(t, "A"))
			}
		}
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

// The Save button's tooltip follows its state: "All changes saved" while nothing is unsaved, else "Save layout"
// with ⌘S (35.1).
func TestTheSaveTooltipFollowsTheState(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"autosave":false},`+twoLayouts[1:])
	if tip := ts.book.button.save.Tip; tip.Name != "All changes saved" || tip.Keys != (kit.Shortcut{}) {
		t.Errorf("saved, the tip is %+v", tip)
	}
	ts.setTf("4h")
	ts.w.Frame()
	ts.w.Frame()
	if tip := ts.book.button.save.Tip; tip.Name != "Save layout" || tip.Keys != ts.keysOf(saveKeys) {
		t.Errorf("unsaved, the tip is %+v", tip)
	}
	ts.clickItem(t, "save")
	if tip := ts.book.button.save.Tip; tip.Name != "All changes saved" {
		t.Errorf("after Save the tip is %+v", tip)
	}
}

// Save layout is dimmed while all changes are saved and live while there are some (35.2).
func TestSaveLayoutIsDimmedWhileSaved(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"autosave":false},`+twoLayouts[1:])
	ts.clickItem(t, "layouts")
	if !ts.book.button.menu.Items[0].Disabled {
		t.Error("Save layout is live with nothing to save")
	}
	ts.clickItem(t, "layouts")
	ts.setTf("4h")
	ts.w.Frame()
	ts.clickItem(t, "layouts")
	if ts.book.button.menu.Items[0].Disabled {
		t.Error("Save layout is dimmed with changes to save")
	}
}

// The menu's Recently used lists the open layout too, selected, with its symbol and interval under its name
// (35.2).
func TestTheOpenLayoutIsASelectedRow(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	ts.clickItem(t, "layouts")
	var picked, rows int
	for _, it := range ts.book.button.menu.Items {
		if it.Detail == "" {
			continue
		}
		rows++
		if it.Picked {
			picked++
			if it.Label != "Alpha" || it.Detail != "ONE, 1h" {
				t.Errorf("the selected row is %q under %q", it.Label, it.Detail)
			}
		}
	}
	if picked != 1 || rows != 2 {
		t.Errorf("%d selected rows of %d", picked, rows)
	}
}

// With more layouts than rows, the open layout is listed all the same, even when it was opened longest ago
// (35.2).
func TestRecentlyUsedAlwaysHasTheOpenLayout(t *testing.T) {
	var js strings.Builder
	js.WriteString(`{"layoutId":"A","layouts":{"A":{"name":"Alpha","opened":1}`)
	for i := range 8 {
		fmt.Fprintf(&js, `,"L%d":{"name":"Other %d","opened":%d}`, i, i, 10+i)
	}
	js.WriteString(`}}`)
	ts, _ := bookShell(t, js.String())
	ts.clickItem(t, "layouts")
	rows := ts.layoutsMenuRows()
	if !slices.Contains(rows, "Alpha") {
		t.Fatalf("the open layout isn't in %q", rows)
	}
	n := 0
	for _, it := range ts.book.button.menu.Items {
		if it.Detail != "" {
			n++
		}
	}
	if n != recentRows {
		t.Errorf("%d rows listed, want %d", n, recentRows)
	}
}

// A layout of many charts gives a row whose second line is cut short, so that the menu isn't as wide as the
// window and the dialog's row keeps its interval and time (35.2, 35.3).
func TestALayoutOfManyChartsHasAShortSecondLine(t *testing.T) {
	syms := []string{"RELIANCE", "HDFCBANK", "TATAMOTORS", "BAJFINANCE", "ASIANPAINT", "ICICIBANK", "ULTRACEMCO", "NIFTY"}
	var panes []string
	for _, s := range syms {
		panes = append(panes, `{"symbol":"X:`+s+`","tf":"1h"}`)
	}
	js := `{"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"8c","panes":[` + strings.Join(panes, ",") + `],"opened":9}}}`
	ts, _ := bookShell(t, js)
	o := ts.shownLayout()
	short, long := layoutDetail(o, false), layoutDetail(o, true)
	if !strings.HasSuffix(short, ", 1h") || !strings.HasSuffix(long, ", 1h") || len(long) > 40 || !strings.Contains(long, "…") {
		t.Errorf("the second lines are %q and %q", short, long)
	}
	if !strings.HasPrefix(short, "RELIANCE, HDFCBANK") {
		t.Errorf("the first symbols stay: %q", short)
	}
	ts.clickItem(t, "layouts")
	if w := ts.book.button.menu.Rect().Dx(); w > 360 {
		t.Errorf("the menu is %d wide", w)
	}
}

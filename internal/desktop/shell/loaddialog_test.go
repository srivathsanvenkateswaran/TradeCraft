package shell

import (
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
)

// threeLayouts has Alpha open, and Beta and Gamma, each saved at another time.
const threeLayouts = `{"layoutId":"A","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"X:ONE","tf":"1h"}],"opened":9,"updated":1767614400000},` +
	`"B":{"name":"Beta","layout":"2h","panes":[{"symbol":"X:ONE"},{"symbol":"Y:TWO"}],"opened":5,"updated":1767700800000},` +
	`"C":{"name":"gamma","layout":"s","panes":[{"symbol":"Z:THREE"}],"opened":7,"updated":1767528000000}}}`

// loadNames is the names of the Load layout dialog's rows.
func (ts *testShell) loadNames() (out []string) {
	for _, r := range ts.book.load.rows {
		out = append(out, r.name)
	}
	return out
}

// openLoad opens the Load layout dialog with ".", and lays out its frame.
func (ts *testShell) openLoad(t *testing.T) {
	t.Helper()
	ts.w.Press(".", 0)
	ts.w.Frame()
	ts.w.Frame()
	if !ts.book.load.dialog.IsOpen(&ts.host) {
		t.Fatal(`"." didn't open the dialog`)
	}
}

func TestTheLoadDialogListsTheLayouts(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"utc":true},`+threeLayouts[1:])
	ts.openLoad(t)
	// Newest saved first.
	if got := ts.loadNames(); !slices.Equal(got, []string{"Beta", "Alpha", "gamma"}) {
		t.Fatalf("the rows are %q", got)
	}
	b := ts.book.load.rows[0]
	if b.charts != "ONE, TWO" || ts.modifiedText(b.updated) != "Jan 6, 2026, 12:00" {
		t.Errorf("Beta's row has %q and %q", b.charts, ts.modifiedText(b.updated))
	}
	for _, s := range []string{"Beta", "ONE, TWO, 1D (Jan 6, 2026, 12:00)", "Alpha", "gamma"} {
		if _, ok := ts.w.Find(s); !ok {
			t.Errorf("the dialog doesn't show %q", s)
		}
	}
	if ts.book.load.list.Selected != 1 {
		t.Errorf("the selected row is %d, want Alpha's", ts.book.load.list.Selected)
	}
}

func TestTheLoadDialogSearches(t *testing.T) {
	ts, _ := bookShell(t, threeLayouts)
	ts.openLoad(t)
	ts.w.Type("GAM")
	ts.w.Frame()
	if got := ts.loadNames(); !slices.Equal(got, []string{"gamma"}) {
		t.Errorf("GAM finds %q", got)
	}
	for range 3 {
		ts.w.Press(key.NameDeleteBackward, 0)
	}
	ts.w.Type("two")
	ts.w.Frame()
	if got := ts.loadNames(); !slices.Equal(got, []string{"Beta"}) {
		t.Errorf("a symbol of a chart finds %q", got)
	}
}

func TestTheLoadDialogSorts(t *testing.T) {
	ts, _ := bookShell(t, threeLayouts)
	ts.openLoad(t)
	ts.sortLoad(loadColName)
	if got := ts.loadNames(); !slices.Equal(got, []string{"Alpha", "Beta", "gamma"}) {
		t.Errorf("by name the rows are %q", got)
	}
	ts.sortLoad(loadColName)
	if got := ts.loadNames(); !slices.Equal(got, []string{"gamma", "Beta", "Alpha"}) {
		t.Errorf("by name, the other way, the rows are %q", got)
	}
	var kept string
	ts.prefs.view(func(p *Prefs) { kept = p.Charts.LoadSort })
	if kept != loadSortNameDesc {
		t.Errorf("the sort kept is %q", kept)
	}
	// The header's sort button opens a menu of the two sorts, and a row of it sorts.
	r, ok := ts.w.FindButton("Sort")
	if !ok {
		t.Fatal("no sort button")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	ts.w.Advance(100 * time.Millisecond)
	r, ok = ts.w.Find("Date changed")
	if !ok {
		t.Fatal("the sort button's menu has no Date changed")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	if got := ts.loadNames(); !slices.Equal(got, []string{"Beta", "Alpha", "gamma"}) {
		t.Errorf("by the time saved the rows are %q", got)
	}
}

func TestAClickOpens(t *testing.T) {
	ts, n := bookShell(t, threeLayouts)
	ts.openLoad(t)
	r, _ := ts.w.Find("gamma")
	ts.w.Click(centre(r))
	ts.w.Frame()
	if ts.book.load.dialog.IsOpen(&ts.host) || ts.layoutID != "C" || ts.openID() != "C" || n.Load() != 1 {
		t.Errorf("the click left the window on %q, layoutId %q, in %d updates", ts.layoutID, ts.openID(), n.Load())
	}
}

func TestDeleteFromTheLoadDialog(t *testing.T) {
	ts, n := bookShell(t, threeLayouts)
	ts.openLoad(t)
	r, _ := ts.w.Find("gamma")
	ts.w.Move(centre(r))
	ts.w.Frame()
	del, ok := ts.w.FindButton("Delete gamma")
	if !ok {
		t.Fatal("the hovered row has no delete button")
	}
	ts.w.Click(centre(del))
	ts.w.Frame()
	if !ts.book.load.confirm.IsOpen(&ts.host) || n.Load() != 0 {
		t.Fatalf("the × asked nothing, or wrote %d times", n.Load())
	}
	ts.w.Advance(100 * time.Millisecond)
	ok2, found := ts.w.FindButton("Delete")
	if !found {
		t.Fatal("the question has no Delete")
	}
	ts.w.Click(centre(ok2))
	ts.w.Frame()
	if _, has := ts.layoutOf("C"); has || n.Load() != 1 || ts.layoutID != "A" {
		t.Errorf("after Delete C is there %v, %d updates, bound to %q", has, n.Load(), ts.layoutID)
	}
	if got := ts.loadNames(); !slices.Equal(got, []string{"Beta", "Alpha"}) || !ts.book.load.dialog.IsOpen(&ts.host) {
		t.Errorf("the dialog lists %q", got)
	}
}

func TestEscClosesWithoutOpening(t *testing.T) {
	ts, n := bookShell(t, threeLayouts)
	ts.openLoad(t)
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.book.load.dialog.IsOpen(&ts.host) || ts.layoutID != "A" || n.Load() != 0 {
		t.Errorf("Esc left the dialog open %v, the window on %q, %d updates", ts.book.load.dialog.IsOpen(&ts.host), ts.layoutID, n.Load())
	}
}

// The dialog is TradingView Desktop's Layouts: 480 wide and 540 high, one column "Layout name", rows of 48
// with the symbols, interval and time under the name, and the open layout's row selected (35.3).
func TestTheLayoutsDialogLooksLikeTradingViews(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"utc":true},`+threeLayouts[1:])
	ts.openLoad(t)
	d := &ts.book.load
	if d.dialog.Title != "Layouts" {
		t.Errorf("the title is %q", d.dialog.Title)
	}
	if r := d.dialog.Rect(); r.Dx() != 480 || r.Dy() != 540 {
		t.Errorf("the card is %v", r)
	}
	if _, ok := ts.w.Find("LAYOUT NAME"); !ok {
		t.Error("no column title")
	}
	for _, c := range []string{"Charts", "Modified"} {
		if _, ok := ts.w.Find(c); ok {
			t.Errorf("the dialog still has a %q column", c)
		}
	}
	card := d.dialog.Rect()
	a, _ := findIn(ts.w, card, "Alpha")
	b, _ := findIn(ts.w, card, "Beta")
	if dy := a.Min.Y - b.Min.Y; dy != 48 {
		t.Errorf("rows are %d apart, want 48 (Alpha %v, Beta %v)", dy, a, b)
	}
	if _, ok := ts.w.Find("ONE, 1h (Jan 5, 2026, 12:00)"); !ok {
		t.Error("Alpha's second line is missing")
	}
	// The open layout's row is selected: a click on it closes the dialog and changes nothing.
	if d.list.Selected != 1 || !d.rows[d.list.Selected].open {
		t.Fatalf("selected row %d", d.list.Selected)
	}
	ts.w.Click(centre(a))
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) || ts.layoutID != "A" {
		t.Errorf("a click on the open layout left the dialog open %v on %q", d.dialog.IsOpen(&ts.host), ts.layoutID)
	}
}

// The rows' text is 34 dp inside the fill of the open row, which is 440 wide and level with the search field,
// and the column's title is at the same x (35.3).
func TestTheLayoutsRowsAreInsideTheirFill(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"utc":true},`+threeLayouts[1:])
	ts.openLoad(t)
	d := &ts.book.load
	card := d.dialog.Rect()
	if d.list.Inset != dialogPadding {
		t.Errorf("the fill is %v dp in from the card's sides, want the field's %d", d.list.Inset, dialogPadding)
	}
	a, _ := findIn(ts.w, card, "Alpha")
	title, _ := findIn(ts.w, card, "LAYOUT NAME")
	want := card.Min.X + dialogPadding + 34
	if a.Min.X < want-2 || a.Min.X > want+2 {
		t.Errorf("the name starts at %d, want near %d (34 in from the fill)", a.Min.X, want)
	}
	if dx := title.Min.X - a.Min.X; dx < -2 || dx > 2 {
		t.Errorf("the title is at %d and the name at %d", title.Min.X, a.Min.X)
	}
}

// The row's trash is under the header's sort button, not 54 dp in from the dialog's side.
func TestTheTrashIsUnderTheSortButton(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"utc":true},`+threeLayouts[1:])
	ts.openLoad(t)
	card := ts.book.load.dialog.Rect()
	b, _ := findIn(ts.w, card, "Beta")
	ts.w.Move(float32(b.Min.X+40), float32(b.Min.Y+8))
	ts.w.Frame()
	ts.w.Frame()
	trash, ok := ts.w.FindButton("Delete Beta")
	if !ok {
		t.Fatal("no trash under the pointer")
	}
	sort, ok := ts.w.FindButton("Sort")
	if !ok {
		t.Fatal("no sort button")
	}
	if d := (trash.Min.X+trash.Max.X)/2 - (sort.Min.X+sort.Max.X)/2; d < -1 || d > 1 {
		t.Errorf("the trash %v and the sort button %v aren't in one column", trash, sort)
	}
}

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
	if b.charts != "ONE, TWO" || ts.modifiedText(b.updated) != "6 Jan 2026 12:00" {
		t.Errorf("Beta's row has %q and %q", b.charts, ts.modifiedText(b.updated))
	}
	for _, s := range []string{"Beta", "ONE, TWO", "6 Jan 2026 12:00", "Alpha", "gamma"} {
		if _, ok := ts.w.Find(s); !ok {
			t.Errorf("the dialog doesn't show %q", s)
		}
	}
	if ts.book.load.table.Selected != 1 {
		t.Errorf("the selected row is %d, want Alpha's", ts.book.load.table.Selected)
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
	// A title's click sorts too.
	r, ok := ts.w.Find("Modified")
	if !ok {
		t.Fatal("no Modified title")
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

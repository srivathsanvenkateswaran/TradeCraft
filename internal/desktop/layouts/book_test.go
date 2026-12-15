package layouts

import (
	"slices"
	"testing"

	"tradecraft/internal/state"
)

func ids(os []Open) (out []string) {
	for _, o := range os {
		out = append(out, o.ID)
	}
	return out
}

func TestRecentIsByOpenedNewestFirst(t *testing.T) {
	st := parse(t, `{"layouts":{"A":{"opened":5},"B":{"opened":9,"updated":1},"C":{"updated":99},"D":{"opened":7}}}`)
	if got := ids(Recent(st, 0)); !slices.Equal(got, []string{"B", "D", "A", "C"}) {
		t.Errorf("recent is %v", got)
	}
	if got := ids(Recent(st, 2)); !slices.Equal(got, []string{"B", "D"}) {
		t.Errorf("the two most recent are %v", got)
	}
	if got := Recent(parse(t, `{"panes":[{}]}`), 3); got != nil {
		t.Errorf("a state without layouts has %v", got)
	}
}

func TestCreateOpensACopyThatSharesNothing(t *testing.T) {
	st := parse(t, two)
	from, ok := WorkingCopy(st, "B")
	if !ok {
		t.Fatal("no working copy of B")
	}
	id := Create(st, from, "c", at)
	if id == "A" || id == "B" || *st.LayoutID != id {
		t.Fatalf("created %q, layoutId %q", id, *st.LayoutID)
	}
	c, _ := st.Layouts.Get(id)
	if *c.Name != "c" || *c.Grid != "2h" || len(c.Panes) != 2 || *c.Active != 1 || *c.Replay.At != 7 || *c.Opened != float64(at.UnixMilli()) {
		t.Errorf("the copy is %+v", c)
	}
	c.Panes[0].Symbol = ptr("changed")
	if b := OpenOf(st, "B"); *b.Panes[0].Symbol != "B1" {
		t.Errorf("the copy shares its panes with B: %v", symbols(b.Panes))
	}
	if id := Create(st, state.Layout{}, "", at); OpenOf(st, id).Named {
		t.Error("a layout created without a name has one")
	}
}

func TestWorkingCopyIsTheDraft(t *testing.T) {
	st := parse(t, two)
	st.Settings = &state.Settings{Autosave: ptr(false)}
	Edit(st, "A", at, func(l *state.Layout) { l.Panes[0].Symbol = ptr("A-draft") })
	w, _ := WorkingCopy(st, "A")
	if *w.Panes[0].Symbol != "A-draft" || w.Name != nil || w.Draft != nil {
		t.Errorf("the working copy is %+v", w)
	}
}

func TestDeleteOpensTheMostRecentOther(t *testing.T) {
	st := parse(t, two)
	SetOpen(st, "A", at)
	Delete(st, "A", at)
	if _, ok := st.Layouts.Get("A"); ok || *st.LayoutID != "B" {
		t.Errorf("after deleting the open A, layoutId is %q", *st.LayoutID)
	}
	// Deleting another than the open one leaves layoutId.
	st = parse(t, two)
	Delete(st, "B", at)
	if *st.LayoutID != "A" || st.Layouts.Len() != 1 {
		t.Errorf("after deleting B, layoutId is %q", *st.LayoutID)
	}
	// The last one leaves an Unnamed one with its charts.
	Delete(st, "A", at)
	if o := OpenOf(st, ""); st.Layouts.Len() != 1 || o.ID == "A" || o.Named || len(o.Panes) != 1 {
		t.Errorf("after deleting the last one the state is %s", text(t, st))
	}
}

func TestRenameNamesIt(t *testing.T) {
	st := parse(t, two)
	Rename(st, "B", "new", at)
	if o := OpenOf(st, "B"); o.Name != "new" || !o.Named {
		t.Errorf("renamed, B is %+v", o)
	}
}

func TestNormalizeStartsNoDraft(t *testing.T) {
	st := parse(t, two)
	st.Settings = &state.Settings{Autosave: ptr(false)}
	fix := func(l *state.Layout) {
		if *l.Panes[0].Symbol == "B1" {
			l.Panes[0].Symbol = ptr("X:B1")
		}
	}
	if !Normalize(st, "B", fix) {
		t.Fatal("nothing was normalized")
	}
	b, _ := st.Layouts.Get("B")
	if b.Draft != nil || b.Updated != nil || *b.Panes[0].Symbol != "X:B1" {
		t.Errorf("B is %+v", b)
	}
	// A draft gets it too, and stays a draft.
	st = parse(t, two)
	st.Settings = &state.Settings{Autosave: ptr(false)}
	Edit(st, "B", at, func(l *state.Layout) { l.Panes[1].Symbol = ptr("B9") })
	Normalize(st, "B", fix)
	b, _ = st.Layouts.Get("B")
	if b.Draft == nil || *b.Draft.Panes[0].Symbol != "X:B1" || *b.Panes[0].Symbol != "X:B1" || *b.Draft.Panes[1].Symbol != "B9" {
		t.Errorf("B is %s", text(t, st))
	}
	if Normalize(st, "B", fix) || Normalize(st, "none", fix) {
		t.Error("a second normalization, or one of no layout, changed something")
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{"AbCd1234": true, "a": true, "": false, "a-b": false, "é": false,
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": true, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": false, "../x": false} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) is %v", id, !want)
		}
	}
	if id := NewID(nil); !ValidID(id) {
		t.Errorf("NewID's %q isn't valid", id)
	}
}

// Deleting the last layout leaves an Unnamed one with everything its charts had, what they had no top-level key
// for too: drawings, splits and the interval's sync.
func TestDeletingTheLastLayoutKeepsItsCharts(t *testing.T) {
	for _, draft := range []bool{false, true} {
		st := parse(t, `{"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"2h","panes":[{"symbol":"A1","drawings":[{"id":"c1"}]},{"symbol":"A2"}],"active":1,`+
			`"sync":{"interval":true},"splits":[0.3],"drawings":{"A1":[{"id":"l1"}]},"updated":1,"opened":1}}}`)
		if draft {
			st.Settings = &state.Settings{Autosave: ptr(false)}
			Edit(st, "A", at, func(l *state.Layout) { l.Splits = []float64{0.4} })
		}
		want, _ := WorkingCopy(st, "A")
		Delete(st, "A", at)
		if st.LayoutID == nil || *st.LayoutID == "A" || st.Layouts.Len() != 1 {
			t.Fatalf("the state is %s", text(t, st))
		}
		o := OpenOf(st, "")
		got, _ := WorkingCopy(st, o.ID)
		if o.Named || o.Unsaved || !state.SameLayout(got, want) {
			t.Errorf("draft %v: the layout left is %s", draft, text(t, st))
		}
	}
}

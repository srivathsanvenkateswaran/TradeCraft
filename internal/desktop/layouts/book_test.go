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
	// The last one leaves the state without layouts, with its charts.
	Delete(st, "A", at)
	if st.HasLayouts() || st.LayoutID != nil || len(st.Panes) != 1 {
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

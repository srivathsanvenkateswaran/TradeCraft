package drawings

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

func TestPushUndoRedo(t *testing.T) {
	var s Stack[string]
	s.Push("a")
	s.Push("b")
	for _, want := range []string{"b", "a"} {
		if e, ok := s.Undo(); !ok || e != want {
			t.Errorf("Undo = %q, %v; want %q", e, ok, want)
		}
	}
	if e, ok := s.Undo(); ok {
		t.Errorf("a third Undo = %q", e)
	}
	for _, want := range []string{"a", "b"} {
		if e, ok := s.Redo(); !ok || e != want {
			t.Errorf("Redo = %q, %v; want %q", e, ok, want)
		}
	}
	if e, ok := s.Redo(); ok {
		t.Errorf("a third Redo = %q", e)
	}
}

func TestPushDropsRedo(t *testing.T) {
	var s Stack[int]
	s.Push(1)
	s.Push(2)
	s.Undo()
	s.Push(3)
	if e, ok := s.Redo(); ok {
		t.Errorf("Redo after a push = %d", e)
	}
	if e, _ := s.Undo(); e != 3 {
		t.Errorf("Undo = %d, want 3", e)
	}
	if e, _ := s.Undo(); e != 1 {
		t.Errorf("Undo = %d, want 1", e)
	}
}

// An entry none of whose changes can be applied any more is dropped, and the next one is tried (PR 2, D17).
func TestDropTheEntryUndoGave(t *testing.T) {
	var s Stack[string]
	s.Push("a")
	s.Push("b")
	s.Push("c")
	s.Undo() // c
	s.Drop()
	if e, ok := s.CanRedo(); ok {
		t.Errorf("CanRedo after dropping c = %q", e)
	}
	if e, ok := s.Undo(); !ok || e != "b" {
		t.Errorf("Undo after the drop = %q, %v; want b", e, ok)
	}
	s.Undo() // a
	s.Redo() // a again
	s.Drop()
	if e, ok := s.CanUndo(); ok {
		t.Errorf("CanUndo after dropping a = %q", e)
	}
	if e, ok := s.CanRedo(); !ok || e != "b" {
		t.Errorf("CanRedo after the drop = %q, %v; want b", e, ok)
	}
	// Once only, and not after a Push.
	s.Drop()
	if e, ok := s.CanRedo(); !ok || e != "b" {
		t.Errorf("a second Drop dropped b: CanRedo = %q, %v", e, ok)
	}
	s.Push("d")
	s.Drop()
	for _, want := range []string{"d", ""} {
		if e, _ := s.Undo(); e != want {
			t.Errorf("Undo = %q, want %q", e, want)
		}
	}
}

// The zero value keeps every entry: TradingView's stack held 221, and 121 ⌘Z took back all 120 moves of one
// Trendline and the unlock before them (measurements 30.6).
func TestNoLimit(t *testing.T) {
	var s Stack[int]
	for i := range 300 {
		s.Push(i)
	}
	n := 0
	for {
		if _, ok := s.Undo(); !ok {
			break
		}
		n++
	}
	if n != 300 {
		t.Errorf("%d undos, want 300", n)
	}
}

func TestALimitStillCaps(t *testing.T) {
	small := Stack[int]{Limit: 5}
	for i := range 9 {
		small.Push(i)
	}
	for want := 8; want >= 4; want-- {
		if e, ok := small.Undo(); !ok || e != want {
			t.Errorf("Limit 5: %d, %v, want %d", e, ok, want)
		}
	}
	if _, ok := small.Undo(); ok {
		t.Error("Limit 5 keeps more than five")
	}
}

func TestCanUndoPeeks(t *testing.T) {
	var s Stack[string]
	if _, ok := s.CanUndo(); ok {
		t.Error("CanUndo on an empty stack")
	}
	s.Push("a")
	s.Push("b")
	for range 2 {
		if e, ok := s.CanUndo(); !ok || e != "b" {
			t.Errorf("CanUndo = %q, %v", e, ok)
		}
	}
	if _, ok := s.CanRedo(); ok {
		t.Error("CanRedo with nothing undone")
	}
	s.Undo()
	if e, ok := s.CanRedo(); !ok || e != "b" {
		t.Errorf("CanRedo = %q, %v", e, ok)
	}
	if e, ok := s.CanUndo(); !ok || e != "a" {
		t.Errorf("CanUndo after an undo = %q, %v", e, ok)
	}
	s.Clear()
	_, u := s.CanUndo()
	_, r := s.CanRedo()
	if u || r {
		t.Error("Clear left entries")
	}
}

// list is a symbol's drawings from their JSON objects.
func list(t *testing.T, ds ...string) []state.Drawing {
	t.Helper()
	return parse(t, "["+strings.Join(ds, ",")+"]")
}

func line(id string, price int) string {
	return fmt.Sprintf(`{"id": %q, "type": "trend", "points": [{"time": 1, "price": %d}, {"time": 2, "price": 3}]}`, id, price)
}

func TestDiff(t *testing.T) {
	before := list(t, line("a", 1), line("b", 1), line("m", 1), line("c", 1), line("r", 1), line("d", 1), line("e", 1))
	after := list(t, line("a", 1), line("b", 1), line("m", 2), line("c", 1), line("d", 1), line("e", 1), line("n", 1))
	cs := Diff(before, after)
	if len(cs) != 3 {
		t.Fatalf("%d changes: %+v", len(cs), cs)
	}
	byID := map[string]Change{}
	for _, c := range cs {
		byID[c.ID] = c
	}
	if c := byID["m"]; c.Before == nil || c.After == nil || *c.Before.Points[0].Price != 1 || *c.After.Points[0].Price != 2 || c.Index != 2 {
		t.Errorf("the moved one: %+v", c)
	}
	if c := byID["r"]; c.Before == nil || c.After != nil || c.Index != 4 {
		t.Errorf("the removed one: %+v", c)
	}
	if c := byID["n"]; c.Before != nil || c.After == nil || *c.After.ID != "n" || c.Index != 6 {
		t.Errorf("the added one: %+v", c)
	}
	// The changes share nothing with the lists.
	*after[2].Points[0].Price = 99
	if *byID["m"].After.Points[0].Price != 2 {
		t.Error("a change shares its drawing with the list")
	}
}

func TestDiffOfNothing(t *testing.T) {
	ds := list(t, line("a", 1), line("b", 2))
	if cs := Diff(ds, list(t, line("a", 1), line("b", 2))); len(cs) != 0 {
		t.Errorf("changes: %+v", cs)
	}
	if cs := Diff(nil, nil); len(cs) != 0 {
		t.Errorf("changes of nothing: %+v", cs)
	}
}

// A list that can't be written, which a decoded state never gives: every drawing counts as changed.
func TestDiffOfWhatCantBeWritten(t *testing.T) {
	bad := func(price int) []state.Drawing {
		ds := list(t, line("a", price), line("b", 1))
		ds[0].Extra = map[string]json.RawMessage{"odd": json.RawMessage("{")}
		return ds
	}
	cs := Diff(bad(1), bad(2))
	if len(cs) != 2 || cs[0].Before == nil || cs[0].After == nil || cs[1].Before == nil || cs[1].After == nil {
		t.Errorf("changes: %+v", cs)
	}
}

// Two drawings with one id, as a hand-edited file can have: the second is matched by what it is.
func TestDiffOfTwoDrawingsWithOneId(t *testing.T) {
	before := list(t, line("a", 1), line("a", 2))
	after := list(t, line("a", 1))
	cs := Diff(before, after)
	if len(cs) != 1 || cs[0].Before == nil || cs[0].After != nil || cs[0].Index != 1 || *cs[0].Before.Points[0].Price != 2 {
		t.Fatalf("changes: %+v", cs)
	}
	back, done := Apply(after, cs, true)
	if done != 1 {
		t.Errorf("back: %d applied", done)
	}
	same(t, back, before)
	forth, done := Apply(before, cs, false)
	if done != 1 {
		t.Errorf("forth: %d applied", done)
	}
	same(t, forth, after)
	// An edit of the second.
	after = list(t, line("a", 1), line("a", 5))
	cs = Diff(before, after)
	if len(cs) != 1 || cs[0].Index != 1 || *cs[0].After.Points[0].Price != 5 {
		t.Fatalf("changes of an edit: %+v", cs)
	}
	back, _ = Apply(after, cs, true)
	same(t, back, before)
}

// same fails unless the two lists are written the same.
func same(t *testing.T, got, want []state.Drawing) {
	t.Helper()
	sameJSON(t, written(t, got...), written(t, want...))
}

func TestApplyBackAndForth(t *testing.T) {
	before := list(t, line("a", 1), line("m", 1), line("r", 1), line("r2", 1), line("b", 1))
	after := list(t, line("n", 1), line("a", 1), line("m", 2), line("b", 1), line("n2", 1))
	cs := Diff(before, after)
	back, done := Apply(after, cs, true)
	if done != len(cs) {
		t.Errorf("back: %d of %d applied", done, len(cs))
	}
	same(t, back, before)
	forth, done := Apply(back, cs, false)
	if done != len(cs) {
		t.Errorf("forth: %d of %d applied", done, len(cs))
	}
	same(t, forth, after)
	// Apply leaves its list as it was.
	same(t, after, list(t, line("n", 1), line("a", 1), line("m", 2), line("b", 1), line("n2", 1)))
}

func TestApplyPutsARemovedOneBackInPlace(t *testing.T) {
	before := list(t, line("a", 1), line("b", 1), line("c", 1))
	after := list(t, line("a", 1), line("c", 1))
	back, done := Apply(after, Diff(before, after), true)
	if done != 1 {
		t.Errorf("%d applied", done)
	}
	same(t, back, before)
	// Into a list that has changed meanwhile: at its place, or at the end if the list is shorter now.
	back, _ = Apply(list(t, line("x", 1)), Diff(before, after), true)
	same(t, back, list(t, line("x", 1), line("b", 1)))
}

func TestApplySkipsAVanishedDrawing(t *testing.T) {
	cs := Diff(list(t, line("a", 1), line("m", 1)), list(t, line("a", 1), line("m", 2)))
	now := list(t, line("a", 1)) // another window removed m
	got, done := Apply(now, cs, true)
	if done != 0 {
		t.Errorf("%d applied", done)
	}
	same(t, got, now)
	// Nor is a removal of a drawing that is gone done again.
	cs = Diff(list(t, line("a", 1), line("m", 1)), list(t, line("a", 1)))
	if got, done := Apply(now, cs, false); done != 0 || len(got) != 1 {
		t.Errorf("removing what is gone: %d applied, %d left", done, len(got))
	}
}

func TestApplySkipsWhatIsThereAlready(t *testing.T) {
	cs := Diff(list(t, line("a", 1), line("r", 1)), list(t, line("a", 1)))
	now := list(t, line("a", 1), line("r", 5)) // r is back, from elsewhere
	got, done := Apply(now, cs, true)
	if done != 0 {
		t.Errorf("%d applied", done)
	}
	same(t, got, now)
	// Nor is a drawing added twice.
	cs = Diff(list(t, line("a", 1)), list(t, line("a", 1), line("n", 1)))
	if got, done := Apply(list(t, line("a", 1), line("n", 7)), cs, false); done != 0 || len(got) != 2 {
		t.Errorf("adding what is there: %d applied, %d drawings", done, len(got))
	}
}

func TestApplyKeepsUnknownKeys(t *testing.T) {
	ds := fixture(t)
	raw := byID(t, ds, "v2unk0001")
	d, _ := Decode(raw)
	d.SetPoints([]Point{{1, 2}, {3, 4}})
	after := append([]state.Drawing(nil), ds...)
	for i := range after {
		if after[i].ID != nil && *after[i].ID == "v2unk0001" {
			after[i] = d.Raw
		}
	}
	back, done := Apply(after, Diff(ds, after), true)
	if done != 1 {
		t.Errorf("%d applied", done)
	}
	same(t, back, ds)
	if !strings.Contains(string(written(t, back...)), `"x-unknown":{ "snap": "close" }`) {
		t.Error("the point's unknown key didn't come back")
	}
}

// Two drawings without an id that differ at one place are one edit.
func TestDiffOfAnEditWithoutAnId(t *testing.T) {
	noID := func(price int) string {
		return fmt.Sprintf(`{"type": "hline", "points": [{"time": 1, "price": %d}]}`, price)
	}
	before := list(t, noID(1), line("a", 1), noID(2))
	after := list(t, noID(1), line("a", 1), noID(5))
	cs := Diff(before, after)
	if len(cs) != 1 || cs[0].Index != 2 || cs[0].ID != "" {
		t.Fatalf("changes: %+v", cs)
	}
	back, done := Apply(after, cs, true)
	if done != 1 {
		t.Errorf("%d applied", done)
	}
	same(t, back, before)
}

// Several drawings without an id that change at once: each change finds its drawing in the list as it was
// given, not in one that earlier changes have shortened.
func TestSeveralDrawingsWithoutAnId(t *testing.T) {
	noID := func(price int) string {
		return fmt.Sprintf(`{"type": "hline", "points": [{"time": 1, "price": %d}]}`, price)
	}
	for _, c := range []struct {
		name          string
		before, after []state.Drawing
	}{
		{"two removed", list(t, noID(1), noID(2), noID(3)), list(t, noID(1))},
		{"one with an id removed, one without edited", list(t, line("x", 1), noID(2)), list(t, noID(5))},
		{"the first two removed", list(t, noID(1), noID(2), noID(3), line("a", 4)), list(t, noID(3), line("a", 4))},
	} {
		cs := Diff(c.before, c.after)
		forth, done := Apply(c.before, cs, false)
		if done != len(cs) {
			t.Errorf("%s: %d of %d applied forwards", c.name, done, len(cs))
		}
		same(t, forth, c.after)
		back, done := Apply(c.after, cs, true)
		if done != len(cs) {
			t.Errorf("%s: %d of %d applied back", c.name, done, len(cs))
		}
		same(t, back, c.before)
	}
}

// EndRedo drops what could be redone and keeps what can be undone.
func TestEndRedo(t *testing.T) {
	var s Stack[int]
	s.Push(1)
	s.Push(2)
	s.Undo()
	s.EndRedo()
	if _, ok := s.CanRedo(); ok {
		t.Error("2 can still be redone")
	}
	if e, ok := s.CanUndo(); !ok || e != 1 {
		t.Errorf("the entry to undo is %v, %v", e, ok)
	}
	s.Drop() // after EndRedo, as after a Push, Drop does nothing
	if e, _ := s.CanUndo(); e != 1 {
		t.Errorf("Drop after EndRedo removed %v", e)
	}
}

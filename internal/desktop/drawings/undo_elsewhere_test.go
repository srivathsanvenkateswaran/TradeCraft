package drawings

import (
	"fmt"
	"testing"

	"tradecraft/internal/state"
)

// styled is a Trendline x with these points' first price, and more keys as JSON members.
func styled(price int, more string) string {
	return fmt.Sprintf(`{"id": "x", "type": "trend", "points": [{"time": 1, "price": %d}, {"time": 2, "price": 3}]%s}`, price, more)
}

// Undo of a move after the other window gave the drawing another colour and a text: the points go back, and
// the other window's two edits stay. Redo moves it again and keeps them too.
func TestApplyTakesBackOnlyTheKeysTheEntryChanged(t *testing.T) {
	cs := Diff(list(t, styled(1, `, "color": "#f00"`)), list(t, styled(9, `, "color": "#f00"`)))
	theirs := `, "color": "#00f", "text": "theirs", "style": {"width": 3}, "zz": 1`
	back, done := Apply(list(t, styled(9, theirs)), cs, true)
	if done != 1 {
		t.Errorf("back: %d applied", done)
	}
	same(t, back, list(t, styled(1, theirs)))
	forth, done := Apply(back, cs, false)
	if done != 1 {
		t.Errorf("forth: %d applied", done)
	}
	same(t, forth, list(t, styled(9, theirs)))
}

// The other window changed the very key the entry changed: the entry has nothing left to take back, and the
// drawing stays as the other window left it.
func TestApplyLeavesAKeyThatWasChangedSince(t *testing.T) {
	cs := Diff(list(t, styled(1, "")), list(t, styled(9, "")))
	now := list(t, styled(5, `, "text": "theirs"`))
	for _, back := range []bool{true, false} {
		got, done := Apply(now, cs, back)
		if done != 0 {
			t.Errorf("back %v: %d applied", back, done)
		}
		same(t, got, now)
	}
}

// An entry that changed two keys, one of which the other window changed since: the other key goes back, and
// inside the style each key counts on its own.
func TestApplyTakesBackTheKeysThatStillHold(t *testing.T) {
	cs := Diff(list(t, styled(1, `, "color": "#f00", "style": {"width": 1, "dash": "solid"}`)),
		list(t, styled(1, `, "color": "#0f0", "style": {"width": 2, "dash": "dashed"}`)))
	now := list(t, styled(1, `, "color": "#00f", "style": {"width": 2, "dash": "dotted", "x-s": 1}`))
	got, done := Apply(now, cs, true)
	if done != 1 {
		t.Errorf("%d applied", done)
	}
	same(t, got, list(t, styled(1, `, "color": "#00f", "style": {"width": 1, "dash": "dotted", "x-s": 1}`)))
}

// Undo of a create, and redo of a remove, leave a drawing that the other window has edited since.
func TestApplyDoesNotRemoveADrawingThatWasEditedSince(t *testing.T) {
	create := Diff(list(t, line("a", 1)), list(t, line("a", 1), styled(1, "")))
	now := list(t, line("a", 1), styled(1, `, "text": "theirs"`))
	got, done := Apply(now, create, true)
	if done != 0 {
		t.Errorf("undo of the create: %d applied", done)
	}
	same(t, got, now)
	remove := Diff(list(t, line("a", 1), styled(1, "")), list(t, line("a", 1)))
	got, done = Apply(now, remove, false)
	if done != 0 {
		t.Errorf("redo of the remove: %d applied", done)
	}
	same(t, got, now)
	// As the entry left it, it goes.
	if got, done := Apply(list(t, line("a", 1), styled(1, "")), create, true); done != 1 || len(got) != 1 {
		t.Errorf("undo of the create of an untouched drawing: %d applied, %d left", done, len(got))
	}
}

func noID(tool string, price int) string {
	return fmt.Sprintf(`{"type": %q, "points": [{"time": 1, "price": %d}, {"time": 2, "price": 3}]}`, tool, price)
}

// Removing a drawing in front of one without an id says nothing about the one without an id, and undoing
// it touches no drawing that another window has put where that one was.
func TestApplyOfADrawingBesideOnesWithoutAnId(t *testing.T) {
	before := list(t, line("x", 1), noID("hline", 7))
	cs := Diff(before, list(t, noID("hline", 7)))
	if len(cs) != 1 || cs[0].ID != "x" {
		t.Fatalf("changes: %+v", cs)
	}
	for _, c := range []struct{ now, want []state.Drawing }{
		{list(t, noID("rect", 99)), list(t, line("x", 1), noID("rect", 99))},
		{list(t, noID("rect", 99), noID("hline", 7)), list(t, line("x", 1), noID("rect", 99), noID("hline", 7))},
	} {
		got, done := Apply(c.now, cs, true)
		if done != 1 {
			t.Errorf("%d applied", done)
		}
		same(t, got, c.want)
	}
}

// An entry of a drawing without an id, or of a second one with an id, applies to a drawing that is written
// as the entry left it, wherever it is now, and to no other.
func TestApplyFindsADrawingWithoutAnIdByWhatItIs(t *testing.T) {
	before := list(t, noID("hline", 1), noID("hline", 2), line("a", 1), line("a", 2))
	after := list(t, noID("hline", 1), line("a", 1))
	cs := Diff(before, after)
	if len(cs) != 2 {
		t.Fatalf("changes: %+v", cs)
	}
	// Elsewhere another drawing without an id took the place, and the list grew at the front.
	now := list(t, line("n", 1), noID("rect", 99), line("a", 1))
	got, done := Apply(now, cs, true)
	if done != 2 {
		t.Errorf("back: %d applied", done)
	}
	same(t, got, list(t, line("n", 1), noID("hline", 2), noID("rect", 99), line("a", 2), line("a", 1)))
	// Redo removes the two it put back, where they are now, and not the rect at the first one's old place.
	moved := list(t, noID("rect", 99), noID("rect", 98), noID("hline", 2), line("a", 1), line("a", 2))
	got, done = Apply(moved, cs, false)
	if done != 2 {
		t.Errorf("forth: %d applied", done)
	}
	same(t, got, list(t, noID("rect", 99), noID("rect", 98), line("a", 1)))
	// With neither there any more, nothing is removed.
	gone := list(t, noID("rect", 99), noID("hline", 5), line("a", 1), line("a", 7))
	got, done = Apply(gone, cs, false)
	if done != 0 {
		t.Errorf("forth on other drawings: %d applied", done)
	}
	same(t, got, gone)
}

// An edit of a drawing without an id is taken back only from a drawing that is written as the edit left it.
func TestApplyOfAnEditWithoutAnId(t *testing.T) {
	cs := Diff(list(t, noID("hline", 1)), list(t, noID("hline", 5)))
	if len(cs) != 1 || cs[0].Before == nil || cs[0].After == nil {
		t.Fatalf("changes: %+v", cs)
	}
	now := list(t, noID("rect", 5))
	got, done := Apply(now, cs, true)
	if done != 0 {
		t.Errorf("%d applied", done)
	}
	same(t, got, now)
	got, done = Apply(list(t, line("n", 1), noID("hline", 5)), cs, true)
	if done != 1 {
		t.Errorf("%d applied", done)
	}
	same(t, got, list(t, line("n", 1), noID("hline", 1)))
}

// The browser version writes a key it doesn't know as JSON.stringify has it, 1.5 for the file's 1.50. A
// drawing it saved again is still the drawing the entry left: undo of its create removes it.
func TestApplyRemovesADrawingWrittenAnotherWay(t *testing.T) {
	create := Diff(nil, list(t, styled(1, `, "zz": 1.50, "n": {"k": 1e2}`), noID("hline", 1)))
	now := list(t, styled(1, `, "n": {"k": 100}, "zz": 1.5`), noID("hline", 1))
	got, done := Apply(now, create, true)
	if done != 2 || len(got) != 0 {
		t.Errorf("%d applied, %d left", done, len(got))
	}
}

// Try says how many changes found their drawing and couldn't be applied to it, which a drawing that is gone
// doesn't count among.
func TestTryCountsWhatAnotherWindowBlocks(t *testing.T) {
	move := Diff(list(t, styled(1, ""), line("a", 1)), list(t, styled(9, ""), line("a", 2)))
	for _, c := range []struct {
		name          string
		now           []state.Drawing
		cs            []Change
		back          bool
		done, blocked int
	}{
		{"moved again elsewhere", list(t, styled(5, ""), line("a", 2)), move, true, 1, 1},
		{"gone", list(t, line("a", 2)), move, true, 1, 0},
		{"both gone", nil, move, true, 0, 0},
		{"a create whose drawing was edited", list(t, styled(1, `, "text": "theirs"`)), Diff(nil, list(t, styled(1, ""))), true, 0, 1},
		{"a removal whose drawing is back", list(t, styled(4, "")), Diff(list(t, styled(1, "")), nil), true, 0, 1},
		{"one without an id that is gone", list(t, noID("rect", 5)), Diff(list(t, noID("hline", 1)), nil), false, 0, 0},
	} {
		if _, done, blocked := Try(c.now, c.cs, c.back); done != c.done || blocked != c.blocked {
			t.Errorf("%s: %d applied and %d blocked, want %d and %d", c.name, done, blocked, c.done, c.blocked)
		}
	}
}

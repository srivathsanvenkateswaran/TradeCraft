package drawings

import (
	"slices"
	"testing"
)

// Remove drops the entries it is asked to, wherever they are, and keeps what can be undone and redone of
// the others.
func TestStackRemove(t *testing.T) {
	var s Stack[int]
	for i := 1; i <= 6; i++ {
		s.Push(i)
	}
	s.Undo() // 6 can be redone
	s.Undo() // 5 too
	s.Remove(func(e int) bool { return e%2 == 0 })
	if got := s.entries; !slices.Equal(got, []int{1, 3, 5}) {
		t.Fatalf("the entries are %v", got)
	}
	if e, ok := s.CanUndo(); !ok || e != 3 {
		t.Errorf("undo gives %v, %v; want 3", e, ok)
	}
	if e, ok := s.CanRedo(); !ok || e != 5 {
		t.Errorf("redo gives %v, %v; want 5", e, ok)
	}
	s.Remove(func(int) bool { return true })
	if _, ok := s.CanUndo(); ok {
		t.Error("something to undo in an empty stack")
	}
	s.Drop() // nothing was given since: does nothing
	s.Push(7)
	if e, _ := s.CanUndo(); e != 7 || len(s.entries) != 1 {
		t.Errorf("after a push: %v", s.entries)
	}
}

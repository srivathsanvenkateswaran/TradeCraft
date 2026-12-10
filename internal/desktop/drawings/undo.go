package drawings

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/state"
)

// Stack is an undo stack of T. The zero value is ready and keeps every entry, as TradingView's (measurements
// 30.6: it held 221); a Limit above 0 keeps that many. It is per window and isn't saved (design, "Undo in
// TradeCraft").
type Stack[T any] struct {
	Limit   int
	entries []T
	done    int  // entries[:done] can be undone, entries[done:] redone
	last    int  // the place of the entry the last Undo or Redo gave, while gave
	gave    bool // false after a Push, a Clear or a Drop
}

// limit is how many entries the stack keeps, 0 for every one.
func (s *Stack[T]) limit() int { return max(s.Limit, 0) }

// Push adds an entry and drops what could be redone. Past the limit the oldest entry goes.
func (s *Stack[T]) Push(e T) {
	clear(s.entries[s.done:]) // let go of what the dropped entries hold
	s.entries = append(s.entries[:s.done], e)
	if over := len(s.entries) - s.limit(); s.limit() > 0 && over > 0 {
		clear(s.entries[:over])
		s.entries = s.entries[over:]
	}
	s.done, s.gave = len(s.entries), false
}

// Len is how many entries can be undone.
func (s *Stack[T]) Len() int { return s.done }

// EndRedo drops what could be redone, as Push does, without adding an entry: an edit that isn't written yet,
// such as a new Text whose box is open, which TradingView's stack has as its own entry.
func (s *Stack[T]) EndRedo() {
	clear(s.entries[s.done:])
	s.entries = s.entries[:s.done]
	s.gave = false
}

// Undo is the entry to take back, which can then be redone.
func (s *Stack[T]) Undo() (e T, ok bool) {
	if s.done == 0 {
		return e, false
	}
	s.done--
	s.last, s.gave = s.done, true
	return s.entries[s.done], true
}

// Redo is the entry to do again.
func (s *Stack[T]) Redo() (e T, ok bool) {
	if s.done == len(s.entries) {
		return e, false
	}
	s.done++
	s.last, s.gave = s.done-1, true
	return s.entries[s.done-1], true
}

// CanUndo is the entry Undo would give, for the button's tooltip, without taking it.
func (s *Stack[T]) CanUndo() (e T, ok bool) {
	if s.done == 0 {
		return e, false
	}
	return s.entries[s.done-1], true
}

// CanRedo is the entry Redo would give, without taking it.
func (s *Stack[T]) CanRedo() (e T, ok bool) {
	if s.done == len(s.entries) {
		return e, false
	}
	return s.entries[s.done], true
}

// Drop removes the entry the last Undo or Redo gave, for one none of whose changes could be applied: it is
// neither undone nor redone again. It does nothing after a Push, a Clear or a Drop.
func (s *Stack[T]) Drop() {
	if !s.gave {
		return
	}
	s.entries = slices.Delete(s.entries, s.last, s.last+1) // zeroes the end it leaves
	if s.last < s.done {
		s.done--
	}
	s.gave = false
}

// Remove drops every entry for which drop is true, wherever it is, and keeps the others in their order with
// what can be undone and redone of them: the zoom steps that another symbol's bars make meaningless.
func (s *Stack[T]) Remove(drop func(T) bool) {
	kept, done := s.entries[:0], 0
	for i, e := range s.entries {
		if drop(e) {
			continue
		}
		if i < s.done {
			done++
		}
		kept = append(kept, e)
	}
	clear(s.entries[len(kept):])
	s.entries, s.done, s.gave = kept, done, false
}

// Clear empties the stack.
func (s *Stack[T]) Clear() {
	clear(s.entries)
	s.entries, s.done, s.gave = s.entries[:0], 0, false
}

// Change is one drawing before and after an edit. Before is nil for a new one, After for a removed one.
type Change struct {
	ID            string // "" for a drawing matched by its place: one without an id, or a second with an id
	Before, After *state.Drawing
	Index         int // where it was in the symbol's list, for putting a removed one back; where it is for the others
}

// Diff is what turns before into after: a change for each drawing added, removed or written differently,
// matched by id. A drawing without an id, or with the id of one before it in its list, counts by its place.
// The changes share nothing with the lists.
func Diff(before, after []state.Drawing) []Change {
	old, okOld := writtenEach(before)
	now, okNow := writtenEach(after)
	changed := func(j, i int) bool { return !okOld || !okNow || !bytes.Equal(old[j], now[i]) }
	oldKeys, nowKeys := keys(before), keys(after)
	at := make(map[string]int, len(before))
	for i, k := range oldKeys {
		at[k] = i
	}
	var cs []Change
	seen := make(map[string]bool, len(after))
	for i, k := range nowKeys {
		seen[k] = true
		j, ok := at[k]
		switch {
		case !ok:
			cs = append(cs, Change{ID: idOfKey(k), After: copyOf(after[i]), Index: i})
		case changed(j, i):
			cs = append(cs, Change{ID: idOfKey(k), Before: copyOf(before[j]), After: copyOf(after[i]), Index: i})
		}
	}
	for i, k := range oldKeys {
		if !seen[k] {
			cs = append(cs, Change{ID: idOfKey(k), Before: copyOf(before[i]), Index: i})
		}
	}
	return cs
}

// Apply does the changes to a copy of list, or takes them back. A change whose drawing isn't in the state it
// expects is left out: an edit or removal of a drawing that is gone, or the adding of one whose id is there
// already. done is how many were applied. Each edit and removal finds its drawing in list as given, so that
// one change doesn't move the drawing another looks for; two changes of one drawing apply once. Edits are
// made in place and removals from the end, then what is added goes in at its Index, or at the end of a list
// that has become shorter, so that a list as the changes expect comes out as it was.
func Apply(list []state.Drawing, cs []Change, back bool) (out []state.Drawing, done int) {
	out = slices.Clone(list)
	from := func(c Change) *state.Drawing { // what the change expects to find
		if back {
			return c.After
		}
		return c.Before
	}
	to := func(c Change) *state.Drawing { // what it leaves
		if back {
			return c.Before
		}
		return c.After
	}
	taken := make(map[int]bool)
	var removed []int
	var adds []Change
	for _, c := range cs {
		switch {
		case from(c) == nil && to(c) != nil:
			adds = append(adds, c)
		case from(c) != nil:
			i := find(list, c)
			if i < 0 || taken[i] {
				continue
			}
			taken[i] = true
			done++
			if to(c) == nil {
				removed = append(removed, i)
			} else {
				out[i] = *copyOf(*to(c))
			}
		}
	}
	slices.Sort(removed)
	for _, i := range slices.Backward(removed) {
		out = slices.Delete(out, i, i+1)
	}
	slices.SortStableFunc(adds, func(a, b Change) int { return a.Index - b.Index })
	for _, c := range adds {
		if c.ID != "" && find(out, c) >= 0 {
			continue
		}
		out = slices.Insert(out, min(max(c.Index, 0), len(out)), *copyOf(*to(c)))
		done++
	}
	return out, done
}

// find is the index in list of c's drawing: the one with its id, or for a drawing matched by its place, the
// one at its Index that is matched by place too. It is -1 when there is none.
func find(list []state.Drawing, c Change) int {
	if c.ID == "" {
		if c.Index >= 0 && c.Index < len(list) && byPlace(list, c.Index) {
			return c.Index
		}
		return -1
	}
	return slices.IndexFunc(list, func(d state.Drawing) bool { return idOf(d) == c.ID })
}

func idOf(d state.Drawing) string {
	if d.ID == nil {
		return ""
	}
	return *d.ID
}

// byPlace is whether list[i] is matched by its place: it has no id, or one a drawing before it has.
func byPlace(list []state.Drawing, i int) bool {
	id := idOf(list[i])
	return id == "" || slices.ContainsFunc(list[:i], func(d state.Drawing) bool { return idOf(d) == id })
}

// keys matches the drawings of two lists: each one's id, or its place for one matched by place. No two
// drawings of a list have the same key.
func keys(list []state.Drawing) []string {
	out := make([]string, len(list))
	ids := make(map[string]bool, len(list))
	for i, d := range list {
		if id := idOf(d); id != "" && !ids[id] {
			ids[id] = true
			out[i] = "id:" + id
		} else {
			out[i] = "at:" + strconv.Itoa(i)
		}
	}
	return out
}

// idOfKey is the id a key holds, "" for a place.
func idOfKey(k string) string {
	if id, ok := strings.CutPrefix(k, "id:"); ok {
		return id
	}
	return ""
}

func copyOf(d state.Drawing) *state.Drawing {
	c := cloneRaw(d)
	return &c
}

// writtenEach is each drawing of ds as state.json would have it, and false when a raw value in them isn't
// JSON, which a decoded state never has.
func writtenEach(ds []state.Drawing) ([]json.RawMessage, bool) {
	if len(ds) == 0 {
		return nil, true
	}
	s := &state.State{Drawings: state.NewOrdered[[]state.Drawing]()}
	s.Drawings.Set("", ds)
	_, parts, err := s.Parts()
	var each []json.RawMessage
	if err != nil || json.Unmarshal(parts[""], &each) != nil || len(each) != len(ds) {
		return nil, false
	}
	return each, true
}

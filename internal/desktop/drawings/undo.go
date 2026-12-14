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
	// ID is "" for a drawing that has no id to go by: one without an id, or a second with the id of one
	// before it in its list. Such a change goes by what the drawing is (Apply).
	ID            string
	Before, After *state.Drawing
	Index         int // where it was in the symbol's list, for putting a removed one back; where it is for the others
}

// Diff is what turns before into after: a change for each drawing added, removed or written differently,
// matched by id. A drawing without an id, or with the id of one before it in its list, is matched by what it
// is: the one written the same in the other list, wherever it is there, so that a drawing removed in front
// of it says nothing about it. Two of them that are left over at the same place are one edit. The changes
// share nothing with the lists.
func Diff(before, after []state.Drawing) []Change {
	old, okOld := writtenEach(before)
	now, okNow := writtenEach(after)
	changed := func(j, i int) bool { return !okOld || !okNow || !bytes.Equal(old[j], now[i]) }
	oldKeys, nowKeys := keys(before, old, okOld && okNow), keys(after, now, okOld && okNow)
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
		case ok && changed(j, i):
			cs = append(cs, Change{ID: idOfKey(k), Before: copyOf(before[j]), After: copyOf(after[i]), Index: i})
		case ok:
		case idOfKey(k) == "" && i < len(before) && idOfKey(oldKeys[i]) == "" && !slices.Contains(nowKeys, oldKeys[i]):
			// Written differently at the same place, and neither has an id: the one is the other, edited.
			seen[oldKeys[i]] = true
			cs = append(cs, Change{Before: copyOf(before[i]), After: copyOf(after[i]), Index: i})
		default:
			cs = append(cs, Change{ID: idOfKey(k), After: copyOf(after[i]), Index: i})
		}
	}
	for i, k := range oldKeys {
		if !seen[k] {
			cs = append(cs, Change{ID: idOfKey(k), Before: copyOf(before[i]), Index: i})
		}
	}
	return cs
}

// Apply does the changes to a copy of list, or takes them back, and leaves alone whatever was changed
// elsewhere since they were made. done is how many were applied; a change that isn't applied leaves its
// drawing as it is.
//
//   - An edit sets only the keys it changed, and only those that still have the value it left: a colour set
//     in another window since stays, under a move that is taken back, and so does a move made there (see
//     state.ChangeDrawing). An edit none of whose keys still hold isn't applied.
//   - A removal, which is also a create taken back, removes the drawing only while it is written as the
//     change left it. One that was edited elsewhere stays.
//   - An adding is left out when its id is there already.
//   - A change of a drawing without an id of its own is for the drawing in list that is written as the change
//     left it, the one at its Index first: its place alone says nothing once the list was changed elsewhere,
//     and another drawing may be there now.
//
// Each edit and removal finds its drawing in list as given, so that one change doesn't move the drawing
// another looks for; two changes of one drawing apply once. Edits are made in place and removals from the
// end, then what is added goes in at its Index, or at the end of a list that has become shorter, so that a
// list as the changes expect comes out as it was.
func Apply(list []state.Drawing, cs []Change, back bool) (out []state.Drawing, done int) {
	out, done, _ = Try(list, cs, back)
	return out, done
}

// Try is Apply, and says how many changes were blocked: their drawing is there, by its id, and was changed
// elsewhere so that the change has nothing left to do to it, or the drawing they add is there already. A
// change whose drawing is gone isn't blocked: there is nothing it could be said about.
func Try(list []state.Drawing, cs []Change, back bool) (out []state.Drawing, done, blocked int) {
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
	texts, _ := writtenEach(list) // nil for a list that can't be written, in which nothing is found to be as it was
	taken := make(map[int]bool)
	// find is the index in list of c's drawing: the one with its id, or the one written as c expects, and
	// whether that one is written so. It is -1 when there is none, or another change has it.
	find := func(c Change) (i int, asLeft bool) {
		text, err := state.DrawingJSON(*from(c))
		// The same JSON value, not the same bytes: the browser version writes a key it doesn't know as
		// JSON.stringify has it, 1.5 for the file's 1.50, and the drawing is still as the change left it.
		is := func(i int) bool {
			if err != nil || i < 0 || i >= len(texts) || taken[i] {
				return false
			}
			same, _ := state.SameJSON(texts[i], text)
			return same
		}
		if c.ID != "" {
			i = slices.IndexFunc(list, func(d state.Drawing) bool { return idOf(d) == c.ID })
			if i >= 0 && taken[i] {
				return -1, false
			}
			return i, is(i)
		}
		if is(c.Index) {
			return c.Index, true
		}
		for i := range list {
			if is(i) {
				return i, true
			}
		}
		return -1, false
	}
	var removed []int
	var adds []Change
	for _, c := range cs {
		switch {
		case from(c) == nil && to(c) != nil:
			adds = append(adds, c)
		case from(c) != nil:
			i, asLeft := find(c)
			if i < 0 {
				continue
			}
			if to(c) == nil {
				if !asLeft {
					blocked++
					continue
				}
				removed = append(removed, i)
			} else {
				d, n, err := state.ChangeDrawing(list[i], *from(c), *to(c), false)
				if n == 0 || err != nil {
					blocked++
					continue
				}
				out[i] = d
			}
			taken[i] = true
			done++
		}
	}
	slices.Sort(removed)
	for _, i := range slices.Backward(removed) {
		out = slices.Delete(out, i, i+1)
	}
	slices.SortStableFunc(adds, func(a, b Change) int { return a.Index - b.Index })
	for _, c := range adds {
		if c.ID != "" && slices.ContainsFunc(out, func(d state.Drawing) bool { return idOf(d) == c.ID }) {
			blocked++
			continue
		}
		out = slices.Insert(out, min(max(c.Index, 0), len(out)), *copyOf(*to(c)))
		done++
	}
	return out, done, blocked
}

func idOf(d state.Drawing) string {
	if d.ID == nil {
		return ""
	}
	return *d.ID
}

// keys matches the drawings of two lists: each one's id, or what it is for one without an id of its own,
// which is one without an id or with the id of a drawing before it. texts is the drawings as they are
// written; without them, for lists that can't be written, such a drawing goes by its place. No two drawings
// of a list have the same key: the second of two that are written the same is counted as the second.
func keys(list []state.Drawing, texts []json.RawMessage, written bool) []string {
	out := make([]string, len(list))
	ids := make(map[string]bool, len(list))
	same := make(map[string]int, len(list))
	for i, d := range list {
		switch id := idOf(d); {
		case id != "" && !ids[id]:
			ids[id] = true
			out[i] = "id:" + id
		case written:
			text := string(texts[i])
			out[i] = "is:" + strconv.Itoa(same[text]) + ":" + text
			same[text]++
		default:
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
	if err != nil || json.Unmarshal(parts["drawings"][""], &each) != nil || len(each) != len(ds) {
		return nil, false
	}
	return each, true
}

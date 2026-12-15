package layouts

import (
	"strings"
	"testing"

	"tradecraft/internal/state"
)

func TestSetReplayWritesTheEntryAlsoWithADraft(t *testing.T) {
	st := parse(t, strings.Replace(two, `"opened":5}`, `"opened":5,"draft":{"layout":"2h"}}`, 1)+"")
	st.Settings = &state.Settings{Autosave: ptr(false)}
	if id := SetReplay(st, "A", at, &state.ReplayState{At: ptr(5.0), Mode: ptr("all")}); id != "A" {
		t.Fatalf("SetReplay wrote %q", id)
	}
	l, _ := st.Layouts.Get("A")
	if l.Replay == nil || *l.Replay.At != 5 || *l.Replay.Mode != "all" {
		t.Errorf("the entry's replay is %+v", l.Replay)
	}
	if l.Draft == nil || l.Draft.Replay != nil || l.Updated != nil {
		t.Errorf("the draft or the entry's time changed: %+v", l)
	}
	SetReplay(st, "B", at, nil)
	if b, _ := st.Layouts.Get("B"); b.Replay != nil {
		t.Errorf("B's replay wasn't removed: %+v", b.Replay)
	}
	if id := SetReplay(st, "C", at, nil); id != "" {
		t.Errorf("a layout that isn't there was written: %q", id)
	}
}

func TestSetReplayMigrates(t *testing.T) {
	st := parse(t, `{"panes":[{"symbol":"X"}]}`)
	id := SetReplay(st, "", at, &state.ReplayState{At: ptr(9.0)})
	l, ok := st.Layouts.Get(id)
	if !ok || l.Replay == nil || *l.Replay.At != 9 || st.LayoutID == nil || *st.LayoutID != id {
		t.Errorf("the migration's layout is %+v", l)
	}
}

// Save and Don't save keep the entry's replay: a draft has none of its own, and one a file has is ignored.
func TestSaveAndDiscardKeepTheReplay(t *testing.T) {
	for _, keep := range []bool{true, false} {
		st := parse(t, strings.Replace(two, `"opened":5}`, `"opened":5,"replay":{"at":3},"draft":{"layout":"2h","replay":{"at":99}}}`, 1))
		if keep {
			Save(st, "A", at)
		} else {
			Discard(st, "A")
		}
		l, _ := st.Layouts.Get("A")
		if l.Replay == nil || *l.Replay.At != 3 || l.Draft != nil {
			t.Errorf("save %v: the replay is %+v", keep, l.Replay)
		}
	}
}

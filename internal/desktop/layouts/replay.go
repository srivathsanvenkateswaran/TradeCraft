package layouts

import (
	"time"

	"tradecraft/internal/state"
)

// SetReplay writes layout id's replay, nil to remove it. A replay is the layout's own and not part of its
// working copy: it goes to the entry with autosave on or off, leaves a draft as it is, and marks nothing
// unsaved (H2: "Bar Replay automatically saves your current session"). id "" is Ensure's. It returns the
// id written, "" when id names no layout.
func SetReplay(st *state.State, id string, now time.Time, r *state.ReplayState) string {
	if id == "" {
		id = Ensure(st, now)
	}
	l, ok := st.Layouts.Get(id)
	if !ok {
		return ""
	}
	l.Replay = r
	st.Layouts.Set(id, l)
	return id
}

package state

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
)

// A patch sets top-level keys whole, and for two of them that is too coarse by now. "settings" holds what
// the desktop app alone knows beside what today's browser version shows, and so does every chart in "panes":
// its indicators, compare options, pane heights, own drawings. A sender whose copy of the state is older
// than what another writer did would take all of that back with one changed field. So a patch can also say
// what changed, under keys of its own that are never stored:
//
//	"settingsChanged": {"theme":"light","bars":null}
//	    the members of "settings" that the sender changed; null removes one
//	"settingsKeysChanged": {"look":{"grid":false,"up":null}}
//	    for a member of "settings" that is an object of settings itself, as the chart look is, the keys
//	    of it that the sender changed; null removes one
//	"panesChanged": {"0":{"tf":"4h","log":null}}
//	    by a chart's index in "panes", the fields that the sender changed; null removes one. The index
//	    after the last chart adds one
//	"layoutsFrom": {"<id>":[<layout>]}
//	    for a layout that the patch has under "layouts", the copy that it is an edit of: the stored
//	    layout isn't replaced but merged (see withBases)
//	"listsChanged"
//	    what changed in the watchlists (see lists_changed.go)
//
// The two forms are told apart by the key and by nothing else: no header or parameter that a proxy could
// drop, and no guess from a value's shape. A sender from before these keys can't send them, and one that
// has them doesn't send the whole "settings" or "panes" of a copy that may be old. A server from before
// them would store them as keys it doesn't know and change nothing else, so senders ask /api/health first
// (stateChanges) and don't send them to such a server.
const (
	keySettingsChanged     = "settingsChanged"
	keySettingsKeysChanged = "settingsKeysChanged"
	keyPanesChanged        = "panesChanged"
	keyLayoutsFrom         = "layoutsFrom"
)

// ErrBadPatch is in PatchBy's error for a patch whose "settingsChanged", "panesChanged" or "layoutsFrom"
// isn't what that key holds. Nothing of the patch is applied.
var ErrBadPatch = errors.New("the patch can't be read")

// The members of "settings" and the fields of a chart that today's browser version keeps without reading
// them, and that the desktop app and the page at /app write. A browser tab that was loaded before
// settingsChanged and panesChanged existed still sends "settings" and "panes" whole, from the copy it read
// when it was loaded, which may be hours old: it never takes in what others change. What it sends for these
// is therefore never its user's edit, only what the state had back then, and the stored values stay
// (Sender.OldCopy). The other members and fields it does edit, and a whole value can't say which: an
// indicator or a compare that the desktop added since is still lost to such a tab until it is reloaded.
var (
	keptSettings   = []string{"autosave", "drawingsSync"}
	keptPaneFields = []string{"drawings", "heights", "compareOpts", "syncGroup"}
)

// SettingsChangedKey, PanesChangedKey and LayoutsFromKey are the keys of a patch that say what changed.
const (
	SettingsChangedKey     = keySettingsChanged
	SettingsKeysChangedKey = keySettingsKeysChanged
	PanesChangedKey        = keyPanesChanged
	LayoutsFromKey         = keyLayoutsFrom
)

// objectOf is the members of v by key, with their order. ok is false when v isn't an object.
func objectOf(v json.RawMessage) (keys []string, vals map[string]json.RawMessage, ok bool) {
	ms, ok := members(v)
	if !ok {
		return nil, nil, false
	}
	vals = make(map[string]json.RawMessage, len(ms))
	for _, m := range ms {
		keys = append(keys, m.key)
		vals[m.key] = m.value
	}
	return keys, vals, true
}

// changeMembers is the object stored with the members that changed has set, and without those it has as
// null. It is stored itself, nil when there was none, when changed isn't an object or changes nothing. A
// stored value that isn't an object counts as none.
func changeMembers(stored, changed json.RawMessage) json.RawMessage {
	cs, ok := members(changed)
	if !ok {
		return stored
	}
	keys, vals, ok := objectOf(stored)
	if !ok {
		vals = map[string]json.RawMessage{}
	}
	n := 0
	for _, c := range cs {
		was, had := vals[c.key]
		switch {
		case string(c.value) == "null" && had:
			delete(vals, c.key)
			keys = slices.DeleteFunc(keys, func(k string) bool { return k == c.key })
		case string(c.value) == "null":
			continue
		case had && sameValue(was, c.value):
			continue
		case had:
			vals[c.key] = c.value
		default:
			vals[c.key] = c.value
			keys = append(keys, c.key)
		}
		n++
	}
	if n == 0 {
		return stored
	}
	return joinKeys(keys, vals)
}

// elements is the elements of a JSON list. ok is false when v isn't one.
func elements(v json.RawMessage) (list []json.RawMessage, ok bool) {
	if len(v) == 0 || v[0] != '[' || json.Unmarshal(v, &list) != nil {
		return nil, false
	}
	return list, true
}

func joinList(list []json.RawMessage) json.RawMessage {
	b := []byte{'['}
	for i, v := range list {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, v...)
	}
	return append(b, ']')
}

// changePanes is the charts stored with the fields that changed has by index: see keyPanesChanged. It is
// stored itself when nothing changes. An index that is none, a chart that isn't an object, a chart beyond
// the one after the last and a new chart without a symbol change nothing: charts are never moved, and none
// is made of a few fields of one that the list doesn't have. The store refuses a patch with such a chart
// before it gets here (stalePanes).
func changePanes(stored, changed json.RawMessage) json.RawMessage {
	cs, ok := members(changed)
	if !ok {
		return stored
	}
	list, _ := elements(stored)
	type change struct {
		i      int
		fields json.RawMessage
	}
	var all []change
	for _, c := range cs {
		if i, err := strconv.Atoi(c.key); err == nil && i >= 0 && strconv.Itoa(i) == c.key {
			all = append(all, change{i, c.value})
		}
	}
	slices.SortFunc(all, func(a, b change) int { return a.i - b.i })
	n := 0
	for _, c := range all {
		if _, ok := members(c.fields); !ok || c.i > len(list) {
			continue
		}
		if c.i == len(list) {
			if pane := changeMembers(nil, c.fields); pane != nil && !stalePanes(len(list), joinKeys([]string{strconv.Itoa(c.i)}, map[string]json.RawMessage{strconv.Itoa(c.i): c.fields})) {
				list = append(list, pane)
				n++
			}
			continue
		}
		if _, ok := members(list[c.i]); !ok {
			continue
		}
		if pane := changeMembers(list[c.i], c.fields); !sameValue(pane, list[c.i]) {
			list[c.i] = pane
			n++
		}
	}
	if n == 0 {
		return stored
	}
	return joinList(list)
}

// keepMembers is the object sent with these members as stored has them, or without them when stored has
// none. sent itself when it isn't an object.
func keepMembers(sent, stored json.RawMessage, kept []string) json.RawMessage {
	keys, vals, ok := objectOf(sent)
	if !ok {
		return sent
	}
	_, had, _ := objectOf(stored)
	for _, k := range kept {
		v, ok := had[k]
		_, has := vals[k]
		switch {
		case ok && !has:
			keys = append(keys, k)
			vals[k] = v
		case ok:
			vals[k] = v
		case has:
			delete(vals, k)
			keys = slices.DeleteFunc(keys, func(x string) bool { return x == k })
		}
	}
	return joinKeys(keys, vals)
}

// keepPaneFields is the charts sent, each with keptPaneFields as the stored chart at its index has them.
func keepPaneFields(sent, stored json.RawMessage) json.RawMessage {
	list, ok := elements(sent)
	if !ok {
		return sent
	}
	had, _ := elements(stored)
	for i := range list {
		if i < len(had) {
			list[i] = keepMembers(list[i], had[i], keptPaneFields)
		}
	}
	return joinList(list)
}

// withBases is the layouts of a patch, sent, with each one that comes with the copies it is an edit of
// (from, keyLayoutsFrom) merged into the stored layout of its id: what the sender did to the layout since
// those copies is put over the stored one, field by field (MergeLayouts). So an edit of one field takes back
// nothing that another writer did to the layout since the sender last heard of it, however long ago that
// is. A sender has more than one copy after a PATCH that got no answer: the layout is then an edit of the
// one before that PATCH or of the one it sent, and with both, what the sender took back since is taken back
// whichever the server has. The layout and its copies come without most of what they have in common
// (PackLayout).
//
// A layout that the state no longer has was deleted here, and stays deleted: its edit is dropped. null
// among the copies says that the sender made the layout and the state may never have had it; then it is
// made. A layout without copies replaces the stored one as before, which a page from before this sends.
//
// No revision is asked for, as the drawings have one (PatchIf): the merge is made against the layouts as
// the store has them when it takes the patch, and is made again when they changed meanwhile (Store.patch),
// so nothing can come between a read and the write.
func withBases(stored, sent, from json.RawMessage) json.RawMessage {
	keys, vals, ok := objectOf(sent)
	_, bases, known := objectOf(from)
	if !ok || !known {
		return sent
	}
	_, has, _ := objectOf(stored)
	for _, id := range slices.Clone(keys) {
		mine := vals[id]
		list, ok := elements(bases[id])
		if !ok || string(mine) == "null" {
			continue
		}
		cur, there := has[id]
		made := slices.ContainsFunc(list, func(b json.RawMessage) bool { return string(b) == "null" })
		switch {
		case !there && made:
			continue
		case !there:
			delete(vals, id)
			keys = slices.DeleteFunc(keys, func(k string) bool { return k == id })
			continue
		}
		// A layout that its sender made is an edit of nothing: what it has goes over the stored one, which
		// someone else made under the same id, or which is the sender's own from a PATCH that it thinks failed.
		// And the drawings that a copy has as runs of the layout's own are put back (PackLayout).
		layout := readNode(mine)
		for i, b := range list {
			if string(b) == "null" {
				list[i] = json.RawMessage("{}")
			} else if c := readNode(b); c.object() && layout.object() {
				if whole, err := unpackCopy(c, layout); err == nil { // an error is checkPatch's to refuse
					list[i] = whole
				}
			}
		}
		if m, ok := MergeLayouts(list, mine, cur); ok {
			cur = m
		} else {
			cur = mine
		}
		vals[id] = cur
	}
	return joinKeys(keys, vals)
}

// ChangeMembers is an object, stored, with the members that changed has set and without those it has as
// null: what "settingsChanged" does to the settings. nil when there is no object afterwards.
func ChangeMembers(stored, changed json.RawMessage) json.RawMessage {
	return changeMembers(stored, changed)
}

// changeSettings is the settings stored with what a patch's "settingsChanged" and "settingsKeysChanged"
// have, either of which may be nil. nil when there are no settings afterwards.
func changeSettings(stored, changed, keys json.RawMessage) json.RawMessage {
	out := stored
	if changed != nil {
		out = changeMembers(out, changed)
	}
	ks, ok := members(keys)
	if !ok {
		return out
	}
	_, vals, _ := objectOf(out)
	set := map[string]json.RawMessage{}
	var order []string
	for _, k := range ks {
		if now := changeMembers(vals[k.key], k.value); now != nil {
			set[k.key] = now
			order = append(order, k.key)
		}
	}
	if len(order) == 0 {
		return out
	}
	return changeMembers(out, joinKeys(order, set))
}

// ChangeSettings is the settings that a store has, stored, with what a writer did to its own copy:
// changed and keys are DiffSettings' answers.
func ChangeSettings(stored, changed, keys json.RawMessage) json.RawMessage {
	return changeSettings(stored, changed, keys)
}

// DiffSettings is what a patch has for settings that were sent and are now: under "settingsChanged" the
// members that differ, null for those that are gone, and under "settingsKeysChanged", for a member that
// is an object and was one or wasn't there, the keys of it that differ. Either is nil when it has nothing.
func DiffSettings(sent, now json.RawMessage) (changed, keys json.RawMessage) {
	order, vals, ok := objectOf(DiffMembers(sent, now))
	if !ok {
		return nil, nil
	}
	_, was, _ := objectOf(sent)
	inner := map[string]json.RawMessage{}
	var innerOrder []string
	for _, k := range slices.Clone(order) {
		// Also a member that wasn't there: someone else may have made it meanwhile, with keys of its own.
		if _, had := was[k]; !readNode(vals[k]).object() || had && !readNode(was[k]).object() {
			continue
		}
		if d := DiffMembers(was[k], vals[k]); d != nil {
			inner[k] = d
			innerOrder = append(innerOrder, k)
		}
		delete(vals, k)
		order = slices.DeleteFunc(order, func(o string) bool { return o == k })
	}
	if len(order) > 0 {
		changed = joinKeys(order, vals)
	}
	if len(innerOrder) > 0 {
		keys = joinKeys(innerOrder, inner)
	}
	return changed, keys
}

// SyncMembers are the two members of "settings" that are the open layout's on a state with layouts.
var SyncMembers = []string{"syncSymbol", "syncCrosshair"}

// DiffMembers is what a patch's "settingsChanged" has for settings that were sent and are now: the members
// whose values differ, and null for those that are gone. nil when there are none, or when now isn't an
// object. A sent value that isn't one counts as empty.
func DiffMembers(sent, now json.RawMessage) json.RawMessage {
	keys, vals, ok := objectOf(now)
	if !ok {
		return nil
	}
	was, had, _ := objectOf(sent)
	out := map[string]json.RawMessage{}
	var order []string
	for _, k := range keys {
		if v, ok := had[k]; !ok || !sameValue(v, vals[k]) {
			out[k] = vals[k]
			order = append(order, k)
		}
	}
	for _, k := range was {
		if _, ok := vals[k]; !ok {
			out[k] = json.RawMessage("null")
			order = append(order, k)
		}
	}
	if len(order) == 0 {
		return nil
	}
	return joinKeys(order, out)
}

// DiffPanes is what a patch's "panesChanged" has for charts that were sent and are now: by index, the
// fields of each chart that differ. A chart that now no longer has is left out: the charts beyond a
// smaller grid stay where they are. nil when nothing differs, or when now isn't a list.
func DiffPanes(sent, now json.RawMessage) json.RawMessage {
	list, ok := elements(now)
	if !ok {
		return nil
	}
	was, _ := elements(sent)
	out := map[string]json.RawMessage{}
	var order []string
	for i, pane := range list {
		var before json.RawMessage
		if i < len(was) {
			before = was[i]
		}
		if d := DiffMembers(before, pane); d != nil {
			k := strconv.Itoa(i)
			out[k] = d
			order = append(order, k)
		}
	}
	if len(order) == 0 {
		return nil
	}
	return joinKeys(order, out)
}

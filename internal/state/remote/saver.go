package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"tradecraft/internal/state"
)

// The server merges what it gets: a top-level key replaces the stored one, the drawings are merged symbol
// by symbol and the layouts id by id. A page sends only what changed in it, so it doesn't overwrite what
// another page or the desktop app changed: of the layouts, only the ones it changed. These are the rules of
// web/js/persist.js, whose names the fields and methods keep.
//
// A layout holds its charts with their indicators and drawings, the drawings synced in it and a draft, and
// the page's copy of the server's may be older than the server's, for as long as saves fail. So a layout
// goes with the copy that the page's is an edit of ("layoutsFrom"), and the server puts the edit over the
// layout it has, field by field (state.MergeLayout): opening a layout, which writes its time, takes back
// nothing that was drawn in it elsewhere. The page does the same when it takes in the server's layout over
// an edit of its own that isn't sent (take). Nothing is read first and no revision is asked for, as for the
// drawings: the server merges against what it has when it takes the PATCH. A layout that the server no
// longer has was deleted elsewhere, and its edit is dropped there and here. The layout and its copies go
// without most of what they have in common (state.PackLayout), so that a copy costs a few hundred bytes and
// not what the layout does.
//
// The settings hold what this page shows and what it doesn't know, and another writer may have changed a
// member since the page last heard: so of the settings the page sends the members that it changed
// ("settingsChanged"), and takes the server's in member by member under an edit that isn't sent (take).
//
// A symbol's drawings go as its whole list, and the page's copy of the server's list may be older than
// the server's: the event of a change elsewhere is still on its way, or its answer is. So a save with
// drawings first reads the server's drawings and their revision, takes them in as it takes a change from
// elsewhere (take: the list that is sent is the server's with the page's edit, drawing by drawing), and
// sends the PATCH for that revision. The server refuses it when its drawings have changed since
// (ErrDrawingsChanged), and the save reads again, rounds times before it fails like any other. Leave has no
// time to read, and sends its lists as they are.

// rounds is how often one save reads the drawings and sends, when the server answers that they changed.
const rounds = 3

// A browser finishes a keepalive request after its page is gone, but refuses one when the bodies under
// way have more than 64 KiB together. This stays a little below.
const keepaliveBytes = 60000

// saver sends the changes of the page's state, one PATCH at a time, and tries again until a failed one
// works, first after Retry and then after twice the last wait, up to MaxRetry.
type saver struct {
	// sent is what the server has once the PATCHes under way are done. An empty text, which is no value's
	// JSON, is for a part of which nobody knows that.
	sent parts
	// base has, for a symbol's drawings of which nobody knows what the server has, after a PATCH that failed,
	// the list that the server had before that PATCH: what the page's list is still an edit of, when the
	// server's list comes with changes from elsewhere (see take). "[]" is for a symbol the server didn't have.
	base map[string]json.RawMessage
	// baseAt is the number of the PATCH whose failure gave each base, and flights counts the PATCHes. Of two
	// under way that both fail, the earlier one's list is the base: the server may have neither, and with the
	// later one's list as the base, what the earlier PATCH added would look removed elsewhere.
	baseAt  map[string]uint64
	flights uint64
	// tried has, for a symbol of which nobody knows what the server has, the lists of the page's PATCHes
	// that may have arrived: of those that failed without an answer from the server, and of those that
	// were answered with ok since. When the server has one of them, the list is the page's own and nothing
	// from elsewhere (see take). Only the PATCHes since the page last took the server's list for its base
	// count: take clears tried when it does.
	tried map[string][]json.RawMessage
	// latest is the number of the last PATCH that had each symbol's drawings.
	latest map[string]uint64
	// layoutFrom has, for a layout of which nobody knows what the server has, after a PATCH that failed, the
	// copies that the page's layout may be an edit of, oldest first: what the server had before that PATCH,
	// and the layout of each PATCH that may have arrived all the same. null is for a layout that the server
	// may not have, because the page made it. They go with the layout the next time (begin), and the server
	// puts over its layout what the page did since each: so an edit that the page took back after a PATCH
	// that did arrive is taken back, and one that it kept after a PATCH that didn't is kept.
	layoutFrom map[string][]json.RawMessage
	// inFlight has the same for a layout with a PATCH under way, which may not arrive: the copies that the
	// PATCH had, and its layout. A second PATCH with the layout that starts meanwhile, as Leave's can, goes
	// with all of them, since the server may have any of them when it arrives.
	inFlight map[string][]json.RawMessage
	// doubtFrom has them for a layout that two PATCHes had at a time, both answered with ok (see doubt): the
	// server may have taken the older one last, and has then put it over the newer one. Until the page has
	// asked, or a later PATCH with the layout has gone through alone, the layout is an edit of all of them.
	doubtFrom map[string][]json.RawMessage
	// chartsTried has the top-level charts and the settings that the server may have, after a PATCH with
	// top-level charts that failed: what it had before that PATCH and, when the PATCH may have arrived, what
	// the PATCH had. When the server turns out to keep its charts in layouts by now, it made the first of
	// them from one of these, and keepCharts looks for that layout.
	chartsTried []map[string]json.RawMessage
	// settingsWas is the server's settings from before the first PATCH with settings that failed, while
	// nobody knows what the server has, and settingsTried the members that the failed PATCHes which may
	// have arrived all the same had. The page's settings are an edit of settingsWas, and the members in
	// settingsTried go again whatever they are by then.
	settingsWas   json.RawMessage
	settingsTried []string
	// edited has the layouts of which the server took an edit of the page's a moment ago, by id, with the
	// layout's name and the number of the PATCH. When the next answer says that the server doesn't have the
	// layout, it was deleted elsewhere before the PATCH arrived and the server dropped the edit, which the
	// page says (take).
	edited map[string]editedLayout
	dirty  bool // there may be changes that no PATCH has
	saving bool
	// reading: a save is asking for the server's drawings. No fetch starts meanwhile, and no save reads
	// while a fetch is under way but waits for its end (deferred): of two answers that cross, the older
	// one would be taken in last.
	reading  bool
	deferred bool
	failing  bool          // the last save failed, and its changes still wait
	told     bool          // OnError was called for the changes that wait
	wait     time.Duration // before the next try, if one fails
	timer    timer
	// PATCHes under way: how many, the bytes of those with keepalive, the number of those without, and how
	// many have each part.
	underway struct{ all, keepaliveBytes, others int }
	flying   map[part]int
	// carried has, for a part with a PATCH under way, the texts that the PATCHes under way together had for
	// it, oldest first, and twice whether there was more than one at a time. Which of them the server took
	// last, the page doesn't know. When all were answered with ok, doubt has the texts until the page has
	// asked the server (see take).
	carried map[part][]json.RawMessage
	twice   map[part]bool
	doubt   map[part][]json.RawMessage
}

// An editedLayout is a layout whose edit a PATCH of the page's had.
type editedLayout struct {
	name string
	n    uint64 // the PATCH
}

// editedFor is how long the page takes a layout that is gone from the server for one whose edit the server
// dropped, after the PATCH with that edit.
const editedFor = 5 * time.Second

// copiesKept is how many copies a layout is sent with at most: the oldest, which is what the server had
// when the page last knew, and the newest. With a copy left out, an edit that the page took back after the
// PATCH that had it can come back, when that PATCH arrived and no later one did. Without the oldest, an
// edit that never arrived would not be sent.
const copiesKept = 4

func capCopies(list []json.RawMessage) []json.RawMessage {
	if len(list) <= copiesKept {
		return list
	}
	return append(slices.Clone(list[:1]), list[len(list)-copiesKept+1:]...)
}

// maxBody is the largest PATCH that the page sends with all the copies it keeps of a layout. A larger one
// goes with the oldest copy of each alone, so that a run of failed saves can't leave the page with a PATCH
// that the server won't read.
const maxBody = state.MaxPatchBytes * 3 / 4

// goneText is what the server has for a part after a PATCH that removed it: a top-level key is null,
// and a symbol's drawings or a layout aren't there, which nil stands for.
func goneText(id part) json.RawMessage {
	if id.drawing || id.layout {
		return nil
	}
	return json.RawMessage("null")
}

// changed is called when something in the state was changed. It is sent after a pause. The caller holds mu.
func (s *Store) changed() {
	s.dirty = true
	s.told = false
	s.timer.set(s, s.o.Delay, s.save)
}

// Save sends the changes now, or after the PATCH that is under way: the page was hidden, and may not come
// back.
func (s *Store) Save() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.save()
}

// save is Save with mu held.
func (s *Store) save() {
	if !s.dirty || s.saving || s.underway.all > 0 {
		return
	}
	s.timer.stop()
	s.saving = true
	s.spawn(func() {
		err := s.ready(context.Background())
		s.mu.Lock()
		if errors.As(err, new(errForeign)) {
			s.foreign = true // until a Resync finds the page's own server again
		}
		if err == nil {
			// Leave may have sent the changes meanwhile. Its end looks at what came after them.
			if s.underway.all > 0 {
				s.saving = false
				s.mu.Unlock()
				return
			}
			err = s.send()
		}
		s.saving = false
		if errors.Is(err, errDeferred) {
			s.mu.Unlock()
			return
		}
		s.done(err)
	})
}

// Leave is for when the page may be gone in a moment: it sends the changes without waiting for anything.
// False when they can still get lost, because saving fails or the browser drops the request with the page.
//
// When the store knows that the server has another data folder than the page's, Leave sends nothing
// without asking first, as a save does: the page's lists would replace the other folder's. An edit is
// then one that can get lost.
//
// This is the one place that sends a PATCH while another may be under way. The server takes them in the
// order in which it has read them, so if it reads a large first one more slowly than the second, and
// both have the same key, the older value stays, and both are answered with ok. A page that stays asks
// the server for such a key when both have their answers, and sends its value once more if the server
// has the older one (see count and take); web/js/persist.js doesn't. For a page that is gone, preventing
// it takes numbered requests and a server that remembers them, for a window of milliseconds on one
// machine.
func (s *Store) Leave() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failing || s.foreign {
		s.save()
	} else if s.dirty {
		// The body is made and counted here, before Leave returns, and the request starts on a goroutine
		// that is ready to run.
		if f := s.begin(); f != nil {
			s.spawn(func() {
				s.mu.Lock()
				s.done(s.fly(f))
			})
		}
	}
	return !s.failing && !(s.foreign && s.dirty) && s.underway.others == 0
}

// ready is nil when the server can be given this page's changes. It may have been started again since
// the page was loaded, with another data folder, whose lists aren't this page's, or as an earlier version,
// which doesn't merge drawings by symbol, takes a list of drawings whatever it was made from, would replace
// all the layouts by the ones it is sent, or would replace a layout by the page's copy of it.
func (s *Store) ready(ctx context.Context) error {
	h, err := s.o.Transport.Health(ctx)
	if err != nil {
		return err
	}
	return checkServer(h, s.dataDirID)
}

// checkServer is an error when a page that was loaded with the data folder dataDirID can't send its
// changes to the server that answered h.
func checkServer(h Health, dataDirID string) error {
	if !h.DrawingsBySymbol || !h.DrawingsRev || !h.LayoutsByID || !h.StateChanges || h.DataDirID == "" {
		return errForeign{errors.New("an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes")}
	}
	if h.DataDirID != dataDirID {
		return errForeign{fmt.Errorf("TradeCraft now uses another data folder, %s. Reload the page to see it", h.DataDir)}
	}
	return nil
}

// A flight is one PATCH.
type flight struct {
	body      []byte
	keepalive bool
	parts     []part // what the body has
	// was is what the server had of the symbols whose drawings the body has, as far as the page knew when
	// the PATCH was made: forget keeps it as their base.
	was map[string]json.RawMessage
	n   uint64 // which PATCH of the page it is
	rev string // of the server's drawings that the body's lists were made from, or empty: not asked
	// from is, for each layout the body has or removes, the copies that the page's layout was an edit of
	// when the PATCH was made, and layouts the layouts it has, null for one it removes.
	from    map[string][]json.RawMessage
	layouts map[string]json.RawMessage
	// charts is the top-level charts and the settings that the server had when the PATCH was made, for a
	// PATCH with top-level charts, nil when the page didn't know them, and chartsNow what the page had (see
	// saver.chartsTried).
	charts, chartsNow map[string]json.RawMessage
	// settingsFrom is what the settings of the PATCH are an edit of, and settingsMembers the members that
	// it has under "settingsChanged".
	settingsFrom    json.RawMessage
	settingsMembers []string
	// real has the names of the layouts that the body has with more of an edit than the time of opening.
	real map[string]string
}

var null = json.RawMessage("null")

func isNull(v json.RawMessage) bool { return string(v) == "null" }

// basesOf is the copies that the page's layout id is an edit of, as far as the page knows what the server
// has: the layout that the server has, null for one that the page made, and after a PATCH that failed
// what layoutFrom kept. The caller holds mu.
func (s *Store) basesOf(id string) []json.RawMessage {
	if s.flying[part{layout: true, name: id}] > 0 {
		return s.inFlight[id]
	}
	var bases []json.RawMessage
	switch was, known := s.sent.layouts[id]; {
	case !known:
		bases = []json.RawMessage{null}
	case len(was) > 0:
		bases = []json.RawMessage{was}
	default:
		bases = s.layoutFrom[id]
	}
	for _, b := range s.doubtFrom[id] {
		bases = addBase(bases, b)
	}
	return bases
}

// addBase is bases with one more copy, unless it has it.
func addBase(bases []json.RawMessage, text json.RawMessage) []json.RawMessage {
	if slices.ContainsFunc(bases, func(b json.RawMessage) bool { return bytes.Equal(b, text) }) {
		return bases
	}
	return append(slices.Clip(bases), text)
}

// errDeferred is send's answer when it left the save to the end of the fetch under way.
var errDeferred = errors.New("the save waits for a fetch")

// send sends what the page has changed and waits for the answer. The caller holds mu, which send lets go
// of while it waits.
func (s *Store) send() error {
	for round := 1; ; round++ {
		f, err := s.beginRead()
		if f == nil || err != nil {
			return err
		}
		if err = s.fly(f); !errors.Is(err, ErrDrawingsChanged) || round == rounds {
			return err
		}
	}
}

// beginRead is begin for a save, which has the time to ask: when the page has changed drawings, it first
// takes in the server's, so that the lists of the PATCH are made from them, and the PATCH has their
// revision. nil without an error when there is nothing to send. The caller holds mu, which beginRead lets
// go of while it waits, and calls fly.
func (s *Store) beginRead() (*flight, error) {
	if len(changes(s.sent.drawings, s.now.drawings)) == 0 {
		return s.begin(), nil
	}
	if s.fetching {
		s.deferred = true
		return nil, errDeferred
	}
	s.reading = true
	flights := s.flights
	s.mu.Unlock()
	rev, got, err := s.askDrawings()
	s.mu.Lock()
	s.reading = false
	if err != nil {
		s.fetch()
		return nil, err
	}
	if s.flights != flights {
		// Leave sent the page's lists meanwhile, and the answer may be from before the server took them.
		// The next save looks at what is left.
		s.dirty = true
		s.fetch()
		return nil, nil
	}
	s.take(false, map[part]string{{name: "drawings"}: OriginResync}, got, s.tick)
	f := s.begin() // before anything else is taken in: the PATCH is of the lists that have this revision
	if f != nil {
		f.rev = rev
	}
	s.mu.Unlock()
	s.tell()
	s.mu.Lock()
	if f == nil {
		s.fetch()
	}
	return f, nil
}

// askDrawings is the server's drawings as parts, and their revision.
func (s *Store) askDrawings() (rev string, got parts, err error) {
	rev, body, err := s.o.Transport.Drawings(context.Background())
	if err != nil {
		return "", parts{}, err
	}
	if rev == "" {
		return "", parts{}, errors.New("the server's drawings came without their revision")
	}
	st, err := state.Parse(state.Join(map[string]json.RawMessage{"drawings": body}))
	if err != nil {
		return "", parts{}, err
	}
	got, err = partsOf(st)
	return rev, got, err
}

// begin makes the PATCH for what the page has changed, and counts it as under way. nil when the page has
// what the server has. The caller holds mu, and calls fly.
func (s *Store) begin() *flight {
	s.dirty = false
	s.mirrorIsSent() // also after a PATCH with them, from before the state had layouts, has failed
	keys, drawings := changes(s.sent.keys, s.now.keys), changes(s.sent.drawings, s.now.drawings)
	layouts := changes(s.sent.layouts, s.now.layouts)
	f := &flight{was: map[string]json.RawMessage{}, from: map[string][]json.RawMessage{}, layouts: map[string]json.RawMessage{}, real: map[string]string{}}
	// Of the settings, the members that the page changed.
	settings, whole := keys["settings"]
	if whole {
		f.settingsFrom = s.settingsBase()
		if changed, members, ok := s.settingsEdit(settings); ok {
			delete(keys, "settings")
			whole = false
			f.settingsMembers = members
			if changed == nil {
				// Nothing of the page's is left in them: the server has what the page has.
				s.sent.keys["settings"] = settings
				s.settingsWas, s.settingsTried = nil, nil
			}
			settings = changed
		}
	}
	if len(keys)+len(drawings)+len(layouts) == 0 && settings == nil {
		return nil
	}
	if slices.ContainsFunc(state.MirrorKeys(), func(k string) bool { _, ok := keys[k]; return ok }) {
		known := true
		f.charts, f.chartsNow = map[string]json.RawMessage{}, map[string]json.RawMessage{}
		for _, c := range append(state.MirrorKeys(), "settings") {
			if v, ok := s.now.keys[c]; ok {
				f.chartsNow[c] = v
			}
			if v, ok := s.sent.keys[c]; ok && len(v) > 0 {
				f.charts[c] = v
			} else if ok && c != "settings" {
				known = false // nobody knows what the server has of them
			}
		}
		if !known {
			f.charts = nil
		}
	}
	s.flights++
	f.n = s.flights
	for k := range keys {
		f.parts = append(f.parts, part{name: k})
	}
	if settings != nil && !whole {
		f.parts = append(f.parts, part{name: "settings"})
	}
	for sym := range drawings {
		f.parts = append(f.parts, part{drawing: true, name: sym})
		s.latest[sym] = f.n
		switch was, known := s.sent.drawings[sym]; {
		case !known:
			f.was[sym] = json.RawMessage("[]")
		case len(was) > 0:
			f.was[sym] = was
		}
	}
	for id, text := range layouts {
		f.parts = append(f.parts, part{layout: true, name: id})
		bases := capCopies(s.basesOf(id))
		f.from[id], f.layouts[id] = bases, text
		s.inFlight[id] = capCopies(addBase(slices.Clone(bases), text))
		if name, real := s.realEdit(id, text, bases); real {
			f.real[id] = name
		} else {
			delete(s.edited, id)
		}
	}
	if settings != nil && !whole {
		keys[state.SettingsChangedKey] = settings
	}
	if len(drawings) > 0 {
		keys["drawings"] = state.Join(drawings)
	}
	// The layouts with the copies they are edits of, packed. With all the copies that are kept, or when
	// that is more than the server reads, with the oldest alone.
	for _, kept := range []int{copiesKept, 1} {
		sent, from := map[string]json.RawMessage{}, map[string]json.RawMessage{}
		for id, text := range layouts {
			sent[id] = text
			if bases := f.from[id]; len(bases) > 0 && !isNull(text) {
				var copies []json.RawMessage
				sent[id], copies = state.PackLayout(text, bases[:min(kept, len(bases))])
				from[id], _ = json.Marshal(copies) // no error: they are JSON
			}
		}
		if len(sent) > 0 {
			keys["layouts"] = state.Join(sent)
		}
		if len(from) > 0 {
			keys[state.LayoutsFromKey] = state.Join(from)
		}
		if f.body = state.Join(keys); len(f.body) <= maxBody {
			break
		}
	}
	f.keepalive = s.underway.keepaliveBytes+len(f.body) <= keepaliveBytes
	s.sent = s.now.clone()
	s.count(f, 1)
	return f
}

// settingsBase is the settings that the page's are an edit of: what the server has, or after a PATCH that
// failed what it had before. nil when it had none. The caller holds mu.
func (s *Store) settingsBase() json.RawMessage {
	if was := s.sent.keys["settings"]; len(was) > 0 {
		return was
	}
	return s.settingsWas
}

// settingsEdit is what the page did to the settings, as "settingsChanged" has it, for the page's settings
// now: the members that differ from settingsBase and those of settingsTried, with null for one that is
// gone, and their names. changed is nil when there are none. ok is false for settings that aren't an
// object, which go whole. On a state with layouts the two sync switches are left out: they are the open
// layout's, and the server derives them. The caller holds mu.
func (s *Store) settingsEdit(now json.RawMessage) (changed json.RawMessage, members []string, ok bool) {
	var have, edit map[string]json.RawMessage
	if len(now) == 0 || now[0] != '{' || json.Unmarshal(now, &have) != nil {
		return nil, nil, false
	}
	json.Unmarshal(state.DiffMembers(s.settingsBase(), now), &edit) // nil, which leaves edit empty, for no difference
	if edit == nil {
		edit = map[string]json.RawMessage{}
	}
	for _, m := range s.settingsTried {
		if _, ok := edit[m]; ok {
			continue
		}
		if v, ok := have[m]; ok {
			edit[m] = v
		} else {
			edit[m] = null
		}
	}
	if s.state.HasLayouts() {
		for _, m := range state.SyncMembers {
			delete(edit, m)
		}
	}
	if len(edit) == 0 {
		return nil, nil, true
	}
	members = slices.Sorted(maps.Keys(edit))
	text, _ := json.Marshal(edit) // no error: the values are JSON
	return text, members, true
}

// settingsOver is the server's settings with what the page did to its own, member by member, for the
// page's settings mine. nil when either isn't an object. The caller holds mu.
func (s *Store) settingsOver(theirs, mine json.RawMessage) json.RawMessage {
	if len(theirs) == 0 || theirs[0] != '{' {
		return nil
	}
	changed, _, ok := s.settingsEdit(mine)
	if !ok {
		return nil
	}
	if changed == nil {
		return theirs
	}
	return state.ChangeMembers(theirs, changed)
}

// realEdit reports whether the page's layout, text, is more of an edit of the copies it comes with than
// another time of opening, and the layout's name. Not a layout that the page removes or made. The caller
// holds mu.
func (s *Store) realEdit(id string, text json.RawMessage, bases []json.RawMessage) (name string, real bool) {
	if isNull(text) || len(bases) == 0 || slices.ContainsFunc(bases, isNull) {
		return "", false
	}
	return layoutName(text), !sameButOpened(bases[0], text)
}

// layoutName is the name of a layout, "" when it has none.
func layoutName(text json.RawMessage) string {
	var l struct{ Name string }
	json.Unmarshal(text, &l)
	return l.Name
}

// sameButOpened reports whether two layouts differ in no more than the time they were last opened.
func sameButOpened(a, b json.RawMessage) bool {
	var x, y map[string]json.RawMessage
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	delete(x, "opened")
	delete(y, "opened")
	same, err := state.SameJSON(state.Join(x), state.Join(y))
	return err == nil && same
}

// changes is the values of now whose text isn't in sent, and null for those that are gone.
func changes(sent, now map[string]json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range now {
		if was, ok := sent[k]; !ok || !bytes.Equal(was, v) {
			out[k] = v
		}
	}
	for k := range sent {
		if _, ok := now[k]; !ok {
			out[k] = json.RawMessage("null")
		}
	}
	return out
}

func (s *Store) count(f *flight, n int) {
	s.underway.all += n
	if f.keepalive {
		s.underway.keepaliveBytes += n * len(f.body)
	} else {
		s.underway.others += n
	}
	for _, id := range f.parts {
		s.flying[id] += n
		if n > 0 {
			// A PATCH that starts now is later than any pair before it, and its value the one that counts.
			// Not for the settings: it has the members that changed, and the doubt is about the others.
			if id != (part{name: "settings"}) {
				delete(s.doubt, id)
			}
			text, ok := s.now.of(id)[id.name]
			if !ok {
				text = goneText(id)
			}
			s.carried[id] = append(s.carried[id], text)
			s.twice[id] = s.twice[id] || s.flying[id] > 1
			continue
		}
		if s.flying[id] > 0 {
			continue
		}
		texts, twice := s.carried[id], s.twice[id]
		if id.layout {
			delete(s.inFlight, id.name)
			if !twice {
				delete(s.doubtFrom, id.name) // a PATCH with all of them went through alone, or failed (forget)
			}
		}
		delete(s.flying, id)
		delete(s.carried, id)
		delete(s.twice, id)
		// Two at a time: the server may have taken the older value last. When one of them failed the part
		// is unknown already and is sent again (see forget). When all were answered with ok the server
		// knows which it has, and is asked.
		if was, known := s.sent.of(id)[id.name]; twice && !(known && len(was) == 0) {
			if id.layout {
				// Both were taken, in one order or the other: the server has had the layouts of both, and
				// no longer what they were edits of. With that among the copies, a drawing that those
				// PATCHes added and that was erased elsewhere since would be the page's to put back.
				//
				// A field may be the older one's on the server, so the older layouts stay among the
				// copies. A drawing that the newest added is there in either order, so the older ones
				// go with the newest one's drawings too, and a drawing that only the newest had isn't
				// one that the page added since (withDrawingsOf).
				var both []json.RawMessage
				newest := texts[len(texts)-1]
				for i, text := range texts {
					switch {
					case text == nil:
						text = null
					case i < len(texts)-1 && newest != nil:
						text = withDrawingsOf(text, newest)
					}
					both = addBase(both, text)
				}
				s.doubtFrom[id.name] = both
			}
			s.doubt[id] = texts
			if _, wanted := s.want[id.ask()]; !wanted {
				s.want[id.ask()] = OriginResync
			}
		}
	}
}

// withDrawingsOf is a layout, text, that also has the drawings of another one of the page's, which the
// server took: in each list those of the other's list in the same place that it lacks, by id. The lists are
// those synced in the layout, by symbol, each chart's own by the chart's index, and the same in the draft,
// or between the working copies when only one of the two has a draft.
//
// It is for the copies that a layout goes with after the server took a PATCH with it while nobody knows
// whether another one arrived, or in which order two did. The server has had every drawing of the PATCH it
// took, whatever else arrived, so a drawing of that one which is missing there was erased elsewhere, and
// the other copies mustn't make it look like one that the page added since. What a copy has beyond those
// stays: that is how the page's own erasing is told from a drawing added elsewhere.
func withDrawingsOf(text, other json.RawMessage) json.RawMessage {
	st := &state.State{}
	if st.Merge(map[string]json.RawMessage{"layouts": state.Join(map[string]json.RawMessage{"to": text, "of": other})}) != nil {
		return text
	}
	to, ok := st.Layouts.Get("to")
	of, has := st.Layouts.Get("of")
	if !ok || !has {
		return text
	}
	changed := false
	add := func(to, of []state.Drawing) []state.Drawing {
		for _, d := range of {
			if d.ID != nil && !slices.ContainsFunc(to, func(t state.Drawing) bool { return t.ID != nil && *t.ID == *d.ID }) {
				to = append(slices.Clip(to), d)
				changed = true
			}
		}
		return to
	}
	put := func(to, of *state.Layout) {
		if of.Drawings != nil {
			by := state.NewOrdered[[]state.Drawing]()
			if to.Drawings != nil {
				for _, sym := range to.Drawings.Keys() {
					list, _ := to.Drawings.Get(sym)
					by.Set(sym, list)
				}
			}
			for _, sym := range of.Drawings.Keys() {
				list, _ := by.Get(sym)
				theirs, _ := of.Drawings.Get(sym)
				if all := add(list, theirs); len(all) > len(list) {
					by.Set(sym, all)
				}
			}
			to.Drawings = by
		}
		to.Panes = slices.Clone(to.Panes)
		for i := range to.Panes {
			if i < len(of.Panes) {
				to.Panes[i].Drawings = add(to.Panes[i].Drawings, of.Panes[i].Drawings)
			}
		}
	}
	put(&to, &of)
	switch {
	case to.Draft != nil && of.Draft != nil:
		draft := *to.Draft
		put(&draft, of.Draft)
		to.Draft = &draft
	case to.Draft != nil:
		draft := *to.Draft
		put(&draft, &of)
		to.Draft = &draft
	case of.Draft != nil:
		put(&to, of.Draft)
	}
	if !changed {
		return text
	}
	st.Layouts.Set("to", to)
	p, err := partsOf(st)
	if err != nil || p.layouts["to"] == nil {
		return text
	}
	return p.layouts["to"]
}

// fly sends a PATCH that begin made and waits for the answer. The caller holds mu, which fly lets go of
// while it waits.
func (s *Store) fly(f *flight) error {
	s.mu.Unlock()
	err := s.o.Transport.Patch(context.Background(), f.body, f.keepalive, f.rev)
	s.mu.Lock()
	if err != nil {
		// A PATCH that the server answered with a refusal hasn't arrived. After any other failure, a
		// timeout or a 500, it may have.
		refused := errors.Is(err, ErrDrawingsChanged) || errors.Is(err, ErrStaleLayout) || errors.Is(err, ErrRefused)
		s.forget(f, !refused)
		s.dirty = true
		if errors.Is(err, ErrStaleLayout) {
			// The server has layouts that the page hasn't heard of. With them the page sends its charts
			// in a layout, so it asks for everything now and doesn't wait for the event.
			s.wantAll = true
		}
	} else {
		if f.chartsNow != nil && !slices.ContainsFunc(state.MirrorKeys(), func(k string) bool { v, ok := s.sent.keys[k]; return ok && len(v) == 0 }) {
			s.chartsTried = nil
		}
		if was, known := s.sent.keys["settings"]; slices.Contains(f.parts, part{name: "settings"}) && !(known && len(was) == 0) {
			s.settingsWas, s.settingsTried = nil, nil
		}
		for id, name := range f.real {
			s.edited[id] = editedLayout{name, f.n}
		}
		if len(f.real) > 0 {
			s.o.After(editedFor, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				maps.DeleteFunc(s.edited, func(_ string, e editedLayout) bool { return e.n == f.n })
			})
		}
		// The server has the page's list, unless another PATCH with it failed meanwhile: then it has
		// this list or that one's.
		for _, id := range f.parts {
			if id.layout {
				if was, known := s.sent.layouts[id.name]; known && len(was) == 0 {
					// Another PATCH with the layout failed meanwhile: the server has this one's or that one's.
					// It has had this one's drawings either way (withDrawingsOf).
					took := f.layouts[id.name]
					var kept []json.RawMessage
					for _, b := range s.layoutFrom[id.name] {
						if !isNull(b) && !isNull(took) {
							b = withDrawingsOf(b, took)
						}
						kept = addBase(kept, b)
					}
					s.layoutFrom[id.name] = capCopies(addBase(kept, took))
				} else {
					delete(s.layoutFrom, id.name)
				}
			}
			if !id.drawing {
				continue
			}
			if was, known := s.sent.drawings[id.name]; !(known && len(was) == 0) {
				delete(s.base, id.name)
				delete(s.baseAt, id.name)
				delete(s.tried, id.name)
			} else {
				s.try(f, id.name)
			}
		}
	}
	s.count(f, -1)
	s.patchEnded(f.parts) // which asks for what is wanted
	return err
}

// forget is for a PATCH that failed. It may have reached the server all the same, so nobody knows what
// the server has for its parts: they are sent again, whatever they are by then. Of a symbol's drawings the
// page keeps what the server had before, unless it has that from an earlier PATCH's failure, which is the
// last time it knew, and the lists that the server may have instead: the PATCH's, and the one of a later
// PATCH that the server took.
//
// A PATCH that the server refused hasn't arrived (arrived is false). A symbol that a later PATCH had as
// well is then as that one leaves it, but for its base.
func (s *Store) forget(f *flight, arrived bool) {
	if f.chartsNow != nil {
		// The charts that the server may have, for when it turns out to keep them in layouts by now.
		tried := s.chartsTried
		if f.charts != nil {
			tried = append(tried, f.charts)
		}
		if arrived {
			tried = append(tried, f.chartsNow)
		}
		if len(tried) > copiesKept {
			tried = append(slices.Clone(tried[:1]), tried[len(tried)-copiesKept+1:]...)
		}
		s.chartsTried = tried
	}
	if slices.Contains(f.parts, part{name: "settings"}) {
		if s.settingsWas == nil {
			if s.settingsWas = f.settingsFrom; s.settingsWas == nil {
				s.settingsWas = json.RawMessage("{}")
			}
		}
		for _, m := range f.settingsMembers {
			if arrived && !slices.Contains(s.settingsTried, m) {
				s.settingsTried = append(s.settingsTried, m)
			}
		}
	}
	for _, id := range f.parts {
		if id.layout {
			// What the page's layout is an edit of from here on: what it was before this PATCH, and when the
			// PATCH may have arrived, the layout it had.
			bases := s.layoutFrom[id.name]
			for _, b := range f.from[id.name] {
				bases = addBase(bases, b)
			}
			if arrived {
				bases = addBase(bases, f.layouts[id.name])
			}
			// And what another PATCH that was under way with this one had, and may have left there.
			for _, b := range s.inFlight[id.name] {
				if arrived || !bytes.Equal(b, f.layouts[id.name]) {
					bases = addBase(bases, b)
				}
			}
			s.layoutFrom[id.name] = capCopies(bases)
		}
		if !id.drawing {
			s.sent.of(id)[id.name] = json.RawMessage{}
			continue
		}
		if !arrived && s.latest[id.name] > f.n {
			// The later one took the list of this one for what the server would have. If it has failed,
			// or does, the base is what the server had before both.
			had, known := s.sent.drawings[id.name]
			was, ok := f.was[id.name]
			if later := s.flying[id] > 1 || known && len(had) == 0; later && ok && (s.base[id.name] == nil || f.n < s.baseAt[id.name]) {
				s.base[id.name], s.baseAt[id.name] = was, f.n
			}
			continue
		}
		if had, known := s.sent.drawings[id.name]; arrived && !known {
			s.tried[id.name] = append(s.tried[id.name], goneText(part{name: id.name}))
		} else if arrived && len(had) > 0 {
			s.tried[id.name] = append(s.tried[id.name], had)
		}
		s.sent.drawings[id.name] = json.RawMessage{}
		if was, ok := f.was[id.name]; ok && (s.base[id.name] == nil || f.n < s.baseAt[id.name]) {
			s.base[id.name], s.baseAt[id.name] = was, f.n
		}
		if arrived {
			s.try(f, id.name)
		}
	}
}

// try notes the list that a PATCH had for a symbol of which nobody knows what the server has: it may be
// that list, or none when the PATCH removed the symbol.
func (s *Store) try(f *flight, symbol string) {
	var body struct{ Drawings map[string]json.RawMessage }
	json.Unmarshal(f.body, &body) // no error: begin made it
	if list := body.Drawings[symbol]; len(list) > 0 {
		s.tried[symbol] = append(s.tried[symbol], list) // "null" for a symbol that the PATCH removed
	}
}

// done is the end of a save, with its error. The caller holds mu, and done lets go of it.
func (s *Store) done(err error) {
	s.failing = err != nil && s.dirty
	if s.dirty {
		wait := time.Duration(0)
		if err != nil {
			wait = s.wait
		}
		s.timer.set(s, wait, s.save)
	}
	if err != nil {
		s.wait = min(2*s.wait, s.o.MaxRetry)
	} else {
		s.wait = s.o.Retry
	}
	say := s.failing && !s.told
	if say {
		s.told = true
	}
	s.mu.Unlock()
	if say {
		// A save that found another server has failed like any other, and is tried again. Without the mark
		// the page says so (see OtherServer).
		if foreign := (errForeign{}); errors.As(err, &foreign) {
			err = foreign.error
		}
		s.o.OnError(err)
	}
}

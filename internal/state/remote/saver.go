package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"tradecraft/internal/state"
)

// The server merges what it gets: a top-level key replaces the stored one, the drawings are merged symbol
// by symbol and the layouts id by id. A page sends only what changed in it, so it doesn't overwrite what
// another page or the desktop app changed. These are the rules of web/js/persist.js, whose names the
// fields and methods keep.
//
// What changed is the difference between the page's state and what the server has (sent), and the page
// knows what the server has: what it last took from the server, with those of its own PATCHes that the
// server took. It numbers its PATCHes, and the server says with every answer which numbers it took
// (state.Taken). After a PATCH without an answer the page asks, with the next number, before it sends
// anything else; the server refuses an earlier number from then on, so the answer stays true. Nothing is
// guessed from what the server's state looks like.
//
// Of the settings the page sends the members that it changed, and of a member that holds settings itself,
// as the chart look does, the keys ("settingsChanged", "settingsKeysChanged"). Of the watchlists it sends
// each list that it changed as it was and as it is ("listsChanged"). A layout goes with the server's copy
// that the page's is an edit of ("layoutsFrom"), packed (state.PackLayout), and the server puts the edit
// over the layout it has, field by field (state.MergeLayout). The page does all three the same way when it
// takes in the server's value under an edit of its own that isn't sent (take). A layout that the server no
// longer has was deleted elsewhere, and its edit is dropped there and here; the server's answer says so.
//
// A symbol's drawings go as its whole list, and the page's copy of the server's list may be older than
// the server's: the event of a change elsewhere is still on its way. So a save with drawings first reads
// the server's drawings and their revision, takes them in as it takes a change from elsewhere (take: the
// list that is sent is the server's with the page's edit, drawing by drawing), and sends the PATCH for that
// revision. The server refuses it when its drawings have changed since (ErrDrawingsChanged), and the save
// reads again, rounds times before it fails like any other. Leave has no time to read, and sends its lists
// as they are.

// rounds is how often one save reads the drawings and sends, when the server answers that they changed.
const rounds = 3

// A browser finishes a keepalive request after its page is gone, but refuses one when the bodies under
// way have more than 64 KiB together. This stays a little below.
const keepaliveBytes = 60000

// saver sends the changes of the page's state, one PATCH at a time, and tries again until a failed one
// works, first after Retry and then after twice the last wait, up to MaxRetry.
type saver struct {
	// sent is what the server has, as far as it said: what the page last took from it, with the page's
	// PATCHes that it took.
	sent parts
	// open has the PATCHes of which the page doesn't know yet whether the server took them, oldest first:
	// those under way, and those that failed without an answer. flights counts the PATCHes and the questions.
	open    []*flight
	flights uint64
	dirty   bool // there may be changes that no PATCH has
	saving  bool
	// reading: a save is asking for the server's drawings. No fetch starts meanwhile, and no save reads
	// while a fetch is under way but waits for its end (deferred): of two answers that cross, the older
	// one would be taken in last.
	reading  bool
	deferred bool
	failing  bool          // the last save failed, and its changes still wait
	told     bool          // OnError was called for the changes that wait
	wait     time.Duration // before the next try, if one fails
	timer    timer
	// PATCHes under way: how many, the bytes of those with keepalive, and the number of those without.
	underway struct{ all, keepaliveBytes, others int }
}

// leaveOpen is how many PATCHes without an answer Leave adds one to. With more, it sends nothing and says
// that the changes can get lost.
const leaveOpen = 3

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
// This is the one place that sends a PATCH while another may be under way. It has all that the earlier
// one has, and the server takes a page's PATCHes in the order of their numbers only: when this one comes
// first, the earlier one is refused, and nothing of it is missing (see begin).
func (s *Store) Leave() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	crowded := false
	if s.failing || s.foreign {
		s.save()
	} else if crowded = s.dirty && len(s.open) > leaveOpen; crowded {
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
	return !s.failing && !(s.foreign && s.dirty) && s.underway.others == 0 && !crowded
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
	if !h.DrawingsBySymbol || !h.DrawingsRev || !h.LayoutsByID || !h.StateChanges || !h.PatchNumbers || h.DataDirID == "" {
		return errForeign{errors.New("an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes")}
	}
	if h.DataDirID != dataDirID {
		if h.DataDir == "" { // only the host is told
			return errForeign{errors.New("TradeCraft now uses another data folder. Reload the page to see it")}
		}
		return errForeign{fmt.Errorf("TradeCraft now uses another data folder, %s. Reload the page to see it", h.DataDir)}
	}
	return nil
}

// A flight is one PATCH.
type flight struct {
	body      []byte
	keepalive bool
	n         uint64 // which request of the page it is
	rev       string // of the server's drawings that the body's lists were made from, or empty: not asked
	parts     []part // what the body has, in any of its cases
	// at is the page's state when the PATCH was made: what the server has of parts once it took it.
	at     parts
	flying bool // it has no answer yet
	// real has the names of the layouts that the body has with more of an edit than the time of opening.
	real map[string]string
	// quiet has the layouts of which the page has said that their edit was dropped, when an earlier PATCH
	// with them was answered. It isn't said again for this one.
	quiet map[string]bool
}

var null = json.RawMessage("null")

func isNull(v json.RawMessage) bool { return string(v) == "null" }

// isOpen reports whether a PATCH of which the page doesn't know the outcome has the part. The caller holds mu.
func (s *Store) isOpen(id part) bool {
	return slices.ContainsFunc(s.open, func(f *flight) bool { return slices.Contains(f.parts, id) })
}

// errDeferred is send's answer when it left the save to the end of the fetch under way.
var errDeferred = errors.New("the save waits for a fetch")

// send sends what the page has changed and waits for the answer. The caller holds mu, which send lets go
// of while it waits.
func (s *Store) send() error {
	if err := s.resolve(); err != nil {
		return err
	}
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
	if len(s.open) > 0 {
		// Leave sent the page's lists while an earlier round's PATCH was under way, and has no answer yet.
		// What the server has of them isn't known, so its lists can't be merged with the page's now, and
		// the page's own would go with the new revision as they are. The end of that PATCH saves again.
		s.dirty = true
		return nil, nil
	}
	s.reading = true
	flights, from := s.flights, s.tick
	s.mu.Unlock()
	rev, got, err := s.askDrawings()
	s.mu.Lock()
	s.reading = false
	if err != nil {
		s.fetch()
		return nil, err
	}
	if s.flights != flights || len(s.open) > 0 {
		// Leave sent the page's lists meanwhile, and the answer may be from before the server took them.
		// The next save looks at what is left.
		s.dirty = true
		s.fetch()
		return nil, nil
	}
	// A symbol of a PATCH that ended meanwhile is asked for again: the answer may be from before it.
	s.take(false, map[part]string{{name: "drawings"}: OriginResync}, got, from)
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
//
// While earlier PATCHes are open, the server may have taken any of them or none, and what is left to send
// differs: so the PATCH has a body for each case, under "after" (see state.Taken), and each has all that the
// page changed since the state it starts from. Only Leave gets here with a PATCH under way; a save has asked.
func (s *Store) begin() *flight {
	s.dirty = false
	s.mirrorIsSent()
	keys, ids, real := s.bodyFrom(s.sent)
	after := map[string]json.RawMessage{}
	some := len(keys) > 0
	for _, o := range s.open {
		// What the server has once it took that one: its parts as the page had them then.
		base := s.sent.clone()
		for _, id := range o.parts {
			if v, ok := o.at.of(id)[id.name]; ok {
				base.of(id)[id.name] = v
			} else {
				delete(base.of(id), id.name)
			}
		}
		k, more, r := s.bodyFrom(base)
		after[strconv.FormatUint(o.n, 10)] = state.Join(k)
		some = some || len(k) > 0
		for _, id := range more {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		for id, name := range r {
			real[id] = name
		}
	}
	if !some {
		return nil
	}
	if len(after) > 0 {
		keys["after"] = state.Join(after)
	}
	s.flights++
	f := &flight{n: s.flights, body: state.Join(keys), parts: ids, at: s.now, flying: true, real: real, quiet: map[string]bool{}}
	for _, o := range s.open {
		for id := range o.quiet {
			f.quiet[id] = true
		}
	}
	f.keepalive = s.underway.keepaliveBytes+len(f.body) <= keepaliveBytes
	s.open = append(s.open, f)
	s.count(f, 1)
	return f
}

// bodyFrom is the body of a PATCH for a server that has base: what differs in the page's state, its parts,
// and the names of the layouts with more of an edit than the time of opening. The caller holds mu.
func (s *Store) bodyFrom(base parts) (keys map[string]json.RawMessage, ids []part, real map[string]string) {
	base = s.withMirror(base)
	keys, real = changes(base.keys, s.now.keys), map[string]string{}
	drawings, layouts := changes(base.drawings, s.now.drawings), changes(base.layouts, s.now.layouts)
	// Of the settings, the members that the page changed.
	if now, ok := keys["settings"]; ok && isObject(now) {
		delete(keys, "settings")
		changed, inner := s.settingsDiff(base.keys["settings"], now)
		if changed != nil {
			keys[state.SettingsChangedKey] = changed
		}
		if inner != nil {
			keys[state.SettingsKeysChangedKey] = inner
		}
		if changed != nil || inner != nil {
			ids = append(ids, part{name: "settings"})
		}
	}
	// Of the watchlists, the lists.
	lists := map[string]json.RawMessage{}
	for _, k := range state.ListKeys() {
		was, had := base.keys[k]
		if now, ok := keys[k]; ok && isObject(now) && (!had || isObject(was)) {
			delete(keys, k)
			if d := state.DiffLists(was, now); d != nil {
				lists[k] = d
				ids = append(ids, part{name: k})
			}
		}
	}
	for k := range keys {
		ids = append(ids, part{name: k})
	}
	if len(lists) > 0 {
		keys[state.ListsChangedKey] = state.Join(lists)
	}
	for sym := range drawings {
		ids = append(ids, part{drawing: true, name: sym})
	}
	if len(drawings) > 0 {
		keys["drawings"] = state.Join(drawings)
	}
	// A layout with the copy it is an edit of, packed: null for one that the server doesn't have.
	sent, from := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	for id, text := range layouts {
		ids = append(ids, part{layout: true, name: id})
		sent[id] = text
		if isNull(text) {
			continue
		}
		was, had := base.layouts[id]
		if !had {
			was = null
		} else if !sameButOpened(was, text) {
			real[id] = layoutName(text)
		}
		var copies []json.RawMessage
		sent[id], copies = state.PackLayout(text, []json.RawMessage{was})
		from[id], _ = json.Marshal(copies) // no error: they are JSON
	}
	if len(sent) > 0 {
		keys["layouts"] = state.Join(sent)
	}
	if len(from) > 0 {
		keys[state.LayoutsFromKey] = state.Join(from)
	}
	return keys, ids, real
}

// settingsDiff is what the page did to the settings that were base, as a PATCH says it (state.DiffSettings).
// On a state with layouts the two sync switches are left out: they are the open layout's, and the server
// derives them. The caller holds mu.
func (s *Store) settingsDiff(base, now json.RawMessage) (changed, inner json.RawMessage) {
	changed, inner = state.DiffSettings(base, now)
	if changed == nil || !s.state.HasLayouts() {
		return changed, inner
	}
	var members map[string]json.RawMessage
	json.Unmarshal(changed, &members)
	for _, m := range state.SyncMembers {
		delete(members, m)
	}
	if len(members) == 0 {
		return nil, inner
	}
	return state.Join(members), inner
}

// settingsOver is the server's settings with what the page did to its own since they were base. The
// caller holds mu.
func (s *Store) settingsOver(theirs, base, mine json.RawMessage) json.RawMessage {
	changed, inner := s.settingsDiff(base, mine)
	return state.ChangeSettings(theirs, changed, inner)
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
}

// resolve asks the server which of the open PATCHes it took, when there are some that failed without an
// answer. The question has a number like a PATCH, so one of them that is still on its way is refused when
// it arrives. The caller holds mu, which resolve lets go of while it waits.
func (s *Store) resolve() error {
	if !slices.ContainsFunc(s.open, func(f *flight) bool { return !f.flying }) {
		return nil
	}
	s.flights++
	n := s.flights
	s.mu.Unlock()
	taken, err := s.o.Transport.Patch(context.Background(), []byte("{}"), false, "", n)
	s.mu.Lock()
	if errors.Is(err, ErrLate) {
		// Leave sent a PATCH meanwhile, which came first. It has all that the open ones have, and its
		// answer says which of them the server took.
		s.catchUp(taken)
		s.dirty = true
		return nil
	}
	if err != nil {
		s.dirty = true
		return err
	}
	s.settle(taken)
	s.patchEnded(nil) // what was held for them is asked for
	return nil
}

// settle is for an answer of the server's that says which of the page's PATCHes it took. One that it took
// is what the server has from here on. One that it didn't take, it won't: the page's changes are still the
// difference to sent, and go with the next PATCH. One that the server doesn't know of, after it was started
// again without the file of its numbers, counts as not taken, and the page asks for the whole state: an
// edit that such a PATCH brought and that the page took back since is then back. The caller holds mu.
func (s *Store) settle(t state.Taken) {
	var open []*flight
	var gone []part
	for _, f := range s.open {
		took, known := t.Took(f.n)
		switch {
		case f.n > t.Top:
			open = append(open, f)
		case !known:
			s.wantAll = true
		case took:
			for _, id := range f.parts {
				if v, ok := f.at.of(id)[id.name]; ok {
					s.sent.of(id)[id.name] = v
				} else {
					delete(s.sent.of(id), id.name)
				}
			}
			i := slices.IndexFunc(t.Patches, func(p state.TakenPatch) bool { return p.N == f.n })
			if len(t.Patches[i].Made) > 0 {
				// The server had no layouts and kept its charts as one of its own making, of which the
				// page hears no event: the PATCH that caused it is the page's.
				for _, k := range []string{"layouts", "layoutId"} {
					if _, wanted := s.want[part{name: k}]; !wanted {
						s.want[part{name: k}] = OriginResync
					}
				}
			}
			for _, id := range t.Patches[i].Dropped {
				// The layout was deleted elsewhere before the PATCH came, and the server dropped the edit.
				p := part{layout: true, name: id}
				gone = append(gone, p)
				name, real := f.real[id]
				if now, ok := s.now.layouts[id]; ok && !real && !sameButOpened(f.at.layouts[id], now) {
					// The PATCH only opened it, and the page has edited it since. That edit goes with
					// the layout.
					name, real = layoutName(now), true
				}
				if real && !f.quiet[id] {
					s.spawn(func() { s.o.OnError(layoutDeleted{name}) })
					// Once, however many of the open PATCHes had an edit of it dropped.
					for _, o := range s.open {
						o.quiet[id] = true
					}
				}
			}
		}
	}
	s.open = open
	if len(gone) == 0 {
		return
	}
	// The page drops such a layout as it does when an answer of the server's doesn't have it, with whatever
	// it did to it since.
	want := map[part]string{}
	for _, p := range gone {
		if v, ok := s.now.layouts[p.name]; ok {
			s.sent.layouts[p.name] = v
		}
		if !s.isOpen(p) {
			want[p] = OriginResync
		}
	}
	s.take(false, want, parts{}, s.tick)
}

// catchUp is for a refusal that says which numbers the server has seen from this page. When they go beyond
// the ones that the page gave out, the page goes on after them: one number at a time, every try would be
// refused until it got there. The caller holds mu.
func (s *Store) catchUp(t state.Taken) {
	s.flights = max(s.flights, t.Top)
}

// fly sends a PATCH that begin made and waits for the answer. The caller holds mu, which fly lets go of
// while it waits.
func (s *Store) fly(f *flight) error {
	s.mu.Unlock()
	taken, err := s.o.Transport.Patch(context.Background(), f.body, f.keepalive, f.rev, f.n)
	s.mu.Lock()
	f.flying = false
	s.count(f, -1)
	switch {
	case err == nil:
		s.settle(taken)
	case errors.Is(err, ErrLate):
		// A later PATCH of the page's came first, which has all that this one has (see begin). Whether
		// the server took that one, its own answer says, and the next save sends what is left. Or the
		// browser sent this request twice, on a connection that was reset under it, and the server took
		// the first copy: the refusal is the second one's. The page can't tell the two apart, so the PATCH
		// stays open, and an answer of the server's says what became of it: the later PATCH's, or the one
		// to the next save's question (resolve).
		s.catchUp(taken)
		s.dirty = true
		err = nil
	case errors.Is(err, ErrDrawingsChanged) || errors.Is(err, ErrStaleLayout) || errors.Is(err, ErrRefused):
		// The server answered with a refusal: it took nothing.
		s.open = slices.DeleteFunc(s.open, func(o *flight) bool { return o == f })
		s.dirty = true
		if errors.Is(err, ErrStaleLayout) {
			// The server has layouts that the page hasn't heard of. With them the page sends its charts
			// in a layout, so it asks for everything now and doesn't wait for the event.
			s.wantAll = true
		}
	default:
		// No answer, or one that doesn't say: the PATCH stays open, and the next save asks.
		s.dirty = true
	}
	s.patchEnded(f.parts) // which asks for what is wanted
	return err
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

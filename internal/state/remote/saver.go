package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"tradecraft/internal/state"
)

// The server merges what it gets: a top-level key replaces the stored one, the drawings are merged symbol
// by symbol and the layouts id by id. A page sends only what changed in it, so it doesn't overwrite what
// another page or the desktop app changed: of the layouts, only the ones it changed, each whole. These are the rules of web/js/persist.js, whose names the fields and methods keep.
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
// which doesn't merge drawings by symbol, takes a list of drawings whatever it was made from, or would
// replace all the layouts by the ones it is sent.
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
	if !h.DrawingsBySymbol || !h.DrawingsRev || !h.LayoutsByID || h.DataDirID == "" {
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
	parts     []part // what the body has
	// was is what the server had of the symbols whose drawings the body has, as far as the page knew when
	// the PATCH was made: forget keeps it as their base.
	was map[string]json.RawMessage
	n   uint64 // which PATCH of the page it is
	rev string // of the server's drawings that the body's lists were made from, or empty: not asked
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
	if len(keys)+len(drawings)+len(layouts) == 0 {
		return nil
	}
	s.flights++
	f := &flight{was: map[string]json.RawMessage{}, n: s.flights}
	for k := range keys {
		f.parts = append(f.parts, part{name: k})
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
	for id := range layouts {
		f.parts = append(f.parts, part{layout: true, name: id})
	}
	if len(drawings) > 0 {
		keys["drawings"] = state.Join(drawings)
	}
	if len(layouts) > 0 {
		keys["layouts"] = state.Join(layouts)
	}
	f.body = state.Join(keys)
	f.keepalive = s.underway.keepaliveBytes+len(f.body) <= keepaliveBytes
	s.sent = s.now.clone()
	s.count(f, 1)
	return f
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
			delete(s.doubt, id)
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
		delete(s.flying, id)
		delete(s.carried, id)
		delete(s.twice, id)
		// Two at a time: the server may have taken the older value last. When one of them failed the part
		// is unknown already and is sent again (see forget). When all were answered with ok the server
		// knows which it has, and is asked.
		if was, known := s.sent.of(id)[id.name]; twice && !(known && len(was) == 0) {
			s.doubt[id] = texts
			if _, wanted := s.want[id.ask()]; !wanted {
				s.want[id.ask()] = OriginResync
			}
		}
	}
}

// fly sends a PATCH that begin made and waits for the answer. The caller holds mu, which fly lets go of
// while it waits.
func (s *Store) fly(f *flight) error {
	s.mu.Unlock()
	err := s.o.Transport.Patch(context.Background(), f.body, f.keepalive, f.rev)
	s.mu.Lock()
	if err != nil {
		refused := errors.Is(err, ErrDrawingsChanged) || errors.Is(err, ErrStaleLayout)
		s.forget(f, !refused)
		s.dirty = true
		if errors.Is(err, ErrStaleLayout) {
			// The server has layouts that the page hasn't heard of. With them the page sends its charts
			// in a layout, so it asks for everything now and doesn't wait for the event.
			s.wantAll = true
		}
	} else {
		// The server has the page's list, unless another PATCH with it failed meanwhile: then it has
		// this list or that one's.
		for _, id := range f.parts {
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
	for _, id := range f.parts {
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

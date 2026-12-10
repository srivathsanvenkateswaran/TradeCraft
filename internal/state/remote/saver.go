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

// The server merges what it gets: a top-level key replaces the stored one, and the drawings are merged
// symbol by symbol. A page sends only what changed in it, so it doesn't overwrite what another page or the
// desktop app changed. These are the rules of web/js/persist.js, whose names the fields and methods keep.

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
	dirty   bool // there may be changes that no PATCH has
	saving  bool
	failing bool          // the last save failed, and its changes still wait
	told    bool          // OnError was called for the changes that wait
	wait    time.Duration // before the next try, if one fails
	timer   timer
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
// and a symbol's drawings aren't there, which nil stands for.
func goneText(id part) json.RawMessage {
	if id.drawing {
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
// which doesn't merge drawings by symbol.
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
	if !h.DrawingsBySymbol || h.DataDirID == "" {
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
}

// send sends what the page has changed and waits for the answer. The caller holds mu, which send lets go
// of while it waits.
func (s *Store) send() error {
	f := s.begin()
	if f == nil {
		return nil
	}
	return s.fly(f)
}

// begin makes the PATCH for what the page has changed, and counts it as under way. nil when the page has
// what the server has. The caller holds mu, and calls fly.
func (s *Store) begin() *flight {
	s.dirty = false
	keys, drawings := changes(s.sent.keys, s.now.keys), changes(s.sent.drawings, s.now.drawings)
	if len(keys)+len(drawings) == 0 {
		return nil
	}
	s.flights++
	f := &flight{was: map[string]json.RawMessage{}, n: s.flights}
	for k := range keys {
		f.parts = append(f.parts, part{name: k})
	}
	for sym := range drawings {
		f.parts = append(f.parts, part{drawing: true, name: sym})
		switch was, known := s.sent.drawings[sym]; {
		case !known:
			f.was[sym] = json.RawMessage("[]")
		case len(was) > 0:
			f.was[sym] = was
		}
	}
	if len(drawings) > 0 {
		keys["drawings"] = state.Join(drawings)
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
			if _, wanted := s.want[id.key()]; !wanted {
				s.want[id.key()] = OriginResync
			}
		}
	}
}

// fly sends a PATCH that begin made and waits for the answer. The caller holds mu, which fly lets go of
// while it waits.
func (s *Store) fly(f *flight) error {
	s.mu.Unlock()
	err := s.o.Transport.Patch(context.Background(), f.body, f.keepalive)
	s.mu.Lock()
	if err != nil {
		s.forget(f)
		s.dirty = true
	} else {
		// The server has the page's list, unless another PATCH with it failed meanwhile.
		for _, id := range f.parts {
			if was, known := s.sent.drawings[id.name]; id.drawing && !(known && len(was) == 0) {
				delete(s.base, id.name)
				delete(s.baseAt, id.name)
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
// last time it knew.
func (s *Store) forget(f *flight) {
	for _, id := range f.parts {
		s.sent.of(id)[id.name] = json.RawMessage{}
		if was, ok := f.was[id.name]; ok && id.drawing && (s.base[id.name] == nil || f.n < s.baseAt[id.name]) {
			s.base[id.name], s.baseAt[id.name] = was, f.n
		}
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

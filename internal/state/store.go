package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// File is the state's name in the data folder.
const File = "state.json"

// WriteDelay is how long Update waits for more changes before it writes, the browser's 400 ms.
var WriteDelay = 400 * time.Millisecond

// retryDelay is the wait after a write in the background failed (a full disk, say).
const retryDelay = 10 * time.Second

var errClosed = errors.New("the state is closed: TradeCraft is stopping")

// Change is what a subscriber is told.
type Change struct {
	Origin string   // who changed it: "http" or "desktop"
	Keys   []string // the top-level keys that were set, sorted
}

// Store is the state in memory and the only writer of its file. One process has one Store per data
// folder. Its methods can be called from any goroutine, but not from inside a function given to View
// or Update.
type Store struct {
	file string

	writing sync.Mutex // held while the file is written, and taken before mu
	bad     []byte     // a file that Parse refused, until it is saved under another name

	mu    sync.Mutex
	state *State
	// parts is the JSON of state's top-level keys. The map and its values are never changed, only
	// replaced, so that the file can be put together without holding mu.
	parts   map[string]json.RawMessage
	changes uint64 // how often Update changed the state
	saved   uint64 // the value of changes that the file has
	timer   *time.Timer
	closed  bool
	subs    []*func(Change)
}

// Open reads the state of a data folder. No file is an empty state. So is a file that isn't a JSON
// object, and the store's first write first keeps that file as state.json.bad-<unix seconds>. Open
// writes nothing.
func Open(dataDir string) (*Store, error) {
	s := &Store{file: filepath.Join(dataDir, File)}
	b, err := os.ReadFile(s.file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if s.state, err = Parse(b); err != nil {
		s.state, s.bad = &State{}, b
	}
	s.parts, _ = encode(s.state)
	return s, nil
}

// View calls fn with the state. fn must not change the state, nor keep it or anything in it.
func (s *Store) View(fn func(*State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.state)
}

// Raw is the whole state as JSON.
func (s *Store) Raw() json.RawMessage {
	s.mu.Lock()
	parts := s.parts
	s.mu.Unlock()
	return join(parts)
}

// Patch sets top-level keys and writes the file before it returns. A key replaces the stored one,
// except drawings: an object there replaces the lists of the symbols it has, a symbol that is null is
// removed, and other symbols stay. When Patch returns an error it has changed nothing.
func (s *Store) Patch(origin string, patch map[string]json.RawMessage) error {
	for k, v := range patch {
		if !json.Valid(v) {
			return fmt.Errorf("%s isn't valid JSON", k)
		}
	}
	if err := s.patch(patch); err != nil {
		return err
	}
	s.tell(origin, slices.Sorted(maps.Keys(patch)))
	return nil
}

func (s *Store) patch(patch map[string]json.RawMessage) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	parts, changes, closed := s.parts, s.changes, s.closed
	s.mu.Unlock()
	if closed {
		return errClosed
	}
	if len(patch) == 0 {
		return nil
	}
	// Write first, without mu, so that a slow disk doesn't hold up View and Update. An Update that
	// comes in meanwhile isn't in this write; it has started its own timer.
	values, next := patched(parts, patch)
	if err := s.write(next); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.changes != changes {
		values, next = patched(s.parts, patch)
	}
	fields, extra := s.state.fields()
	for k, v := range values {
		setMember(fields, extra, k, v)
	}
	s.parts = next
	s.saved = changes
	return nil
}

// patched is the new values of the patch's keys, and parts with them.
func patched(parts, patch map[string]json.RawMessage) (values, next map[string]json.RawMessage) {
	values = make(map[string]json.RawMessage, len(patch))
	for k, v := range patch {
		if k == "drawings" {
			v = mergeDrawings(parts[k], v)
		}
		values[k] = bytes.Clone(v)
	}
	// Through a State, because parts has the JSON that the state writes: Update compares with it.
	st := &State{}
	fields, extra := st.fields()
	for k, v := range values {
		setMember(fields, extra, k, v)
	}
	written, _ := encode(st)
	next = maps.Clone(parts)
	maps.Copy(next, written)
	return values, next
}

// mergeDrawings works on JSON and not on State.Drawings, which is nil when one symbol's value is odd.
func mergeDrawings(stored, sent json.RawMessage) json.RawMessage {
	changes, _, ok := members(sent)
	if !ok {
		return sent
	}
	all := NewOrdered[json.RawMessage]()
	old, _, _ := members(stored) // none when the stored value isn't an object
	for _, m := range old {
		all.Set(m.key, m.value)
	}
	for _, m := range changes {
		if string(m.value) == "null" {
			all.Delete(m.key)
		} else {
			all.Set(m.key, m.value)
		}
	}
	return joinKeys(all.keys, all.vals)
}

// Update calls fn to change the state. The file follows within WriteDelay, written on another
// goroutine. fn must not keep the state or anything it put in it. After Close, Update does nothing.
func (s *Store) Update(origin string, fn func(*State)) {
	if keys := s.update(fn); len(keys) > 0 {
		s.tell(origin, keys)
	}
}

// update returns the top-level keys that fn changed, sorted.
func (s *Store) update(fn func(*State)) (keys []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	fn(s.state)
	parts, broken := encode(s.state)
	if len(broken) > 0 {
		// Broken raw JSON from fn would make every later write fail. Put back what was there.
		fields, extra := s.state.fields()
		for k, err := range broken {
			log.Printf("state: a change to %q is dropped: %v", k, err)
			setMember(fields, extra, k, bytes.Clone(s.parts[k]))
		}
		parts, _ = encode(s.state)
	}
	for k, v := range parts {
		if old, ok := s.parts[k]; !ok || !bytes.Equal(old, v) {
			keys = append(keys, k)
		}
	}
	for k := range s.parts {
		if _, ok := parts[k]; !ok {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	slices.Sort(keys)
	s.parts = parts
	s.changes++
	if s.timer == nil {
		s.timer = time.AfterFunc(WriteDelay, s.saveLater)
	}
	return keys
}

// Subscribe has fn called after every change, on the goroutine that made it, with no lock held.
func (s *Store) Subscribe(fn func(Change)) (cancel func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := &fn
	s.subs = append(slices.Clone(s.subs), sub)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.subs = slices.DeleteFunc(slices.Clone(s.subs), func(x *func(Change)) bool { return x == sub })
	}
}

func (s *Store) tell(origin string, keys []string) {
	if len(keys) == 0 {
		return
	}
	s.mu.Lock()
	subs := s.subs
	s.mu.Unlock()
	for _, fn := range subs {
		(*fn)(Change{Origin: origin, Keys: slices.Clone(keys)})
	}
}

// Flush writes now what Update left unwritten.
func (s *Store) Flush() error {
	s.writing.Lock()
	defer s.writing.Unlock()
	return s.save()
}

// Close is Flush, and after it the store writes nothing more. When it returns an error, calling it
// again tries again.
func (s *Store) Close() error {
	s.mu.Lock()
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
	}
	s.mu.Unlock()
	return s.Flush()
}

// saveLater runs when the timer ends.
func (s *Store) saveLater() {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	s.timer = nil // a change from here on needs a timer of its own
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return
	}
	err := s.save()
	if err == nil {
		return
	}
	log.Printf("couldn't save %s, trying again in %v: %v", s.file, retryDelay, err)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer == nil && !s.closed {
		s.timer = time.AfterFunc(retryDelay, s.saveLater)
	}
}

// save writes the state if the file doesn't have it. The caller holds writing.
func (s *Store) save() error {
	s.mu.Lock()
	parts, changes, saved := s.parts, s.changes, s.saved
	s.mu.Unlock()
	if changes == saved {
		return nil
	}
	if err := s.write(parts); err != nil {
		return err
	}
	s.mu.Lock()
	s.saved = changes
	s.mu.Unlock()
	return nil
}

// ---------- the file ----------

// write replaces the file. The caller holds writing.
func (s *Store) write(parts map[string]json.RawMessage) error {
	text, err := indent(join(parts))
	if err != nil {
		return err
	}
	if s.bad != nil {
		if err := keepBad(s.file, s.bad); err != nil {
			return fmt.Errorf("couldn't keep the unreadable %s: %w", File, err)
		}
		s.bad = nil
	}
	tmp := fmt.Sprintf("%s.%d.tmp", s.file, os.Getpid())
	if err := writeNew(tmp, text, os.O_TRUNC); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.file); err != nil {
		// Windows refuses to rename over a file another process has open; write in place. The temp
		// file goes only after that, so that there is a whole copy at any time.
		if err := os.WriteFile(s.file, text, 0o644); err != nil {
			return err
		}
		os.Remove(tmp)
	}
	return nil
}

// keepBad saves the bytes of an unreadable file next to it, under a name that is free.
func keepBad(file string, b []byte) error {
	for at := time.Now().Unix(); ; at++ {
		err := writeNew(fmt.Sprintf("%s.bad-%d", file, at), b, os.O_EXCL)
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
}

// writeNew writes a whole file, or leaves none.
func writeNew(name string, b []byte, flag int) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|flag, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		f.Sync() // so that a power cut after the rename can't leave an empty file; not every disk can
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// ---------- the state by top-level key ----------

// encode is the JSON of each top-level key, and the keys whose raw JSON is broken.
func encode(st *State) (parts map[string]json.RawMessage, broken map[string]error) {
	parts = map[string]json.RawMessage{}
	eachMember(st, func(key string, write func([]byte) ([]byte, error)) error {
		b, err := write(nil)
		if err != nil {
			if broken == nil {
				broken = map[string]error{}
			}
			broken[key] = err
			return nil
		}
		parts[key] = b
		return nil
	})
	return parts, broken
}

// join is the object with these members: the typed keys in State's order, then the others sorted.
func join(parts map[string]json.RawMessage) json.RawMessage {
	fields, _ := (&State{}).fields()
	keys := make([]string, 0, len(parts))
	for _, f := range fields {
		if _, ok := parts[f.key]; ok {
			keys = append(keys, f.key)
		}
	}
	typed := len(keys)
	for k := range parts {
		if !slices.Contains(keys[:typed], k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys[typed:])
	return joinKeys(keys, parts)
}

func joinKeys(keys []string, parts map[string]json.RawMessage) json.RawMessage {
	b := []byte{'{'}
	for _, k := range keys {
		b = append(appendKey(b, 1, k), parts[k]...)
	}
	return append(b, '}')
}

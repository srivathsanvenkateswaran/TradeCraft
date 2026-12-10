package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// File is the state's name in the data folder.
const File = "state.json"

// WriteDelay is how long Update waits for more changes before it writes, the browser's 400 ms.
var WriteDelay = 400 * time.Millisecond

// Variables for the tests.
var (
	retryDelay = 10 * time.Second // the wait after a write failed (a full disk, say)
	renameWait = 500 * time.Millisecond
	rename     = os.Rename
	syncFile   = (*os.File).Sync
)

var errClosed = errors.New("the state is closed: TradeCraft is stopping")

// ErrDrawingsChanged is PatchIf's error when the drawings aren't the ones its caller read.
var ErrDrawingsChanged = errors.New("the drawings changed since they were read")

// Change is what a subscriber is told.
type Change struct {
	Origin string   // who changed it: "desktop", "http", or "http:<id>" for a page that gave its id
	Keys   []string // the top-level keys whose values changed, sorted
}

// Store is the state in memory and the only writer of its file. One process has one Store per data
// folder. Its methods can be called from any goroutine, but not from inside a function given to View
// or Update.
type Store struct {
	file string

	writing sync.Mutex // held while the file is written, and taken before mu
	toKeep  [][]byte   // old states to save under another name before the next write
	kept    []byte     // the last one that was saved
	damaged bool       // the file has no whole state: it needs a write whether or not anything changed
	spare   []string   // temp files that the next good write makes useless. With damaged, one of them has the state

	mu    sync.Mutex
	state *State
	// parts is the JSON of state's top-level keys. The map and its values are never changed, only
	// replaced, so that the file can be put together without holding mu.
	parts map[string]json.RawMessage
	// replaced is the parts from before a change that lost a value that didn't fit its type, or nil.
	// They go to toKeep.
	replaced map[string]json.RawMessage
	changes  uint64 // how often Update changed the state
	saved    uint64 // the value of changes that the file has
	timer    *time.Timer
	closed   bool
	subs     []*func(Change)
	untold   []Change // the changes that the subscribers haven't heard of yet, oldest first
	telling  bool     // a goroutine is calling the subscribers
}

// Open reads the state of a data folder. No file is an empty state. When the file isn't a JSON object
// or is empty, and a temp file that an interrupted write left behind is whole, that is the state. Without
// one the state is empty. In both cases the store's first write first keeps the unreadable file as
// state.json.bad-<unix seconds>. Open logs that, and writes nothing.
func Open(dataDir string) (*Store, error) {
	s := &Store{file: filepath.Join(dataDir, File)}
	b, err := os.ReadFile(s.file)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return nil, err
	}
	s.spare = tempFiles(dataDir)
	s.state, err = parseFile(b)
	if err != nil {
		s.state, s.toKeep = &State{}, [][]byte{b}
	}
	if !missing && (err != nil || len(bytes.TrimSpace(b)) == 0) {
		from := "TradeCraft starts empty, without your charts, lists and drawings"
		if st := newestWhole(s.spare); st != nil {
			s.state, s.damaged = st, true
			from = "TradeCraft uses the copy that an interrupted save left"
		} else {
			s.spare = nil // don't remove what may be a part of the lost state
		}
		if err != nil {
			log.Printf("%s can't be used: %v. %s. The next save keeps the file as %s.bad-<time>", s.file, err, from, File)
		} else {
			log.Printf("%s is empty. %s", s.file, from)
		}
	}
	s.parts = partsOf(encode(s.state))
	return s, nil
}

// parseFile is Parse for a file's text, which is indented. The raw values of the state (unknown keys, an
// indicator's params) are kept without the file's spaces and line breaks, as a page sends them, so that
// the same value has the same bytes whichever of the two it came from.
func parseFile(b []byte) (*State, error) {
	var out bytes.Buffer
	if json.Compact(&out, bytes.TrimPrefix(b, []byte("\ufeff"))) == nil {
		b = out.Bytes()
	}
	return Parse(b)
}

// tempFiles is the temp files of the state, which only an interrupted write leaves behind.
func tempFiles(dataDir string) (files []string) {
	entries, _ := os.ReadDir(dataDir)
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, File+".") && strings.HasSuffix(n, ".tmp") && e.Type().IsRegular() {
			files = append(files, filepath.Join(dataDir, n))
		}
	}
	return files
}

// newestWhole is the state in the youngest of the files that has one, or nil.
func newestWhole(files []string) (st *State) {
	var at time.Time
	for _, name := range files {
		fi, err := os.Stat(name)
		if err != nil || (st != nil && !fi.ModTime().After(at)) {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil || len(bytes.TrimSpace(b)) == 0 {
			continue
		}
		if x, err := parseFile(b); err == nil {
			st, at = x, fi.ModTime()
		}
	}
	return st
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

// Pick is the object with those of the top-level keys that the state has, all as they were at one time.
func (s *Store) Pick(keys []string) json.RawMessage {
	s.mu.Lock()
	parts := s.parts
	s.mu.Unlock()
	picked := make(map[string]json.RawMessage, len(keys))
	for _, k := range keys {
		if v, ok := parts[k]; ok {
			picked[k] = v
		}
	}
	return join(picked)
}

// Get is the JSON of one top-level key, or nil when the state doesn't have it.
func (s *Store) Get(key string) json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return bytes.Clone(s.parts[key])
}

// Drawings is the JSON of the drawings, {} when the state has none, and their revision: a hash of
// that JSON as the store keeps it, which is the same for the same stored text in every process. The same
// lists spelled in another way, 1.50 for 1.5 in a key that TradeCraft doesn't know, have another one, which
// costs a caller of PatchIf one more read. See PatchIf.
func (s *Store) Drawings() (rev string, drawings json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drawings = bytes.Clone(s.parts["drawings"])
	if drawings == nil {
		drawings = json.RawMessage("{}")
	}
	return drawingsRev(s.parts["drawings"]), drawings
}

func drawingsRev(drawings json.RawMessage) string {
	sum := sha256.Sum256(drawings)
	return hex.EncodeToString(sum[:12])
}

// PatchIf is Patch for a caller that made its patch from the drawings it read with Drawings, a
// browser tab that merged its changes into them. With another revision than the one of the drawings
// now it returns ErrDrawingsChanged and changes nothing, so that a list can't replace one that its
// sender hasn't seen: the caller reads the drawings again. Without a revision it is Patch.
func (s *Store) PatchIf(origin string, patch map[string]json.RawMessage, drawingsRev string) error {
	for k, v := range patch {
		if !json.Valid(v) {
			return fmt.Errorf("%s isn't valid JSON", k)
		}
	}
	if err := s.patch(origin, patch, drawingsRev); err != nil {
		return err
	}
	s.tell()
	return nil
}

// Patch sets top-level keys and writes the file before it returns. A key replaces the stored one,
// except drawings: an object there replaces the lists of the symbols it has, a symbol that is null is
// removed, and other symbols stay. When Patch returns an error, the state is as it was, in memory and
// for whoever opens the folder next.
func (s *Store) Patch(origin string, patch map[string]json.RawMessage) error {
	return s.PatchIf(origin, patch, "")
}

// patch is PatchIf without telling the subscribers. rev is its revision, or empty.
func (s *Store) patch(origin string, patch map[string]json.RawMessage, rev string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	parts, changes, closed := s.parts, s.changes, s.closed
	odd := oddMembers(s.state)
	loses := s.replacesOdd(patch)
	s.mu.Unlock()
	if closed {
		return errClosed
	}
	if rev != "" && drawingsRev(parts["drawings"]) != rev {
		return ErrDrawingsChanged
	}
	if len(patch) == 0 {
		return nil
	}
	// Write first, without mu, so that a slow disk doesn't hold up View and Update. An Update that
	// comes in meanwhile isn't in this write; it has started its own timer.
	values, written := patched(parts["drawings"], patch)
	if loses || odd.lostIn(values, func(key string) bool { return patch[key] != nil }) {
		s.mu.Lock()
		if s.replaced == nil {
			s.replaced = parts
		}
		s.mu.Unlock()
	}
	if err := s.write(with(parts, written)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rev != "" && !bytes.Equal(s.parts["drawings"], parts["drawings"]) {
		// An Update changed the drawings during the write, so the patch was made from older ones after
		// all. The file has it by now: the state in memory, which doesn't, goes over it.
		return s.unwrite()
	}
	if patch["drawings"] != nil && !bytes.Equal(s.parts["drawings"], parts["drawings"]) {
		values, written = patched(s.parts["drawings"], patch)
	}
	for k := range patch {
		takeMember(s.state, values, k)
	}
	old := s.parts
	s.parts = with(s.parts, written)
	s.saved = changes
	s.changed(origin, old)
	return nil
}

// unwrite writes the state in memory over a refused patch that the file has, and returns
// ErrDrawingsChanged. The caller holds writing and mu, and an Update has set the timer, which writes
// the state if this write fails.
func (s *Store) unwrite() error {
	parts, changes := s.parts, s.changes
	s.mu.Unlock()
	err := s.write(parts)
	s.mu.Lock()
	if err == nil {
		s.saved = changes
	} else {
		log.Printf("couldn't write %s again after a refused change: %v", s.file, err)
	}
	return ErrDrawingsChanged
}

// replacesOdd reports whether patch has a fitting value for a top-level key whose stored value doesn't
// fit its type. The caller holds mu.
func (s *Store) replacesOdd(patch map[string]json.RawMessage) bool {
	fields, _ := (&State{}).fields()
	for _, f := range fields {
		if v, ok := patch[f.key]; ok && isOdd(s.state.Extra[f.key]) && f.read(v) {
			return true
		}
	}
	return false
}

// odds is the members of the watchlists and drawings that aren't lists.
type odds struct{ watchlists, drawings map[string]json.RawMessage }

func oddMembers(st *State) (o odds) {
	if st.Watchlists != nil {
		o.watchlists = maps.Clone(st.Watchlists.odd)
	}
	if st.Drawings != nil {
		o.drawings = maps.Clone(st.Drawings.odd)
	}
	return o
}

// lostIn reports whether st, the state after a change, has lost one of them. It looks only at the
// top-level keys that has names.
func (o odds) lostIn(st *State, has func(key string) bool) bool {
	return has("watchlists") && st.Watchlists.lost(o.watchlists) || has("drawings") && st.Drawings.lost(o.drawings)
}

// patched is a State with the new values of the patch's keys, and their JSON. drawings is the stored
// drawings.
func patched(drawings json.RawMessage, patch map[string]json.RawMessage) (*State, map[string]json.RawMessage) {
	st := &State{}
	st.merge(drawings, patch)
	return st, partsOf(encode(st))
}

// with is parts with those of more added or replaced.
func with(parts, more map[string]json.RawMessage) map[string]json.RawMessage {
	out := maps.Clone(parts)
	maps.Copy(out, more)
	return out
}

// mergeDrawings replaces the symbols that sent has in stored and removes those it has as null.
func mergeDrawings(stored, sent json.RawMessage) json.RawMessage {
	changes, ok := members(sent)
	if !ok {
		return sent
	}
	all := NewOrdered[json.RawMessage]()
	old, _ := members(stored) // none when the stored value isn't an object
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
	s.update(origin, fn)
	s.tell()
}

func (s *Store) update(origin string, fn func(*State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	odd := oddMembers(s.state)
	fn(s.state)
	written := encode(s.state)
	fields, extra := s.state.fields()
	replaced := odd.lostIn(s.state, func(string) bool { return true })
	for k, p := range written {
		switch {
		case p.err != nil:
			// Broken raw JSON from fn would make every later write fail. Put back what was there.
			log.Printf("state: a change to %q is dropped: %v", k, p.err)
			p = part{json: s.parts[k]}
			setMember(fields, extra, k, bytes.Clone(p.json))
			if written[k] = p; p.json == nil {
				delete(written, k)
			}
		case p.replaced:
			// Read the key again, without the old values that it replaced.
			replaced = true
			setMember(fields, extra, k, bytes.Clone(p.json))
		}
	}
	old := s.parts
	s.parts = partsOf(written)
	if !s.changed(origin, old) {
		return
	}
	if replaced && s.replaced == nil {
		s.replaced = old
	}
	s.changes++
	if s.timer == nil {
		s.timer = time.AfterFunc(WriteDelay, s.saveLater)
	}
}

// Subscribe has fn called after every change, in the order of the changes and one call at a time, with no
// lock held. The state has the change by then, and may have later ones. fn is called on the goroutine that
// made the change, before its Update or Patch returns, unless the subscribers are being called just then,
// by another goroutine or by this one from inside fn: then the change is told after the ones before it,
// and Update or Patch doesn't wait. A call under way when cancel is called goes on.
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

// changed puts the difference between old and the parts now in line for the subscribers, and reports
// whether there is one. The caller holds mu, and calls tell after it has let go of its locks.
func (s *Store) changed(origin string, old map[string]json.RawMessage) bool {
	var keys []string
	for k, v := range s.parts {
		if was, ok := old[k]; !ok || !bytes.Equal(was, v) {
			keys = append(keys, k)
		}
	}
	for k := range old {
		if _, ok := s.parts[k]; !ok {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return false
	}
	slices.Sort(keys)
	s.untold = append(s.untold, Change{Origin: origin, Keys: keys})
	return true
}

// tell calls the subscribers for the changes that are in line, unless another goroutine is at it.
func (s *Store) tell() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.telling {
		return
	}
	s.telling = true
	defer func() { s.telling = false }() // also when a subscriber panics
	for len(s.untold) > 0 {
		c := s.untold[0]
		s.untold = s.untold[1:]
		s.call(s.subs, c)
	}
}

// call calls subs without mu, which the caller holds.
func (s *Store) call(subs []*func(Change), c Change) {
	s.mu.Unlock()
	defer s.mu.Lock()
	for _, fn := range subs {
		(*fn)(Change{Origin: c.Origin, Keys: slices.Clone(c.Keys)})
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
	if err := s.save(); err != nil {
		log.Printf("couldn't save %s, trying again in %v: %v", s.file, retryDelay, err)
	}
}

// save writes the state if the file doesn't have it. The caller holds writing.
func (s *Store) save() error {
	s.mu.Lock()
	parts, changes, saved := s.parts, s.changes, s.saved
	s.mu.Unlock()
	if changes == saved && !s.damaged {
		return nil
	}
	err := s.write(parts)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.saved = changes
	}
	return err
}

// ---------- the file ----------

// write replaces the file with parts. When it fails, the file or a temp file still has what the file
// had, and the timer is set to write the state in memory if it has to be. The caller holds writing.
func (s *Store) write(parts map[string]json.RawMessage) error {
	err := s.tryWrite(parts)
	if err != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if (s.damaged || s.changes != s.saved) && s.timer == nil && !s.closed {
			s.timer = time.AfterFunc(retryDelay, s.saveLater)
		}
	}
	return err
}

func (s *Store) tryWrite(parts map[string]json.RawMessage) error {
	text, err := indent(join(parts))
	if err != nil {
		return err
	}
	if err := s.keepOld(); err != nil {
		return fmt.Errorf("couldn't keep a copy of the old %s: %w", File, err)
	}
	tmp := fmt.Sprintf("%s.%d.tmp", s.file, os.Getpid())
	if slices.Contains(s.spare, tmp) { // left by a process that had our pid, and maybe all there is
		tmp = fmt.Sprintf("%s.%d-%d.tmp", s.file, os.Getpid(), time.Now().UnixNano())
	}
	if err := writeNew(tmp, text, os.O_TRUNC); err != nil {
		return err
	}
	if err := renameSoon(tmp, s.file); err != nil {
		err := s.writeInPlace(text)
		os.Remove(tmp)
		if err != nil {
			return err
		}
	}
	s.damaged = false
	for _, name := range s.spare {
		os.Remove(name)
	}
	s.spare = nil
	return nil
}

// renameSoon renames, and tries again for a short while when that fails: Windows refuses to rename over
// a file that someone has open, and most have it open for a moment only.
func renameSoon(from, to string) error {
	for end := time.Now().Add(renameWait); ; time.Sleep(min(renameWait, 25*time.Millisecond)) {
		if err := rename(from, to); err == nil || !time.Now().Before(end) {
			return err
		}
	}
}

// writeInPlace overwrites the file, for when it can't be renamed over. It can fail halfway, so it first
// puts what the file has into a temp file, where Open finds it. The caller removes that after success.
func (s *Store) writeInPlace(text []byte) error {
	isNew := false
	if !s.damaged {
		old, err := os.ReadFile(s.file)
		isNew = errors.Is(err, fs.ErrNotExist)
		if err != nil && !isNew {
			return err
		}
		if !isNew {
			name := fmt.Sprintf("%s.%d.old.tmp", s.file, os.Getpid())
			if err := writeNew(name, old, os.O_TRUNC); err != nil {
				return err
			}
			s.spare = append(s.spare, name)
		}
	}
	f, err := os.OpenFile(s.file, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	s.damaged = true
	if err = writeAndClose(f, text, f.Truncate(0)); err == nil {
		return nil
	}
	// The file may have all of text, if only the sync or the close failed. Open would take that for the
	// state, so the file goes back to none, or is emptied, and Open takes the temp file.
	if isNew && os.Remove(s.file) == nil {
		s.damaged = false
	} else {
		os.Truncate(s.file, 0)
	}
	return err
}

// keepOld saves the states of toKeep and replaced next to the file.
func (s *Store) keepOld() error {
	s.mu.Lock()
	replaced := s.replaced
	s.replaced = nil
	s.mu.Unlock()
	if replaced != nil {
		text, err := indent(join(replaced))
		if err != nil {
			return err
		}
		// A change that fails and is tried again loses the same state every time.
		last := s.kept
		if n := len(s.toKeep); n > 0 {
			last = s.toKeep[n-1]
		}
		if !bytes.Equal(text, last) {
			s.toKeep = append(s.toKeep, text)
		}
	}
	for len(s.toKeep) > 0 {
		if err := keepBad(s.file, s.toKeep[0]); err != nil {
			return err
		}
		s.kept, s.toKeep = s.toKeep[0], s.toKeep[1:]
	}
	return nil
}

// keepBad saves b next to the file, under a name that is free.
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
	if err := writeAndClose(f, b, nil); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// writeAndClose writes b unless err is set, and waits until the disk has it.
func writeAndClose(f *os.File, b []byte, err error) error {
	if err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		// Some network and FUSE folders can't sync and say so, with EINVAL on Linux.
		if err = syncFile(f); errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.EINVAL) {
			err = nil
		}
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// ---------- the state by top-level key ----------

// A part is the JSON of one top-level key, with what its writer found.
type part struct {
	json     json.RawMessage
	replaced bool
	err      error
}

func encode(st *State) map[string]part {
	parts := map[string]part{}
	eachMember(st, func(key string, replaces bool, write func(*writer)) {
		w := &writer{replaced: replaces}
		write(w)
		parts[key] = part{w.b, w.replaced, w.err}
	})
	return parts
}

func partsOf(written map[string]part) map[string]json.RawMessage {
	parts := make(map[string]json.RawMessage, len(written))
	for k, p := range written {
		parts[k] = p.json
	}
	return parts
}

// Join is the object with these members: the typed keys in State's order, then the others sorted. The
// values must be JSON.
func Join(parts map[string]json.RawMessage) json.RawMessage { return join(parts) }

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
	w := &writer{b: []byte{'{'}}
	for _, k := range keys {
		w.key(1, k)
		w.b = append(w.b, parts[k]...)
	}
	return append(w.b, '}')
}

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
	// IDs has, when "layouts" is among the keys, the ids of the layouts that changed, were added or are
	// gone, sorted, under "layouts". A reader that has the other layouts needs to ask for these alone.
	IDs map[string][]string
}

// Store is the state in memory and the only writer of its file. One process has one Store per data
// folder. Its methods can be called from any goroutine, but not from inside a function given to View
// or Update.
type Store struct {
	file string

	writing sync.Mutex // held while the file is written, and taken before mu
	taken   *ledger    // the numbers of the patches that were taken, by sender (taken.go)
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
	// astray: the file's top-level charts weren't the mirror of its layouts when it was read (see
	// MirrorIsDerived). The first change derives the mirror over them, and keeps the state from before.
	astray  bool
	changes uint64 // how often Update changed the state
	saved   uint64 // the value of changes that the file has
	timer   *time.Timer
	closed  bool
	subs    []*func(Change)
	untold  []Change // the changes that the subscribers haven't heard of yet, oldest first
	telling bool     // a goroutine is calling the subscribers
}

// Open reads the state of a data folder. No file is an empty state. When the file isn't a JSON object
// or is empty, and a temp file that an interrupted write left behind is whole, that is the state. Without
// one the state is empty. In both cases the store's first write first keeps the unreadable file as
// state.json.bad-<unix seconds>. Open logs that, and writes nothing.
func Open(dataDir string) (*Store, error) {
	s := &Store{file: filepath.Join(dataDir, File), taken: readLedger(filepath.Join(dataDir, TakenFile))}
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
	if s.astray = !MirrorIsDerived(s.state); s.astray {
		log.Printf("%s has charts that aren't in its open layout, from a version that knew no layouts. The next save shows the layout's again and keeps the file as %s.bad-<time>", s.file, File)
	}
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
func (s *Store) Pick(keys []string) json.RawMessage { return s.PickLayouts(keys, nil) }

// PickLayouts is Pick with, under "layouts", only the layouts that have these ids. An id that the state
// doesn't have is left out. nil ids: all of them.
func (s *Store) PickLayouts(keys, ids []string) json.RawMessage {
	s.mu.Lock()
	parts := s.parts
	s.mu.Unlock()
	picked := make(map[string]json.RawMessage, len(keys))
	for _, k := range keys {
		if v, ok := parts[k]; ok {
			picked[k] = v
		}
	}
	if v, ok := picked["layouts"]; ok && ids != nil {
		if ms, ok := members(v); ok { // layouts that aren't an object go as they are
			some := NewOrdered[json.RawMessage]()
			for _, m := range ms {
				if slices.Contains(ids, m.key) {
					some.Set(m.key, m.value)
				}
			}
			picked["layouts"] = joinKeys(some.keys, some.vals)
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
	return s.PatchFromIf(origin, "", patch, drawingsRev)
}

// Patch sets top-level keys and writes the file before it returns. A patch that changes "paper" from
// another origin than PaperOrigin is ErrPaperNotOurs. A key replaces the stored one,
// except drawings and layouts: an object there replaces the lists of the symbols, or the layouts of the
// ids, that it has, a member that is null is removed, and the other members stay. On a state with layouts
// the mirror is derived again in the same change (DeriveMirror), and a patch of the mirror keys is
// ErrStaleLayout (see PatchFrom). A patch that gives a state its first layouts keeps the charts that the
// top-level keys had, as a layout (see resolve). When Patch returns an error, the state is as it was, in
// memory and for whoever opens the folder next.
func (s *Store) Patch(origin string, patch map[string]json.RawMessage) error {
	return s.PatchFromIf(origin, "", patch, "")
}

// PatchFrom is Patch from a writer that loaded the layout with this id, which today's browser version
// names in a header of its request; "" for none.
//
// That browser knows no layouts: it shows the top-level "layout", "panes" and "active", the mirror of the
// layout that was open when it loaded, and sends them back whole when its user changes a chart. By then
// another layout may be open. So on a state with layouts, a patch with those keys and without "layouts" is
// applied to the working copy of the sender's layout and to no other: its "layout" through GridOfBrowser,
// and the syncSymbol and syncCrosshair of its "settings" as that layout's sync. The mirror is then derived
// again, from the layout that is open. With no layout, or one the state doesn't have, such a patch is
// ErrStaleLayout and nothing is applied: nobody knows whose charts they are.
//
// A patch with "layouts" is from a writer that knows them. Its mirror keys count for nothing, and are
// derived. On a state without layouts PatchFrom is Patch, and so is a patch without the mirror keys.
func (s *Store) PatchFrom(origin, layout string, patch map[string]json.RawMessage) error {
	return s.PatchFromIf(origin, layout, patch, "")
}

// PatchFromIf is PatchFrom with PatchIf's revision of the drawings.
func (s *Store) PatchFromIf(origin, layout string, patch map[string]json.RawMessage, drawingsRev string) error {
	return s.PatchBy(Sender{Origin: origin, Layout: layout, DrawingsRev: drawingsRev}, patch)
}

// Sender is who sends a patch, and what it was made from.
type Sender struct {
	Origin      string // the Change.Origin of what the patch changes
	Layout      string // the id of the layout that the sender loaded (see PatchFrom), or ""
	DrawingsRev string // the revision of the drawings that the patch was made from (see PatchIf), or ""
	// OldCopy: the sender doesn't take in what others change, as today's browser version doesn't, which
	// reads the state once when its tab is loaded. A "settings" or "panes" that it sends whole is as old as
	// its tab, and the stored values of what that browser never edits stay (keptSettings, keptPaneFields).
	OldCopy bool
	// Client is the sender's id and Number the number that it gave this patch, for a page that numbers its
	// patches (see taken.go); "" and 0 for one that doesn't.
	Client string
	Number uint64
}

// PatchBy is Patch from this sender. Beside whole keys the patch can have "settingsChanged", "panesChanged"
// and "layoutsFrom", which say what changed in a key and are not stored (see keySettingsChanged).
func (s *Store) PatchBy(by Sender, patch map[string]json.RawMessage) error {
	_, err := s.PatchNumbered(by, patch)
	return err
}

// PatchNumbered is PatchBy, and what the store knows of the sender's patches afterwards, also with an
// error. A sender with a number has its patches taken in the order of their numbers (ErrLate), and its
// patch can have one body for each of its earlier patches that may have been taken, under "after". An
// empty patch with a number changes nothing and asks.
func (s *Store) PatchNumbered(by Sender, patch map[string]json.RawMessage) (Taken, error) {
	for k, v := range patch {
		if !json.Valid(v) {
			return Taken{}, fmt.Errorf("%s isn't valid JSON", k)
		}
	}
	if err := checkCases(by, patch); err != nil {
		return Taken{}, err
	}
	taken, err := s.patch(by, patch)
	if err == nil {
		s.tell()
	}
	return taken, err
}

// patch is PatchNumbered without telling the subscribers.
func (s *Store) patch(by Sender, patch map[string]json.RawMessage) (Taken, error) {
	s.writing.Lock()
	defer s.writing.Unlock()
	var sender *Taken
	if by.Client != "" && by.Number > 0 {
		var err error
		if sender, err = s.taken.seen(by.Client, by.Number); err != nil {
			return sender.clone(), err
		}
		patch = caseOf(patch, sender)
	}
	dropped, made, err := s.patchNow(by, patch)
	if sender != nil {
		if err == nil && len(patch) > 0 {
			sender.took(dropped, made)
		}
		s.taken.write(filepath.Join(filepath.Dir(s.file), TakenFile))
	}
	return sender.clone(), err
}

// patchNow applies a patch. dropped is the layouts whose edit it dropped, and made the ones that the store
// made by itself (TakenPatch). The caller holds writing.
func (s *Store) patchNow(by Sender, patch map[string]json.RawMessage) (dropped, made []string, err error) {
	origin, rev := by.Origin, by.DrawingsRev
	s.mu.Lock()
	parts, changes, closed := s.parts, s.changes, s.closed
	odd, oddKeys := oddMembers(s.state), s.oddKeys()
	s.mu.Unlock()
	if closed {
		return nil, nil, errClosed
	}
	if rev != "" && drawingsRev(parts["drawings"]) != rev {
		return nil, nil, ErrDrawingsChanged
	}
	if len(patch) == 0 {
		return nil, nil, nil
	}
	// The paper engine is the only writer of "paper". The account as it is passes, as a writer that carries
	// it along unchanged changes nothing. No Update can change it meanwhile (see update), and a Patch holds
	// writing.
	if sent, ok := patch["paper"]; ok && by.Origin != PaperOrigin && paperChanged(parts["paper"], sent) {
		return nil, nil, ErrPaperNotOurs
	}
	// Write first, without mu, so that a slow disk doesn't hold up View and Update. An Update that
	// comes in meanwhile isn't in this write; it has started its own timer.
	values, written, err := resolve(parts, by, patch)
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	if s.astray || replacesOdd(oddKeys, written) || odd.lostIn(values, func(key string) bool { return written[key] != nil }) ||
		dropsLayouts(parts, written) || gainsLayouts(parts, written) {
		if s.replaced == nil {
			s.replaced = parts
		}
		s.astray = false
	}
	s.mu.Unlock()
	if err := s.write(with(parts, written)); err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// stale is whether an Update changed the drawings since the patch's sender read them, so that the
	// patch was made from older ones after all. It is asked every time mu is taken again: the rounds
	// below let go of it.
	stale := func() bool { return rev != "" && !bytes.Equal(s.parts["drawings"], parts["drawings"]) }
	if stale() {
		// The file has the patch by now: the state in memory, which doesn't, goes over it.
		return nil, nil, s.unwrite(ErrDrawingsChanged)
	}
	// An Update may have changed something during the write. When that is one of the keys the patch was
	// made from, the patch is for the state as it is now: its drawings and layouts are merged into the ones
	// there are, and the mirror is of the layouts now. The file follows when that Update's timer ends.
	//
	// Merging a large layout takes long, and every frame of the desktop app waits for mu. So the patch is
	// made again without it, from the parts as they are, and taken when they are still those. An app that
	// changes them every time gets a few rounds; after that the patch is made with mu held, which no Update
	// can come between.
	from := parts
	for round := 1; !sameInputs(from, s.parts, patch); round++ {
		from = s.parts
		if round > patchRounds {
			if values, written, err = resolve(from, by, patch); err != nil {
				return nil, nil, s.unwrite(err)
			}
			break
		}
		s.mu.Unlock()
		values, written, err = resolve(from, by, patch)
		madeAgain()
		s.mu.Lock()
		if err != nil {
			return nil, nil, s.unwrite(err) // the sender's layout is gone since
		}
		if stale() {
			return nil, nil, s.unwrite(ErrDrawingsChanged)
		}
	}
	dropped, made = droppedLayouts(from, patch), madeLayouts(from, patch, written)
	for k := range written {
		takeMember(s.state, values, k)
	}
	old := s.parts
	s.parts = with(s.parts, written)
	s.saved = changes
	s.changed(origin, old)
	return dropped, made, nil
}

// madeAgain is called when a patch has been made again without the store's lock, for a test.
var madeAgain = func() {}

// patchRounds is how often a patch is made again without the store's lock when the keys it was made from
// changed meanwhile.
const patchRounds = 3

// sameInputs reports whether a patch made from the parts a is the one that would be made from the parts b:
// they have the same text for every key that resolve reads, the patch's own and the ones the mirror is made
// from.
func sameInputs(a, b map[string]json.RawMessage, patch map[string]json.RawMessage) bool {
	same := func(k string) bool {
		x, okX := a[k]
		y, okY := b[k]
		return okX == okY && bytes.Equal(x, y)
	}
	for k := range patch {
		switch k {
		case keySettingsChanged, keySettingsKeysChanged:
			k = "settings"
		case keyPanesChanged:
			k = "panes"
		case keyLayoutsFrom:
			k = "layouts"
		case keyListsChanged:
			if slices.ContainsFunc(listKeys, func(k string) bool { return !same(k) }) {
				return false
			}
			continue
		}
		if !same(k) {
			return false
		}
	}
	return !slices.ContainsFunc(mirrorInputs, func(k string) bool { return !same(k) })
}

// unwrite writes the state in memory over a refused patch that the file has, and returns why it was
// refused. The caller holds writing and mu, and an Update has set the timer, which writes the state if
// this write fails.
func (s *Store) unwrite(why error) error {
	parts, changes := s.parts, s.changes
	s.mu.Unlock()
	err := s.write(parts)
	s.mu.Lock()
	if err == nil {
		s.saved = changes
	} else {
		log.Printf("couldn't write %s again after a refused change: %v", s.file, err)
	}
	return why
}

// dropsLayouts reports whether written puts something that isn't an object, null say, in the place of
// layouts that the state has: every layout is gone then. Only a patch can, from a program that isn't
// TradeCraft's, and the state from before it is kept beside the file like one with a value that was lost.
func dropsLayouts(parts, written map[string]json.RawMessage) bool {
	v, ok := written["layouts"]
	if !ok || v == nil {
		return false
	}
	_, object := members(v)
	had, _ := members(parts["layouts"])
	return !object && len(had) > 0
}

// gainsLayouts reports whether written gives its first layouts to a state that keeps charts in its
// top-level keys. Those keys are the mirror from here on. Their charts are in a layout by then, the one the
// writer made of them or the one resolve did, and the state from before is kept beside the file all the
// same: it is the last one that a version from before layouts reads as it was left.
func gainsLayouts(parts, written map[string]json.RawMessage) bool {
	had, _ := members(parts["layouts"])
	got, _ := members(written["layouts"])
	charts := slices.ContainsFunc(mirrorKeys, func(k string) bool { return parts[k] != nil })
	return len(had) == 0 && len(got) > 0 && charts
}

// oddKeys is the top-level keys with a field whose stored value doesn't fit its type. The caller holds mu.
func (s *Store) oddKeys() (keys []string) {
	fields, _ := s.state.fields()
	for _, f := range fields {
		if isOdd(s.state.Extra[f.key]) {
			keys = append(keys, f.key)
		}
	}
	return keys
}

// replacesOdd reports whether written has a fitting value for one of these keys, whose stored value
// doesn't fit its type.
func replacesOdd(oddKeys []string, written map[string]json.RawMessage) bool {
	fields, _ := (&State{}).fields()
	for _, f := range fields {
		if v := written[f.key]; v != nil && slices.Contains(oddKeys, f.key) && f.read(v) {
			return true
		}
	}
	return false
}

// odds is the members of the watchlists, drawings and layouts that aren't what a member of theirs is.
type odds struct{ watchlists, drawings, layouts map[string]json.RawMessage }

func oddMembers(st *State) (o odds) {
	if st.Watchlists != nil {
		o.watchlists = maps.Clone(st.Watchlists.odd)
	}
	if st.Drawings != nil {
		o.drawings = maps.Clone(st.Drawings.odd)
	}
	if st.Layouts != nil {
		o.layouts = maps.Clone(st.Layouts.odd)
	}
	return o
}

// lostIn reports whether st, the state after a change, has lost one of them. It looks only at the
// top-level keys that has names.
func (o odds) lostIn(st *State, has func(key string) bool) bool {
	return has("watchlists") && st.Watchlists.lost(o.watchlists) || has("drawings") && st.Drawings.lost(o.drawings) ||
		has("layouts") && st.Layouts.lost(o.layouts)
}

// mirrorInputs are the top-level keys that the mirror is made from, and those it is.
var mirrorInputs = append([]string{"layouts", "layoutId", "settings"}, mirrorKeys...)

// resolve is what a patch from a writer that loaded layout does to a state with these parts (see
// PatchFrom): a State that has the new values of the keys that change, and their JSON, nil for a key that
// goes. Beside the patch's own keys these are, on a state with layouts, the sender's layout and whatever
// of the mirror is another afterwards.
//
// A patch that gives a state its first layouts doesn't lose the charts that the top-level keys had: unless
// its layoutId names one of the layouts, as the app's own migration does, they become a layout of their
// own, which is the open one (adoptCharts).
func resolve(parts map[string]json.RawMessage, by Sender, patch map[string]json.RawMessage) (*State, map[string]json.RawMessage, error) {
	st := &State{}
	layout := by.Layout
	_, sent := patch["layouts"]
	mirrored := parts["layouts"] != nil || sent
	if mirrored {
		fields, extra := st.fields()
		for _, k := range mirrorInputs {
			if v, ok := parts[k]; ok {
				setMember(fields, extra, k, bytes.Clone(v))
			}
		}
	}
	// The charts of a state without layouts, which this patch may give its first ones.
	had := st.HasLayouts()
	charts, adopt := Layout{}, false
	if !had && sent {
		charts, adopt = ChartsLayout(st, NowMS())
	}
	// p is the patch as whole keys: the settings with what changed in them, and what an old copy must not
	// take back put back (see keptSettings).
	p := maps.Clone(patch)
	delete(p, keySettingsChanged)
	delete(p, keySettingsKeysChanged)
	delete(p, keyPanesChanged)
	delete(p, keyListsChanged)
	if _, lists, ok := objectOf(patch[keyListsChanged]); ok {
		for _, k := range listKeys {
			changed, ok := lists[k]
			if !ok {
				continue
			}
			cur, whole := p[k]
			if !whole {
				cur = parts[k]
			}
			if now := changeLists(cur, changed); now != nil {
				p[k] = now
			}
		}
	}
	settings, whole := p["settings"]
	if whole && by.OldCopy {
		settings = keepMembers(settings, parts["settings"], keptSettings)
		p["settings"] = settings
	}
	changed, keys := patch[keySettingsChanged], patch[keySettingsKeysChanged]
	if changed != nil || keys != nil {
		if !whole {
			settings = parts["settings"]
		}
		if now := changeSettings(settings, changed, keys); now != nil {
			p["settings"] = now
		}
	}
	// What goes into the sender's layout instead of the top level.
	browser := map[string]json.RawMessage{}
	for _, k := range append([]string{keyPanesChanged}, mirrorKeys...) {
		if v, ok := patch[k]; ok {
			browser[k] = v
		}
	}
	switch {
	case had && !sent:
		_, has := st.Layouts.Get(layout)
		if len(browser) > 0 && (layout == "" || !has) {
			return nil, nil, ErrStaleLayout
		}
		if changed, ok := patch[keyPanesChanged]; ok {
			l, _ := st.Layouts.Get(layout)
			count := len(l.Working().Panes)
			if list, ok := elements(patch["panes"]); ok {
				count = max(count, len(list))
			}
			if stalePanes(count, changed) {
				return nil, nil, ErrStaleLayout
			}
		}
		if layout != "" && has {
			// Its two sync switches are its layout's: the ones it changed, or of whole settings the ones
			// that differ from the layout's.
			if v, ok := patch[keySettingsChanged]; ok {
				browser["settings"] = v
			} else if v, ok := patch["settings"]; ok {
				browser["settings"] = v
			}
		}
		for _, k := range mirrorKeys {
			delete(p, k)
		}
	case !had && !sent && len(browser) > 0 && layout != "":
		// The sender loaded a layout, and the state has none any more: the last one was deleted, and the
		// charts that stayed in the top-level keys aren't the sender's.
		return nil, nil, ErrStaleLayout
	default:
		// The charts are the top-level ones, or the patch has layouts and the mirror is derived from those.
		panes, whole := p["panes"]
		if whole && by.OldCopy {
			panes = keepPaneFields(panes, parts["panes"])
			p["panes"] = panes
		}
		if changed, ok := patch[keyPanesChanged]; ok {
			if !whole {
				panes = parts["panes"]
			}
			if list, _ := elements(panes); stalePanes(len(list), changed) {
				return nil, nil, ErrStaleLayout
			}
			if now := changePanes(panes, changed); now != nil {
				p["panes"] = now
			}
		}
		clear(browser)
	}
	st.merge(func(key string) json.RawMessage { return parts[key] }, p)
	if adopt && st.HasLayouts() {
		adoptCharts(st, charts)
	}
	if len(browser) > 0 {
		autosave := st.Settings == nil || st.Settings.Autosave == nil || *st.Settings.Autosave
		if l, ok := st.Layouts.Get(layout); ok && applyBrowser(&l, browser, autosave, by.OldCopy) {
			st.Layouts.Set(layout, l)
		}
	}
	if mirrored {
		DeriveMirror(st)
	}
	encoded := encode(st)
	fields, extra := st.fields()
	for k, e := range encoded {
		if e.replaced {
			// Read the key again, without the value that didn't fit and that the mirror replaced.
			setMember(fields, extra, k, bytes.Clone(e.json))
		}
	}
	now := partsOf(encoded)
	written := map[string]json.RawMessage{}
	for k := range p {
		if k != keyLayoutsFrom {
			written[k] = now[k]
		}
	}
	if mirrored {
		for _, k := range mirrorInputs {
			v, ok := now[k]
			if was, had := parts[k]; ok != had || !bytes.Equal(v, was) {
				written[k] = v // nil when the key goes
			}
		}
	}
	return st, written, nil
}

// with is parts with those of more added or replaced, and without those that more has as nil.
func with(parts, more map[string]json.RawMessage) map[string]json.RawMessage {
	out := maps.Clone(parts)
	for k, v := range more {
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}

// mergeByKey replaces the members that sent has in stored and removes those it has as null: a symbol's
// drawings, a layout.
func mergeByKey(stored, sent json.RawMessage) json.RawMessage {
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
//
// On a state with layouts fn edits a layout, or the top-level "layout", "panes" and "active" and the
// settings' two sync switches as on a state without: the store puts what fn changed there into the layout
// that was open, and derives the mirror (SettleMirror). A change to "paper" from another origin than
// PaperOrigin is logged and dropped, and the rest of the change stays.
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
	open, had := s.state.OpenLayoutID()
	fn(s.state)
	// The mirror of the open layout, in the same change, after what fn changed at the top level is in
	// the layout that was open.
	SettleMirror(s.state, open, had, func(key string) json.RawMessage { return s.parts[key] })
	written := encode(s.state)
	fields, extra := s.state.fields()
	replaced := odd.lostIn(s.state, func(string) bool { return true })
	if p := written["paper"]; p.err == nil && origin != PaperOrigin && paperChanged(s.parts["paper"], p.json) {
		// Only the paper engine writes "paper" (see patchNow). Put back what was there; the rest of the
		// change stays.
		log.Printf("state: a change to \"paper\" from %q is dropped: %v", origin, ErrPaperNotOurs)
		setMember(fields, extra, "paper", bytes.Clone(s.parts["paper"]))
		if written["paper"] = (part{json: s.parts["paper"]}); s.parts["paper"] == nil {
			delete(written, "paper")
		}
	}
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
	if (replaced || s.astray) && s.replaced == nil {
		s.replaced = old
	}
	s.astray = false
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
	c := Change{Origin: origin, Keys: keys}
	if slices.Contains(keys, "layouts") {
		c.IDs = map[string][]string{"layouts": changedMembers(old["layouts"], s.parts["layouts"])}
	}
	s.untold = append(s.untold, c)
	return true
}

// changedMembers is the names of the members that two objects don't have alike, sorted. A value that
// isn't an object has none.
func changedMembers(old, now json.RawMessage) []string {
	was := map[string]json.RawMessage{}
	before, _ := members(old)
	for _, m := range before {
		was[m.key] = m.value
	}
	names := []string{}
	after, _ := members(now)
	for _, m := range after {
		if v, ok := was[m.key]; !ok || !bytes.Equal(v, m.value) {
			names = append(names, m.key)
		}
		delete(was, m.key)
	}
	names = slices.AppendSeq(names, maps.Keys(was))
	slices.Sort(names)
	return names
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
		(*fn)(c.Clone())
	}
}

// Clone is a copy of c that shares nothing with it.
func (c Change) Clone() Change {
	out := Change{Origin: c.Origin, Keys: slices.Clone(c.Keys)}
	if c.IDs != nil {
		out.IDs = make(map[string][]string, len(c.IDs))
		for k, ids := range c.IDs {
			out.IDs[k] = slices.Clone(ids)
		}
	}
	return out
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
	f, err := os.OpenFile(s.file, os.O_WRONLY|os.O_CREATE, 0o600)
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
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|flag, 0o600)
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

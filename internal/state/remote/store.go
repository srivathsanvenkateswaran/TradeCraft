// Package remote is the saved state in a page: a copy of what the server has, which sends the server
// what the page changes and takes in what was changed elsewhere. It is plain Go and knows no browser: the
// page gives it a Transport (internal/webclient) and tells it of the server's "state" events.
//
// saver.go has the rules for sending, which are those of web/js/persist.js. This file has the copy, its
// subscribers, and the changes from elsewhere.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/state"
)

// Health is the part of the server's /api/health that says whose state it has.
type Health struct {
	DataDirID        string `json:"dataDirId"`
	DataDir          string `json:"dataDir"`
	DrawingsBySymbol bool   `json:"drawingsBySymbol"`
	DrawingsRev      bool   `json:"drawingsRev"` // PATCH /api/state takes ?drawingsRev=
	LayoutsByID      bool   `json:"layoutsById"` // PATCH /api/state merges "layouts" by id
	// PATCH /api/state merges a layout that comes with "layoutsFrom" into the one it has. A server from
	// before that would store "layoutsFrom" as a key of the state, and replace the layout.
	StateChanges bool `json:"stateChanges"`
	// PATCH /api/state?n= takes a page's patches in the order of their numbers and answers which it took.
	PatchNumbers bool `json:"patchNumbers"`
	// Notifies is that the host's desktop process tells about alert fires and paper executions itself
	// (stage 4): a page on that machine then shows no notification and plays no sound for them.
	Notifies bool `json:"notifies"`
}

// Taken is what the server knows of the page's patches (state.Taken).
type Taken = state.Taken

// ErrDrawingsChanged is in the error of a Transport's Patch that the server refused, with 409, because
// its drawings no longer have the revision that came with the PATCH. The server changed nothing.
var ErrDrawingsChanged = errors.New("the drawings changed on the server while they were saved")

// ErrStaleLayout is in the error of a Transport's Patch that the server refused, with 409, because it had
// the top-level "layout", "panes" or "active" and the server keeps its charts in layouts, which the page
// hadn't heard of when it made the PATCH. The server changed nothing.
var ErrStaleLayout = errors.New("the server keeps its charts in layouts now")

// ErrLate is in the error of a Transport's Patch that the server refused because it had already seen the
// PATCH's number from this page or a higher one. The refusal changed nothing. A later request of the page's
// came first, which had all of this one, or this one came twice, and the server may have taken its first
// copy. With the error Patch still answers what the server knows of the page's PATCHes, when the refusal
// says.
var ErrLate = errors.New("a later change of this page came first")

// ErrRefused is in the error of a Transport's Patch that the server answered with a status from 400 to 499:
// it has read the PATCH, or as much as it wanted of it, and changed nothing. After any other failure the
// PATCH may have arrived all the same.
var ErrRefused = errors.New("the server refused the change")

// ErrLayoutDeleted is in what OnError is told when the page's edit of a layout was dropped because the
// layout was deleted elsewhere meanwhile: a deleted layout stays deleted. The error's text names the layout,
// which need not be the one that the page shows, and is for the user as it is. Nothing is tried again. An
// edit that was no more than opening the layout is dropped without a word.
var ErrLayoutDeleted = errors.New("A layout was deleted in another window, so the change to it wasn't saved.")

// layoutDeleted is ErrLayoutDeleted for the layout with this name.
type layoutDeleted struct{ name string }

func (e layoutDeleted) Error() string {
	if e.name == "" {
		return ErrLayoutDeleted.Error()
	}
	return `The layout "` + e.name + `" was deleted in another window, so the change to it wasn't saved.`
}

func (e layoutDeleted) Is(target error) bool { return target == ErrLayoutDeleted }

// ErrChartsDropped is what OnError is told when the page's unsent edit of the charts was dropped: the
// charts were moved into layouts elsewhere meanwhile, and none of those can be shown to be made of the
// charts that the edit was of. Its text is for the user as it is. Nothing is tried again.
var ErrChartsDropped = errors.New("The charts were moved into layouts in another window, so the last change to them wasn't saved.")

// Transport is what a page's state asks the server. *webclient.Client is one. The store calls it from
// goroutines of its own, several at a time.
type Transport interface {
	Health(ctx context.Context) (Health, error)
	// State is the object with these top-level keys, without those the server doesn't have. nil keys: all
	// of it. With layouts, its "layouts" has only those with these ids, without the ones the server doesn't
	// have; nil: all of them.
	State(ctx context.Context, keys, layouts []string) ([]byte, error)
	// Drawings is GET /api/state/drawings: the server's drawings by symbol, and their revision.
	Drawings(ctx context.Context) (rev string, drawings []byte, err error)
	// Patch sends a body for PATCH /api/state. With keepalive the browser finishes the request after the
	// page is gone. With drawingsRev the server takes it only while its drawings have that revision; the
	// error of its refusal is, or wraps, ErrDrawingsChanged. n is the page's number for the patch, and the
	// answer says which of the page's patches the server took. An empty object as the patch only asks that.
	Patch(ctx context.Context, patch []byte, keepalive bool, drawingsRev string, n uint64) (Taken, error)
}

// Options is what Open needs. Only Transport must be set.
type Options struct {
	Transport Transport
	// After calls f once, d from now, unless stop was called first. It must not call f before it returns.
	// nil is time.AfterFunc.
	After func(d time.Duration, f func()) (stop func())
	// OnError is called when a save failed, once for the edits made since the last time, and when a Resync
	// found that the server isn't the page's any more (OtherServer).
	OnError  func(err error)
	Delay    time.Duration // 400 ms when 0: the pause after an edit
	Retry    time.Duration // 5 s when 0: before the first new try
	MaxRetry time.Duration // 60 s when 0
}

// OriginResync is the Change.Origin of what Resync found: nobody knows who changed it.
const OriginResync = "resync"

// StaleAfter is how long a page may have been away before Returned asks for the whole state. The server
// writes to an open stream every 25 s, but as a comment, which a page doesn't see: a page can't tell a
// quiet stream from a dead one.
const StaleAfter = 30 * time.Second

// Store is the state in a page. Its methods may be called from any goroutine, but not from inside a
// function given to View or Update. None of them waits for the server.
type Store struct {
	o         Options
	loadErr   error
	dataDirID string
	dataDir   string
	track     tracker // the tests'

	mu    sync.Mutex
	state *state.State
	now   parts // state's JSON. Its maps are replaced, never changed

	saver   // saver.go
	fetcher // below

	subs    []*func(state.Change)
	untold  []state.Change // the changes that the subscribers haven't heard of yet, oldest first
	telling bool           // a goroutine is calling the subscribers
}

// tracker hears of the store's goroutines, so that a test can wait until they have nothing left to do.
type tracker interface {
	started()
	ended()
}

// parts is a state's JSON: by top-level key without "drawings" and "layouts", the drawings' by symbol, and
// the layouts' by id.
type parts struct{ keys, drawings, layouts map[string]json.RawMessage }

// A part is one top-level key, one symbol's drawings, or one layout. They are what is compared, sent and
// taken in. A layout goes with the copy it is an edit of, and is merged into the server's (see saver.go).
type part struct {
	drawing, layout bool
	name            string
}

// key is the top-level key that the part is, or is in.
func (p part) key() string {
	switch {
	case p.drawing:
		return "drawings"
	case p.layout:
		return "layouts"
	}
	return p.name
}

// ask is what the server is asked for to learn what it has of the part: the part itself, or for a
// symbol's drawings all the drawings, which the server gives only whole.
func (p part) ask() part {
	if p.drawing {
		return part{name: "drawings"}
	}
	return p
}

// of is the map that has the part.
func (p parts) of(id part) map[string]json.RawMessage {
	switch {
	case id.drawing:
		return p.drawings
	case id.layout:
		return p.layouts
	}
	return p.keys
}

func (p parts) clone() parts {
	return parts{maps.Clone(p.keys), maps.Clone(p.drawings), maps.Clone(p.layouts)}
}

// settled is partsOf for a state that was just edited (see state.Settle).
func settled(st *state.State) (parts, error) {
	keys, keyed, err := st.Settle()
	return parts{keys, keyed["drawings"], keyed["layouts"]}, err
}

func partsOf(st *state.State) (parts, error) {
	keys, keyed, err := st.Parts()
	return parts{keys, keyed["drawings"], keyed["layouts"]}, err
}

func sameTexts(a, b map[string]json.RawMessage) bool {
	return maps.EqualFunc(a, b, func(x, y json.RawMessage) bool { return bytes.Equal(x, y) })
}

// changeOf is what the subscribers are told when a became b: the top-level keys whose JSON differs, and
// the ids of the layouts that do.
func changeOf(origin string, a, b parts) state.Change {
	c := state.Change{Origin: origin, Keys: changedKeys(a, b)}
	if !sameTexts(a.layouts, b.layouts) {
		ids := []string{}
		for id, v := range b.layouts {
			if was, ok := a.layouts[id]; !ok || !bytes.Equal(was, v) {
				ids = append(ids, id)
			}
		}
		for id := range a.layouts {
			if _, ok := b.layouts[id]; !ok {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		c.IDs = map[string][]string{"layouts": ids}
	}
	return c
}

// changedKeys is the top-level keys whose JSON differs between a and b, sorted.
func changedKeys(a, b parts) (keys []string) {
	for k, v := range b.keys {
		if was, ok := a.keys[k]; !ok || !bytes.Equal(was, v) {
			keys = append(keys, k)
		}
	}
	for k := range a.keys {
		if _, ok := b.keys[k]; !ok {
			keys = append(keys, k)
		}
	}
	if !sameTexts(a.drawings, b.drawings) {
		keys = append(keys, "drawings")
	}
	if !sameTexts(a.layouts, b.layouts) {
		keys = append(keys, "layouts")
	}
	slices.Sort(keys)
	return keys
}

// Open asks the server for its health and the state. When either fails the store holds an empty state,
// LoadErr says why, and nothing is ever sent from it: what the page shows then are defaults, which must
// not replace what the server has. Open waits for the two answers; ctx is for them alone.
func Open(ctx context.Context, o Options) *Store {
	if o.After == nil {
		o.After = func(d time.Duration, f func()) func() {
			t := time.AfterFunc(d, f)
			return func() { t.Stop() }
		}
	}
	if o.OnError == nil {
		o.OnError = func(error) {}
	}
	if o.Delay == 0 {
		o.Delay = 400 * time.Millisecond
	}
	if o.Retry == 0 {
		o.Retry = 5 * time.Second
	}
	if o.MaxRetry == 0 {
		o.MaxRetry = 60 * time.Second
	}
	s := &Store{o: o, state: &state.State{}}
	st, h, err := load(ctx, o.Transport)
	if err == nil {
		s.now, err = partsOf(st) // no error: Parse left only valid JSON
	}
	if err != nil {
		s.loadErr = err
		s.now, _ = partsOf(s.state)
	} else {
		s.state, s.dataDirID, s.dataDir = st, h.DataDirID, h.DataDir
	}
	s.saver = saver{sent: s.now.clone(), wait: o.Retry}
	s.fetcher = fetcher{want: map[part]string{}, held: map[part]string{}, ended: map[part]uint64{}, pause: o.Retry}
	return s
}

func load(ctx context.Context, t Transport) (*state.State, Health, error) {
	h, err := t.Health(ctx)
	if err != nil {
		return nil, h, err
	}
	body, err := t.State(ctx, nil, nil)
	if err != nil {
		return nil, h, err
	}
	st, err := state.Parse(body)
	return st, h, err
}

// LoadErr is why the state didn't load, or nil. With an error the store never sends or fetches anything.
func (s *Store) LoadErr() error { return s.loadErr }

// DataDir is the server's data folder, for the Settings dialog. Empty when the state didn't load.
func (s *Store) DataDir() string { return s.dataDir }

// View calls fn with the state, which fn must not change or keep.
func (s *Store) View(fn func(*state.State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.state)
}

// Update calls fn to change the state. What changed is sent to the server a moment later; Update doesn't
// wait for that. fn must not keep the state or anything it put in it. When fn leaves a raw value that
// isn't JSON, the state goes back to what it was before fn and OnError says so.
//
// On a state with layouts the top-level "layout", "panes" and "active" are the mirror of the open layout,
// which the store derives after fn as the server does, so that View agrees with the server's. They are
// never sent: the layouts go by id. fn changes a layout, or the top-level keys as on a state without
// layouts, and then the store puts that change into the layout that was open (state.SettleMirror).
func (s *Store) Update(origin string, fn func(*state.State)) {
	if err := s.update(origin, fn); err != nil {
		s.o.OnError(err)
	}
	s.tell()
}

func (s *Store) update(origin string, fn func(*state.State)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	open, had := s.state.OpenLayoutID()
	fn(s.state)
	state.SettleMirror(s.state, open, had, func(key string) json.RawMessage { return s.now.keys[key] })
	now, err := settled(s.state)
	if err != nil {
		s.state = restored(s.now)
		return fmt.Errorf("a change can't be saved and is undone: %w", err)
	}
	c := changeOf(origin, s.now, now)
	s.now = now
	s.mirrorIsSent()
	if len(c.Keys) == 0 {
		return nil
	}
	s.untold = append(s.untold, c)
	if s.loadErr == nil {
		s.changed()
	}
	return nil
}

// mirrorIsSent takes the mirror keys of a state with layouts for what the server has: it derives them
// itself from the layouts it is sent, and the page never sends them. So with the settings when all that
// differs in them is syncSymbol and syncCrosshair, which are the open layout's: the page's settings would
// go whole, over a theme that was changed elsewhere and that the page hasn't heard of. The caller holds mu.
func (s *Store) mirrorIsSent() { s.sent = s.withMirror(s.sent) }

// withMirror is what the server has, p, with the page's mirror keys and sync switches (see mirrorIsSent).
// The caller holds mu.
func (s *Store) withMirror(p parts) parts {
	if !s.state.HasLayouts() {
		return p
	}
	p.keys = maps.Clone(p.keys)
	for _, k := range state.MirrorKeys() {
		if v, ok := s.now.keys[k]; ok {
			p.keys[k] = v
		} else {
			delete(p.keys, k)
		}
	}
	if now, ok := s.now.keys["settings"]; ok && state.SameButSync(now, p.keys["settings"]) {
		p.keys["settings"] = now
	}
	return p
}

// restored is a state with these parts. The symbols of its drawings and the ids of its layouts are sorted,
// and drawings or layouts that weren't an object are gone: it is for a mistake in the caller's code, which
// should cost no more than its edit.
func restored(p parts) *state.State {
	patch := maps.Clone(p.keys)
	if len(p.drawings) > 0 {
		patch["drawings"] = state.Join(p.drawings)
	}
	if len(p.layouts) > 0 {
		patch["layouts"] = state.Join(p.layouts)
	}
	st := &state.State{}
	st.Merge(patch) // no error: the parts are valid JSON
	return st
}

// Subscribe has fn called after every change of the state, the page's own and those from elsewhere, in
// the order of the changes and one call at a time, with no lock held. The state has the change by then,
// and may have later ones. An Update's own change is told on its goroutine before it returns, unless the
// subscribers are being called just then, by another goroutine or by this one from inside fn: then the
// change is told after the ones before it, and Update doesn't wait. A change from elsewhere is told on a
// goroutine of the store. A call under way when cancel is called goes on.
func (s *Store) Subscribe(fn func(state.Change)) (cancel func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := &fn
	s.subs = append(slices.Clone(s.subs), sub)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.subs = slices.DeleteFunc(slices.Clone(s.subs), func(x *func(state.Change)) bool { return x == sub })
	}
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
func (s *Store) call(subs []*func(state.Change), c state.Change) {
	s.mu.Unlock()
	defer s.mu.Lock()
	for _, fn := range subs {
		(*fn)(c.Clone())
	}
}

// spawn runs f on a goroutine of its own. Whatever waits for the server does, so that no caller waits.
func (s *Store) spawn(f func()) {
	if s.track == nil {
		go f()
		return
	}
	s.track.started()
	go func() {
		defer s.track.ended()
		f()
	}()
}

// ---------- changes from elsewhere ----------

// fetcher is what the store knows of the changes it has to ask the server for. One request at a time: two
// answers could come in the wrong order, and the older one would stay.
type fetcher struct {
	// want is what to ask for, with the origin of its latest event: top-level keys, "layouts" among them
	// for all the layouts, and single layouts.
	want     map[part]string
	wantAll  bool            // and the whole state
	held     map[part]string // what to ask for once no PATCH with it is under way
	heldAll  bool            // and the whole state
	fetching bool
	// foreign: the server that answered the last Resync isn't the one the page was loaded from. Its events
	// are about another state.
	foreign bool
	// unsure: the last fetch failed. TradeCraft may have stopped, and whoever answers next may be another
	// folder's server whose stream the page doesn't have yet, so the next fetch asks first.
	unsure bool
	// tick counts the PATCHes that ended during the fetch under way, and ended has, by part, the count at
	// the last one that had the part. An answer asked for before that may be older than the PATCH.
	tick  uint64
	ended map[part]uint64
	pause time.Duration // before the next try, if a fetch fails
	retry timer
}

// Remote is the server's "state" event: someone changed these top-level keys. The store asks for them
// and puts them in, and tells the subscribers which of them are new here, with the event's origin.
//
// A key that the page has changed and not sent keeps the page's value, which is sent as usual, so the
// later change wins. The settings that the page has changed and not sent become the server's with the
// members that the page changed. A symbol's drawings that the page has changed and not sent become the server's list
// with the page's change, drawing by drawing (state.MergeDrawings), and that is sent. A key with a PATCH
// under way is asked for again when the PATCH has its answer, because the server may have answered before
// it took the PATCH. An event with the page's own origin needs no call: it would cost a request and change
// nothing.
//
// A layout is a part of its own. One that the page has changed and not sent becomes the server's layout
// with the page's change, field by field (state.MergeLayout), and that is sent: a field that both changed is
// the page's, whose edit is the later one, and what the page didn't touch is as the server has it. A layout
// that the server no longer has was deleted elsewhere: the page's edit of it is dropped, and OnError says so
// (ErrLayoutDeleted), also when the server dropped it because the PATCH with it came after the deletion. Remote asks for all the layouts when they are among the keys; RemoteChange asks for
// the ones the event names.
func (s *Store) Remote(origin string, keys []string) {
	s.RemoteChange(state.Change{Origin: origin, Keys: keys})
}

// RemoteChange is Remote for an event that says which layouts changed (state.Change.IDs): the store asks
// for those alone, so that the answer says nothing about a layout that the page is editing.
func (s *Store) RemoteChange(c state.Change) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return
	}
	for _, k := range c.Keys {
		if ids, ok := c.IDs["layouts"]; ok && k == "layouts" {
			for _, id := range ids {
				s.want[part{layout: true, name: id}] = c.Origin
			}
			continue
		}
		s.want[part{name: k}] = c.Origin
	}
	s.fetch()
}

// Resync is for when events were missed: the stream reopened, after the server was started again, the
// machine slept, or the server ended a stream that fell behind. It is Remote for every key, after a look
// at whose state the server has now: when it isn't the folder the page was loaded from, nothing is taken
// in until a later Resync finds that folder again, and OnError says why. Call it when a stream opens,
// before the stream's first event.
func (s *Store) Resync() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return
	}
	s.wantAll = true
	s.fetch()
}

// Returned is for when the page runs again after away: it was hidden, or the machine slept. After
// StaleAfter the stream may have ended without the browser noticing, so it is Resync.
func (s *Store) Returned(away time.Duration) {
	if away >= StaleAfter {
		s.Resync()
	}
}

// fetch asks for what is wanted, unless a fetch is under way: that one goes on with it. Nor while a save
// reads the server's drawings (see send), which asks again when it is through. The caller holds mu.
func (s *Store) fetch() {
	if s.fetching || s.reading {
		return
	}
	if s.foreign && !s.wantAll {
		clear(s.want) // events about another state. A Resync that finds the page's own again has all of it
	}
	if !s.wantAll && len(s.want) == 0 {
		return
	}
	s.retry.stop()
	s.fetching = true
	s.spawn(s.fetchAll)
}

// errForeign is an answer of /api/health that isn't the server the page was loaded from.
type errForeign struct{ error }

// OtherServer is whether an error that OnError was given says that a Resync found a server that isn't the
// one the page was loaded from: it has another data folder, or is an earlier version. No edit waits for
// it, and the error's text says what to do. Any other error is a save that failed and is tried again,
// also when it failed because the server is another one.
func OtherServer(err error) bool { return errors.As(err, new(errForeign)) }

func (s *Store) fetchAll() {
	s.mu.Lock()
	for s.wantAll || len(s.want) > 0 {
		all, want, from, check := s.wantAll, s.want, s.tick, s.wantAll || s.unsure
		s.wantAll, s.want = false, map[part]string{}
		s.mu.Unlock()
		keys, layouts := askFor(want)
		got, err := s.ask(all, check, keys, layouts)
		s.mu.Lock()
		var foreign errForeign
		if errors.As(err, &foreign) {
			s.foreign, s.unsure = true, false
			clear(s.held)
			s.mu.Unlock()
			s.o.OnError(foreign) // as it is: OtherServer tells it from a failed save
			s.mu.Lock()
			// A Resync that came meanwhile is for a new stream, and is asked for next.
			if !s.wantAll {
				clear(s.want)
			}
			continue
		}
		if err != nil {
			// Nothing was taken in, so the page may show what the server no longer has. Ask again.
			s.unsure = true
			s.wantAll = s.wantAll || all
			for k, origin := range want {
				if _, later := s.want[k]; !later {
					s.want[k] = origin
				}
			}
			s.retry.set(s, s.pause, s.fetch)
			s.pause = min(2*s.pause, s.o.MaxRetry)
			break
		}
		s.pause, s.unsure = s.o.Retry, false
		if all {
			s.foreign = false
		}
		s.take(all, want, got, from)
		s.mu.Unlock()
		s.tell()
		s.mu.Lock()
	}
	s.fetching = false
	clear(s.ended)
	if s.deferred {
		s.deferred = false
		s.save() // the one that waited for this (see send)
	}
	s.mu.Unlock()
}

// askFor is the top-level keys to ask the server for to learn of these parts, sorted, and the ids of the
// layouts when only some are wanted.
func askFor(want map[part]string) (keys, layouts []string) {
	all := false
	for p := range want {
		if !slices.Contains(keys, p.key()) {
			keys = append(keys, p.key())
		}
		if p.layout {
			layouts = append(layouts, p.name)
		}
		all = all || p == part{name: "layouts"}
	}
	slices.Sort(keys)
	slices.Sort(layouts)
	if all {
		layouts = nil
	}
	return keys, layouts
}

// ask is the server's parts: of the whole state, or of these top-level keys, with only these layouts when
// there are some. With check it first looks at whose state the server has.
func (s *Store) ask(all, check bool, keys, layouts []string) (parts, error) {
	ctx := context.Background()
	if check {
		if err := s.ready(ctx); err != nil {
			return parts{}, err
		}
	}
	if all {
		keys, layouts = nil, nil
	}
	body, err := s.o.Transport.State(ctx, keys, layouts)
	if err != nil {
		return parts{}, err
	}
	st, err := state.Parse(body)
	if err != nil {
		return parts{}, err
	}
	return partsOf(st)
}

// take puts an answer in: got is what the server had, for the parts of want or for all, and from is tick
// when it was asked. The caller holds mu, and calls tell.
func (s *Store) take(all bool, want map[part]string, got parts, from uint64) {
	// The parts in question: those that the page has, had or gets. Of the layouts, when only some were
	// asked for, those: the answer has no others, and says nothing about them.
	ids := map[part]bool{}
	symbols := func() {
		for _, m := range []parts{s.sent, s.now, got} {
			for sym := range m.drawings {
				ids[part{drawing: true, name: sym}] = true
			}
		}
	}
	layouts := func() {
		for _, m := range []parts{s.sent, s.now, got} {
			for id := range m.layouts {
				ids[part{layout: true, name: id}] = true
			}
		}
	}
	// origin is who changed a top-level key, as far as the events said.
	origin := func(key string) string { return OriginResync }
	if all {
		for _, m := range []parts{s.sent, s.now, got} {
			for k := range m.keys {
				ids[part{name: k}] = true
			}
		}
		symbols()
		layouts()
	} else {
		origin = func(key string) string {
			if o, ok := want[part{name: key}]; ok {
				return o
			}
			// A layout's event, or for a key that the page derives from the layouts, the layouts' event.
			from := ""
			for _, p := range slices.SortedFunc(maps.Keys(want), func(a, b part) int { return strings.Compare(a.key()+" "+a.name, b.key()+" "+b.name) }) {
				if p.key() == key {
					return want[p]
				}
				if p.key() == "layouts" || p.name == "layoutId" {
					from = want[p]
				}
			}
			if from != "" {
				return from
			}
			return OriginResync
		}
		for p := range want {
			switch {
			case p == part{name: "drawings"}:
				symbols()
			case p == part{name: "layouts"}:
				layouts()
			default:
				ids[p] = true
			}
		}
	}

	patch, drawings, some := map[string]json.RawMessage{}, map[string]json.RawMessage{}, map[string]json.RawMessage{}
	var taken []part
	merged := false // a symbol's list, or a layout, is the server's with the page's unsent edit, which is still to send
	resend := false
	var dropped []error // the edits of layouts that were deleted elsewhere, and of charts that are in no layout
	defer func() {
		if resend {
			s.save()
		}
		for _, err := range dropped {
			s.spawn(func() { s.o.OnError(err) })
		}
	}()
	// The charts of a state without layouts, as the server had them and as the page has them: see keepCharts.
	first := !s.state.HasLayouts()
	if first && len(got.layouts) > 0 && slices.ContainsFunc(state.MirrorKeys(), func(k string) bool { return s.isOpen(part{name: k}) }) {
		// The state got its first layouts elsewhere while nobody knows whether the server took the page's
		// last edit of the charts, which decides what is left of it to put into a layout. Everything is
		// asked for again when that is known.
		s.heldAll = true
		return
	}
	chartsSent, chartsNow := maps.Clone(s.sent.keys), s.now.keys
	for id := range ids {
		theirs, has := got.of(id)[id.name]
		mine, have := s.now.of(id)[id.name]
		was, known := s.sent.of(id)[id.name]
		switch {
		case s.isOpen(id):
			// The answer may be from before the server took the PATCH, and nobody knows yet whether it
			// did. Ask when that is known.
			s.held[id.ask()] = origin(id.key())
		case s.ended[id] > from:
			if _, later := s.want[id.ask()]; !later {
				s.want[id.ask()] = origin(id.key())
			}
		case id.layout && (have != known || !bytes.Equal(mine, was)):
			// An edit of a layout that isn't sent. It is put over the server's layout, as the server will
			// put it there when it gets it, and from here on it is an edit of that layout.
			made := !known
			base := was
			if made {
				// A layout that the page made is an edit of nothing, and all it has goes over one that the
				// server has under the same id.
				base = json.RawMessage("{}")
			}
			switch {
			case has && have:
				s.sent.layouts[id.name] = theirs
				if list, ok := state.MergeLayout(base, mine, theirs); ok && !bytes.Equal(list, mine) {
					some[id.name] = list
					merged = true
				}
			case has:
				s.sent.layouts[id.name] = theirs // the page removed it, and still does
			case have && made:
				delete(s.sent.layouts, id.name) // the page's own, which the server doesn't have yet
			case have:
				// Deleted elsewhere, and a deleted layout stays deleted: the page's edit of it is dropped,
				// and said unless it was no more than opening the layout.
				some[id.name] = null
				taken = append(taken, id)
				if !sameButOpened(was, mine) {
					dropped = append(dropped, layoutDeleted{layoutName(mine)})
				}
			default:
				delete(s.sent.layouts, id.name) // removed here and there
			}
		case have != known || !bytes.Equal(mine, was):
			// An edit that isn't sent: the page's value stays, and goes to the server as usual. What the
			// server has now is what it is compared with, so that an edit which is taken back is sent as
			// well.
			// The settings are one key and many members, of which the page changed some: its settings as
			// they are would take back what was done elsewhere to the others. The ones that stay, and of
			// which the page's members are sent, are theirs with those members.
			if id == (part{name: "settings"}) && has && have && isObject(theirs) && isObject(mine) {
				if list := s.settingsOver(theirs, was, mine); list != nil && !bytes.Equal(list, mine) {
					patch["settings"] = list
					merged = true
				}
			}
			// So with the watchlists: theirs with the lists that the page changed, each with what the page
			// added to it and took out.
			if !id.drawing && !id.layout && slices.Contains(state.ListKeys(), id.name) && has && have && isObject(theirs) && isObject(mine) && (!known || isObject(was)) {
				if list := state.ChangeLists(theirs, state.DiffLists(was, mine)); list != nil && !bytes.Equal(list, mine) {
					patch[id.name] = list
					merged = true
				}
			}
			if has {
				s.sent.of(id)[id.name] = theirs
			} else {
				delete(s.sent.of(id), id.name)
			}
			// A symbol's drawings are one part and many drawings. The page's edit is of some of them, and
			// its list as it is would take back what was done elsewhere to the others: the list that stays,
			// and is sent, is theirs with the page's edit, drawing by drawing. A symbol that either side
			// doesn't have, or whose value isn't a list, stays the page's.
			if id.drawing && has && have {
				if !known {
					was = json.RawMessage("[]")
				}
				if list, ok := state.MergeDrawings(was, mine, theirs); ok && !bytes.Equal(list, mine) {
					drawings[id.name] = list
					merged = true
				}
			}
		case has == have && bytes.Equal(theirs, mine):
		case id.drawing && has:
			drawings[id.name] = theirs
			taken = append(taken, id)
		case id.drawing:
			drawings[id.name] = json.RawMessage("null")
			taken = append(taken, id)
		case id.layout && has:
			some[id.name] = theirs
			taken = append(taken, id)
		case id.layout:
			some[id.name] = json.RawMessage("null")
			taken = append(taken, id)
		default:
			patch[id.name] = theirs // nil, which removes the key, when the server doesn't have it
			taken = append(taken, id)
		}
	}
	if len(taken) == 0 && !merged {
		return
	}
	if len(drawings) > 0 {
		patch["drawings"] = state.Join(drawings)
	}
	if len(some) > 0 {
		patch["layouts"] = state.Join(some)
	}
	if err := s.state.Merge(patch); err != nil {
		return // not reached: what Parts gives is valid JSON
	}
	kept := false
	if first && s.state.HasLayouts() {
		var lost bool
		if kept, lost = s.keepCharts(chartsSent, chartsNow); lost {
			dropped = append(dropped, ErrChartsDropped)
		}
	}
	// The mirror is of the page's layouts, with its unsent edits, as the server's will be when it has them.
	state.DeriveMirror(s.state)
	now, err := partsOf(s.state)
	if err != nil {
		return // nor this
	}
	before := s.now
	s.now = now
	defer s.mirrorIsSent()
	// The server has what the page has now, in the page's own text of it.
	for _, id := range taken {
		if v, ok := now.of(id)[id.name]; ok {
			s.sent.of(id)[id.name] = v
		} else {
			delete(s.sent.of(id), id.name)
		}
	}
	if kept {
		// But for the layout that got the page's edit and the id of the open one: the server has those as
		// it sent them, and the page's are still to send.
		for _, id := range taken {
			if v, ok := got.of(id)[id.name]; ok && (id.layout || id.name == "layoutId") {
				s.sent.of(id)[id.name] = v
			}
		}
		s.dirty, resend = true, true
	}
	by := map[string][]string{}
	c := changeOf("", before, now)
	for _, k := range c.Keys {
		by[origin(k)] = append(by[origin(k)], k)
	}
	for _, o := range slices.Sorted(maps.Keys(by)) {
		told := state.Change{Origin: o, Keys: by[o]}
		if slices.Contains(by[o], "layouts") {
			told.IDs = c.IDs
		}
		s.untold = append(s.untold, told)
	}
}

// keepCharts is for a page that showed the top-level charts of a state without layouts when the state got
// its first layouts elsewhere, in the answer that take has just put in. The top-level keys are the mirror
// of the open layout from here on, and that may be another layout than the one made of the page's charts:
// the desktop app makes that one and, for a new tab, a second, which it opens.
//
// A page that has nothing unsent takes the state as it is, and writes nothing: it shows the open layout, as
// a page that is loaded now does. A page with an edit of the charts that isn't sent puts it into the layout
// that was made of those charts, field by field, and opens that layout, so that its user goes on with the
// charts the edit was made on; both are sent. That layout must be one whose working copy still has the
// charts as the server last had them (state.MadeFrom). When there is none, the edit is of charts that are nowhere any more: lost is true, the
// edit is dropped and the page says so. It is never put into a layout that only may be the right one.
//
// sent and now are the top-level keys as the server had them and as the page had them, before the answer.
// changed is whether the page's state is other than the server's for it. The caller holds mu.
//
// Showing the layout of the page's charts without writing layoutId would take a layout that the page is on
// and the store doesn't send: the store's layoutId is the state's, and the next answer with it would move
// the page. Which layout a window is on is the shell's to keep (shell.Config.LayoutID).
func (s *Store) keepCharts(sent, now map[string]json.RawMessage) (changed, lost bool) {
	keys := append(state.MirrorKeys(), "settings")
	// edit is what the page changed in the charts since they were as was has them.
	edit := func(was map[string]json.RawMessage) map[string]json.RawMessage {
		out := map[string]json.RawMessage{}
		for _, k := range []string{"layout", "active"} {
			if v, ok := now[k]; ok && !bytes.Equal(v, was[k]) {
				out[k] = v
			}
		}
		if d := state.DiffPanes(was["panes"], now["panes"]); d != nil {
			out[state.PanesChangedKey] = d
		}
		var members map[string]json.RawMessage
		json.Unmarshal(state.DiffMembers(was["settings"], now["settings"]), &members)
		maps.DeleteFunc(members, func(m string, _ json.RawMessage) bool { return !slices.Contains(state.SyncMembers, m) })
		if len(members) > 0 {
			out["settings"], _ = json.Marshal(members) // only the two sync switches are a layout's
		}
		return out
	}
	known := map[string]json.RawMessage{}
	for _, k := range keys {
		if v, ok := sent[k]; ok {
			known[k] = v
		}
	}
	if len(edit(known)) == 0 {
		return false, false
	}
	st := &state.State{}
	st.Merge(known) // no error: the parts are JSON
	id, ok := state.MadeFrom(s.state, st)
	if !ok {
		return false, true
	}
	// Nothing to put in: the PATCH with the edit arrived before the layouts were made.
	if !state.EditCharts(s.state, id, edit(known)) {
		return false, false
	}
	if open, _ := s.state.OpenLayoutID(); open != id {
		s.state.LayoutID = &id
	}
	return true, false
}

// isObject reports whether a JSON text is an object.
func isObject(text json.RawMessage) bool {
	text = bytes.TrimSpace(text)
	return len(text) > 0 && text[0] == '{'
}

// patchEnded is called when a PATCH with these parts has its answer. The caller holds mu.
func (s *Store) patchEnded(ids []part) {
	if s.fetching || s.reading {
		s.tick++
		for _, id := range ids {
			s.ended[id] = s.tick
		}
	}
	for p, origin := range s.held {
		if _, later := s.want[p]; !later {
			s.want[p] = origin
		}
	}
	clear(s.held)
	s.wantAll, s.heldAll = s.wantAll || s.heldAll, false
	s.fetch()
}

// timer is one call of Options.After that can be put off or dropped.
type timer struct {
	gen  uint64
	drop func()
}

// set has f called after d with mu held, in place of the call that was set before.
func (t *timer) set(s *Store, d time.Duration, f func()) {
	t.stop()
	gen := t.gen
	t.drop = s.o.After(d, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if t.gen != gen {
			return // stopped when it was about to run
		}
		t.drop = nil
		f()
	})
}

func (t *timer) stop() {
	t.gen++
	if t.drop != nil {
		t.drop()
		t.drop = nil
	}
}

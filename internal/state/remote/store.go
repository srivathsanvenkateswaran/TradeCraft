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
}

// ErrDrawingsChanged is in the error of a Transport's Patch that the server refused, with 409, because
// its drawings no longer have the revision that came with the PATCH. The server changed nothing.
var ErrDrawingsChanged = errors.New("the drawings changed on the server while they were saved")

// ErrStaleLayout is in the error of a Transport's Patch that the server refused, with 409, because it had
// the top-level "layout", "panes" or "active" and the server keeps its charts in layouts, which the page
// hadn't heard of when it made the PATCH. The server changed nothing.
var ErrStaleLayout = errors.New("the server keeps its charts in layouts now")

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
	// error of its refusal is, or wraps, ErrDrawingsChanged.
	Patch(ctx context.Context, patch []byte, keepalive bool, drawingsRev string) error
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
	s.saver = saver{sent: s.now.clone(), edited: map[string]editedLayout{}, layoutFrom: map[string][]json.RawMessage{}, inFlight: map[string][]json.RawMessage{}, doubtFrom: map[string][]json.RawMessage{}, base: map[string]json.RawMessage{}, baseAt: map[string]uint64{}, tried: map[string][]json.RawMessage{}, latest: map[string]uint64{}, wait: o.Retry, flying: map[part]int{}, twice: map[part]bool{}, carried: map[part][]json.RawMessage{}, doubt: map[part][]json.RawMessage{}}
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
func (s *Store) mirrorIsSent() {
	if !s.state.HasLayouts() {
		return
	}
	for _, k := range state.MirrorKeys() {
		if v, ok := s.now.keys[k]; ok {
			s.sent.keys[k] = v
		} else {
			delete(s.sent.keys, k)
		}
	}
	if now, ok := s.now.keys["settings"]; ok && state.SameButSync(now, s.sent.keys["settings"]) {
		s.sent.keys["settings"] = now
	}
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

	// And those that two PATCHes had at a time, which nobody may have any more: the doubt ends here.
	for id := range s.doubt {
		_, asked := want[id.ask()]
		_, whole := want[part{name: id.key()}]
		if all || asked || whole {
			ids[id] = true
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
	chartsSent, chartsNow := maps.Clone(s.sent.keys), s.now.keys
	for id := range ids {
		theirs, has := got.of(id)[id.name]
		mine, have := s.now.of(id)[id.name]
		was, known := s.sent.of(id)[id.name]
		// Two PATCHes of the page had the symbol at a time, and the server has the list of one of them:
		// nothing in it is from elsewhere.
		own := id.drawing && has && slices.ContainsFunc(s.doubt[id], func(l json.RawMessage) bool { return bytes.Equal(l, theirs) })
		_, doubted := s.doubt[id]
		switch {
		case s.flying[id] > 0:
			// The answer may be from before the server took the PATCH. Ask when that is over.
			s.held[id.ask()] = origin(id.key())
		case s.ended[id] > from:
			if _, later := s.want[id.ask()]; !later {
				s.want[id.ask()] = origin(id.key())
			}
		case id.layout && doubted && has && have && known && bytes.Equal(mine, was):
			// Two PATCHes of the page had this layout at the same time, and the server may have taken the
			// older one last: it has then put the older layout over the newer one, field by field, and has
			// neither of the two. What in the server's layout is from one of them or from what they were
			// edits of becomes the page's layout again, which the user hasn't changed since and which is
			// the newer one; what was changed elsewhere after both stays (state.MergeLayoutsUnder).
			bases := emptyForNull(s.doubtFrom[id.name])
			delete(s.doubt, id)
			s.sent.layouts[id.name] = theirs
			if list, ok := state.MergeLayoutsUnder(bases, mine, theirs); ok && len(bases) > 0 && !bytes.Equal(list, mine) {
				some[id.name] = list
				merged = true
			}
			s.dirty = true
			resend = true
		case id == (part{name: "settings"}) && doubted && has && have && known && len(was) > 0 && isObject(theirs) && isObject(mine):
			// Two PATCHes of the page had members of the settings at the same time. Where the server has
			// the value of the older one, it took the two in the other order: that member goes again, as
			// the page has it. Every other member is the server's, the page's own or changed elsewhere
			// after both. An edit of the settings that the page hasn't sent goes with them, as below.
			older := olderMembers(s.doubt[id], theirs)
			delete(s.doubt, id)
			if len(older) == 0 && bytes.Equal(mine, was) {
				s.sent.keys["settings"] = theirs
				if !bytes.Equal(theirs, mine) {
					patch["settings"] = theirs
					taken = append(taken, id)
				}
				break
			}
			for _, m := range older {
				if !slices.Contains(s.settingsTried, m) {
					s.settingsTried = append(s.settingsTried, m)
				}
			}
			// The server's settings with those members, and the ones that the page changed since, as the
			// page has them: they are sent.
			list := s.settingsOver(theirs, mine)
			s.sent.keys["settings"] = theirs
			if list != nil && !bytes.Equal(list, mine) {
				patch["settings"] = list
				merged = true
			}
			s.dirty = true
			resend = true
		case s.olderOfTwo(id, theirs, has):
			// Two PATCHes of the page had this part at the same time, and the server took the older one
			// last. The page's value, which the user hasn't changed since, is the later one: it is sent again.
			if has {
				s.sent.of(id)[id.name] = theirs
			} else {
				delete(s.sent.of(id), id.name)
			}
			s.dirty = true
			resend = true
		case id.layout && (have != known || !bytes.Equal(mine, was)):
			// An edit of a layout that isn't sent. It is put over the server's layout, as the server will
			// put it there when it gets it, and from here on it is an edit of that layout.
			bases := s.basesOf(id.name)
			made := slices.ContainsFunc(bases, isNull)
			delete(s.layoutFrom, id.name)
			switch {
			case has && have:
				s.sent.layouts[id.name] = theirs
				bases = emptyForNull(bases)
				if list, ok := state.MergeLayouts(bases, mine, theirs); ok && !bytes.Equal(list, mine) {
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
				if i := slices.IndexFunc(bases, func(b json.RawMessage) bool { return !isNull(b) }); i < 0 || !sameButOpened(bases[i], mine) {
					dropped = append(dropped, layoutDeleted{layoutName(mine)})
				}
				delete(s.edited, id.name)
			default:
				delete(s.sent.layouts, id.name) // removed here and there
			}
		case have != known || !bytes.Equal(mine, was):
			// An edit that isn't sent: the page's value stays, and goes to the server as usual. What the
			// server has now is what it is compared with, so that an edit which is taken back is sent as
			// well. After a PATCH that failed nobody knows what the server will have: see forget.
			if known && len(was) == 0 {
				// The part stays unknown and is sent again whatever the server has now, since the PATCH
				// that failed may still have reached it. A symbol's drawings are sent as the server's list
				// with the page's edit, as below, where the edit is what the page did to the list from
				// before that PATCH; and the server's list is what the next such merge starts from.
				//
				// When the server has the very list of a PATCH that failed, that PATCH arrived: nothing
				// there is from elsewhere, and the page's list, with what was done to it since, goes as it is.
				// That holds only until the page has seen a list of the server's: from then on the server
				// has that list or a later one, which another client may have turned back into the list of
				// a PATCH of the page's, as an undo does. So tried is cleared whenever base becomes a
				// newer list of the server's, and has only the PATCHes since. Not while the server still
				// has the base: a PATCH in tried was made for that list's revision and may still land, as
				// one whose answer timed out while the server was writing it does.
				//
				// When the server no longer has the symbol and the page's list is the base, the page has
				// done nothing to a list that was removed elsewhere: it goes here too, and isn't sent back.
				// Not an empty list, which is also the base of a symbol that the server never had: the
				// page may have made it.
				base := s.base[id.name]
				tried := func(list json.RawMessage) bool {
					return slices.ContainsFunc(s.tried[id.name], func(l json.RawMessage) bool { return bytes.Equal(l, list) })
				}
				if id == (part{name: "settings"}) && has && have {
					// The server's settings with the members that the page changed, and those of the PATCHes
					// that failed: they go again, and from here on they are an edit of these settings.
					if list := s.settingsOver(theirs, mine); list != nil {
						s.settingsWas = theirs
						if !bytes.Equal(list, mine) {
							patch["settings"] = list
							merged = true
						}
					}
				}
				switch {
				case !id.drawing || base == nil:
				case has && tried(theirs):
					s.base[id.name] = theirs
					delete(s.tried, id.name)
				case !has && tried(json.RawMessage("null")):
					// The page's own PATCH removed the symbol. The list that the page has since goes.
				case has && have:
					list, ok := state.MergeDrawings(base, mine, theirs)
					switch {
					case !ok:
					case bytes.Equal(list, theirs):
						// Nothing of the page's is left to send: the server has what the page shows from
						// here on, and that is known again.
						delete(s.base, id.name)
						delete(s.baseAt, id.name)
						delete(s.tried, id.name)
						drawings[id.name] = theirs
						taken = append(taken, id)
					default:
						if !bytes.Equal(theirs, base) {
							delete(s.tried, id.name)
						}
						s.base[id.name] = theirs
						if !bytes.Equal(list, mine) {
							drawings[id.name] = list
							merged = true
						}
					}
				case !has && have && bytes.Equal(mine, base) && string(base) != "[]":
					delete(s.base, id.name)
					delete(s.baseAt, id.name)
					delete(s.tried, id.name)
					drawings[id.name] = json.RawMessage("null")
					taken = append(taken, id)
				}
				break
			}
			// The settings are one key and many members, of which the page changed some: its settings as
			// they are would take back what was done elsewhere to the others. The ones that stay, and of
			// which the page's members are sent, are theirs with those members.
			if id == (part{name: "settings"}) && has && have && known {
				if list := s.settingsOver(theirs, mine); list != nil && !bytes.Equal(list, mine) {
					patch["settings"] = list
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
			if id.drawing && has && have && !own {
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
		if _, still := s.doubt[id]; id.layout && doubted && !still {
			delete(s.doubtFrom, id.name) // the doubt ended with this answer
		}
		// A layout of which the server took the page's edit a moment ago, in an answer from after that: when
		// the server doesn't have it, it was deleted before the PATCH arrived, and the server dropped the edit.
		if e, ok := s.edited[id.name]; ok && id.layout && s.flying[id] == 0 && s.ended[id] <= from {
			delete(s.edited, id.name)
			if !has {
				dropped = append(dropped, layoutDeleted{e.name})
			}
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

// emptyForNull is the copies that a layout is an edit of, with an empty layout for null: a layout that the page
// made is an edit of nothing, and all it has goes over one that the server has under the same id.
func emptyForNull(bases []json.RawMessage) []json.RawMessage {
	out := slices.Clone(bases)
	for i, b := range out {
		if isNull(b) {
			out[i] = json.RawMessage("{}")
		}
	}
	return out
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
// charts as the server last had them (state.MadeFrom), or as a PATCH that failed may have left them
// (chartsTried). When there is none, the edit is of charts that are nowhere any more: lost is true, the
// edit is dropped and the page says so. It is never put into a layout that only may be the right one.
//
// sent and now are the top-level keys as the server had them and as the page had them, before the answer.
// changed is whether the page's state is other than the server's for it. The caller holds mu.
//
// Showing the layout of the page's charts without writing layoutId would take a layout that the page is on
// and the store doesn't send: the store's layoutId is the state's, and the next answer with it would move
// the page. Which layout a window is on is the shell's to keep (shell.Config.LayoutID).
func (s *Store) keepCharts(sent, now map[string]json.RawMessage) (changed, lost bool) {
	tried := s.chartsTried
	s.chartsTried = nil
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
	var copies []map[string]json.RawMessage
	known := map[string]json.RawMessage{}
	for _, k := range keys {
		if v, ok := sent[k]; ok && len(v) > 0 {
			known[k] = v
		} else if ok && k != "settings" {
			known = nil // nobody knows what the server had, after a PATCH that failed
			break
		}
	}
	if known != nil {
		if len(edit(known)) == 0 {
			return false, false
		}
		copies = append(copies, known)
	}
	for _, was := range append(copies, tried...) {
		st := &state.State{}
		st.Merge(was) // no error: the parts are JSON
		id, ok := state.MadeFrom(s.state, st)
		if !ok {
			continue
		}
		// Nothing to put in: the PATCH with the edit arrived before the layouts were made.
		if !state.EditCharts(s.state, id, edit(was)) {
			return false, false
		}
		if open, _ := s.state.OpenLayoutID(); open != id {
			s.state.LayoutID = &id
		}
		return true, false
	}
	return false, true
}

// olderOfTwo answers the doubt about a part that two PATCHes under way had at the same time, with what the
// server has for it now, in an answer that was asked for after both: whether that is the older of the two,
// under a page that still has the newer one. Then the server took them in the other order. Anything else
// the server has is either the page's value or a change from elsewhere, which came after both.
//
// What can still go wrong after two PATCHes at a time, usually within milliseconds of them, and for longer
// while requests fail:
//   - Someone else changes the part after the server has answered the page's question and before the
//     page's value arrives again, which another PATCH under way or a failing /api/health puts off. That
//     change is overwritten: for the page its own edit is unsent then, and an unsent edit wins.
//   - Someone else sets the part to the very text of the page's older PATCH after both arrived and before
//     the page's question is answered, which is asked again after 5 to 60 s when it fails. The page takes
//     that for its own older value and puts its newer one over it.
//   - A page that is gone can't ask.
func (s *Store) olderOfTwo(id part, theirs json.RawMessage, has bool) bool {
	texts, ok := s.doubt[id]
	if !ok {
		return false
	}
	delete(s.doubt, id) // the cases before this one in take keep the doubt for the next answer
	mine, have := s.now.of(id)[id.name]
	was, known := s.sent.of(id)[id.name]
	if have != known || !bytes.Equal(mine, was) {
		return false // edited since: that edit is sent anyway, over whatever the server has
	}
	if !has {
		theirs = nil
	}
	same := func(text json.RawMessage) bool { return (text == nil) == (theirs == nil) && bytes.Equal(text, theirs) }
	newest := texts[len(texts)-1]
	return !same(newest) && slices.ContainsFunc(texts[:len(texts)-1], same)
}

// isObject reports whether a JSON text is an object.
func isObject(text json.RawMessage) bool {
	text = bytes.TrimSpace(text)
	return len(text) > 0 && text[0] == '{'
}

// olderMembers is olderOfTwo for the settings, member by member: the members for which the server's
// settings, theirs, have the value that an older one of the page's settings had, in texts, and not the
// value of the newest.
func olderMembers(texts []json.RawMessage, theirs json.RawMessage) (older []string) {
	var server map[string]json.RawMessage
	if json.Unmarshal(theirs, &server) != nil || len(texts) < 2 {
		return nil
	}
	had := make([]map[string]json.RawMessage, len(texts))
	names := map[string]bool{}
	for i, text := range texts {
		json.Unmarshal(text, &had[i]) // nil, with no members, for settings that were no object
		for m := range had[i] {
			names[m] = true
		}
	}
	same := func(a, b json.RawMessage) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		ok, err := state.SameJSON(a, b)
		return err == nil && ok
	}
	newest := had[len(had)-1]
	for _, m := range slices.Sorted(maps.Keys(names)) {
		if same(newest[m], server[m]) {
			continue
		}
		if slices.ContainsFunc(had[:len(had)-1], func(h map[string]json.RawMessage) bool { return same(h[m], server[m]) }) {
			older = append(older, m)
		}
	}
	return older
}

// patchEnded is called when a PATCH with these parts has its answer. The caller holds mu.
func (s *Store) patchEnded(ids []part) {
	if s.fetching {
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

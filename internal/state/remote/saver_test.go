package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/state"
)

// The tests of web/test/persist.test.mjs, one each, with the same data and the same order of events. A
// test's tick is clock.Advance, and its settle is done by every call that looks at or lets go of a request.

// ---------- what the tests are made of ----------

// track counts the store's goroutines and those of them that wait in the fake server. When the two are
// equal the store has nothing left to do until the test lets a request go or moves the clock.
type track struct {
	mu              sync.Mutex
	cond            *sync.Cond
	running, parked int
}

func newTrack() *track {
	t := &track{}
	t.cond = sync.NewCond(&t.mu)
	return t
}

func (t *track) add(running, parked int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.running += running
	t.parked += parked
	t.cond.Broadcast()
}

func (t *track) started() { t.add(1, 0) }
func (t *track) ended()   { t.add(-1, 0) }

func (t *track) settle() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.running != t.parked {
		t.cond.Wait()
	}
}

// A request is one that waits in the fake server until the test answers it.
type request struct {
	body      string
	keepalive bool
	rev       string // of a PATCH: the drawings' revision it is for, or empty
	n         uint64 // of a PATCH: its number
	taken     Taken  // what the server knew of the page's PATCHes when it answered
	reply     []byte // of a GET: what the server had when it was asked
	answer    chan error
	answered  bool
}

// fakeServer is a Transport with a state of its own, which it merges as the server does. Its PATCHes wait
// until the test lets them through or fails them. Health and State answer at once unless they are held.
type fakeServer struct {
	tr *track

	mu        sync.Mutex
	stored    *state.State
	health    Health
	healthErr error
	stateErr  error
	// stateErrAfterOpen becomes stateErr once a page has loaded.
	stateErrAfterOpen error
	stateText         []byte // the answer to every GET, when set
	holdHealth        bool   // questions wait for Answer
	holdState         bool   // GETs wait for AnswerState
	auto              bool   // PATCHes go through at once
	patches           []*request
	questions         []*request
	gets              []*request
	asked             [][]string // the keys of every State call, nil for all
	askedLayouts      [][]string // the layouts of every State call, nil for all
	holdDrawings      bool       // the reads of the drawings wait for AnswerDrawings
	drawingsErr       error
	reads             []*request // every Drawings call that was answered or waits
	refused           int        // PATCHes that came with another revision than the drawings had
	// taken is what the server knows of the page's PATCHes. asks counts the page's questions about them,
	// which are answered at once, with askErr when that is set, and aren't among patches.
	taken  Taken
	asks   int
	askErr error
}

func newFakeServer(stored string) *fakeServer {
	st, err := state.Parse([]byte(stored))
	if err != nil {
		panic(err)
	}
	return &fakeServer{stored: st, health: Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}, taken: Taken{From: 1}}
}

// wait parks the calling goroutine, which is one of the store's, until the test answers r.
func (f *fakeServer) wait(r *request) error {
	f.tr.add(0, 1)
	return <-r.answer
}

func (f *fakeServer) release(r *request, err error) {
	f.answered(r)
	f.tr.add(0, -1)
	r.answer <- err
}

// answered notes what the server knows of the page's PATCHes when it answers r.
func (f *fakeServer) answered(r *request) {
	r.answered = true
	r.taken = Taken{From: f.taken.From, Top: f.taken.Top, Patches: slices.Clone(f.taken.Patches)}
}

func (f *fakeServer) Health(context.Context) (Health, error) {
	f.mu.Lock()
	if !f.holdHealth {
		defer f.mu.Unlock()
		return f.health, f.healthErr
	}
	r := &request{answer: make(chan error, 1)}
	f.questions = append(f.questions, r)
	f.mu.Unlock()
	if err := f.wait(r); err != nil {
		return Health{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.health, nil
}

func (f *fakeServer) State(_ context.Context, keys, layouts []string) ([]byte, error) {
	f.mu.Lock()
	f.asked = append(f.asked, slices.Clone(keys))
	f.askedLayouts = append(f.askedLayouts, slices.Clone(layouts))
	if f.stateErr != nil {
		defer f.mu.Unlock()
		return nil, f.stateErr
	}
	if f.stateText != nil {
		defer f.mu.Unlock()
		return f.stateText, nil
	}
	reply := f.pick(keys, layouts)
	if !f.holdState {
		f.mu.Unlock()
		return reply, nil
	}
	r := &request{reply: reply, answer: make(chan error, 1)}
	f.gets = append(f.gets, r)
	f.mu.Unlock()
	if err := f.wait(r); err != nil {
		return nil, err
	}
	return r.reply, nil
}

// pick is the server's answer to GET /api/state. The caller holds mu.
func (f *fakeServer) pick(keys, layouts []string) []byte {
	whole, err := f.stored.Marshal()
	if err != nil {
		panic(err)
	}
	if keys == nil {
		return whole
	}
	var all, picked map[string]json.RawMessage
	if err := json.Unmarshal(whole, &all); err != nil {
		panic(err)
	}
	picked = map[string]json.RawMessage{}
	for _, k := range keys {
		if v, ok := all[k]; ok {
			picked[k] = v
		}
	}
	if v, ok := picked["layouts"]; ok && layouts != nil {
		var byID map[string]json.RawMessage
		if err := json.Unmarshal(v, &byID); err != nil {
			panic(err)
		}
		for id := range byID {
			if !slices.Contains(layouts, id) {
				delete(byID, id)
			}
		}
		picked["layouts"] = state.Join(byID)
	}
	return state.Join(picked)
}

// drawings is the server's drawings and their revision, which is their text. The caller holds mu.
func (f *fakeServer) drawings() (rev string, text []byte) {
	_, keyed, err := f.stored.Parts()
	if err != nil {
		panic(err)
	}
	text = state.Join(keyed["drawings"])
	return "rev:" + string(text), text
}

func (f *fakeServer) Drawings(context.Context) (string, []byte, error) {
	f.mu.Lock()
	if f.drawingsErr != nil {
		defer f.mu.Unlock()
		return "", nil, f.drawingsErr
	}
	rev, text := f.drawings()
	r := &request{rev: rev, reply: text, answer: make(chan error, 1), answered: !f.holdDrawings}
	f.reads = append(f.reads, r)
	hold := f.holdDrawings
	f.mu.Unlock()
	if hold {
		if err := f.wait(r); err != nil {
			return "", nil, err
		}
	}
	return r.rev, r.reply, nil
}

// AnswerDrawings answers the oldest read of the drawings that is held, with what the server had when it
// was asked.
func (f *fakeServer) AnswerDrawings(err error) { f.answer(&f.reads, err) }

// Reads is how often the drawings were read.
func (f *fakeServer) Reads() int {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reads)
}

func (f *fakeServer) Patch(_ context.Context, body []byte, keepalive bool, rev string, n uint64) (Taken, error) {
	r := &request{body: string(body), keepalive: keepalive, rev: rev, n: n, answer: make(chan error, 1)}
	f.mu.Lock()
	if string(body) == "{}" {
		defer f.mu.Unlock()
		f.asks++
		if f.askErr != nil {
			return Taken{}, f.askErr
		}
		f.take(r)
		f.answered(r)
		return r.taken, nil
	}
	f.patches = append(f.patches, r)
	if f.auto {
		defer f.mu.Unlock()
		err := f.take(r)
		f.answered(r)
		return r.taken, err
	}
	f.mu.Unlock()
	err := f.wait(r)
	return r.taken, err
}

// Restart is the server started again without the file of the numbers it took: it knows of no PATCH that
// came before.
func (f *fakeServer) Restart() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.taken = Taken{}
}

// Asks is how often the page asked which of its PATCHes the server took.
func (f *fakeServer) Asks() int {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asks
}

// take is the server's Store.PatchNumbered for a PATCH that reaches it. The caller holds mu.
func (f *fakeServer) take(r *request) error {
	if f.taken.Top == 0 && f.taken.From == 0 {
		f.taken.From = r.n
	}
	if r.n <= f.taken.Top {
		f.refused++
		return fmt.Errorf("HTTP 409: %w", ErrLate)
	}
	f.taken.Top = r.n
	if rev, _ := f.drawings(); r.rev != "" && r.rev != rev {
		f.refused++
		return fmt.Errorf("HTTP 409: %w", ErrDrawingsChanged)
	}
	// A patch of the top-level charts, without the header that names a layout, on a state with layouts.
	var patch map[string]json.RawMessage
	json.Unmarshal([]byte(r.body), &patch)
	// The body for the latest of the page's earlier PATCHes that was taken.
	var after map[string]map[string]json.RawMessage
	json.Unmarshal(patch["after"], &after)
	delete(patch, "after")
	best := uint64(0)
	for k, body := range after {
		n, _ := strconv.ParseUint(k, 10, 64)
		if took, _ := f.taken.Took(n); took && n >= best {
			best, patch = n, body
		}
	}
	if len(patch) == 0 {
		return nil
	}
	if _, knows := patch["layouts"]; f.stored.HasLayouts() && !knows {
		for _, k := range state.MirrorKeys() {
			if _, ok := patch[k]; ok {
				f.refused++
				return fmt.Errorf("HTTP 409: %w", ErrStaleLayout)
			}
		}
	}
	// An edit of a layout that the server no longer has is dropped, and the answer says so.
	var layouts, from map[string]json.RawMessage
	json.Unmarshal(patch["layouts"], &layouts)
	json.Unmarshal(patch[state.LayoutsFromKey], &from)
	var dropped []string
	for id, l := range layouts {
		if _, has := f.stored.Layouts.Get(id); !has && string(l) != "null" && from[id] != nil && string(from[id]) != "[null]" {
			dropped = append(dropped, id)
		}
	}
	slices.Sort(dropped)
	f.merge(string(state.Join(patch)))
	f.taken.Patches = append(slices.Clip(f.taken.Patches), state.TakenPatch{N: r.n, Dropped: dropped})
	return nil
}

// merge is the server's Store.Patch. The caller holds mu.
func (f *fakeServer) merge(body string) {
	var patch map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &patch); err != nil {
		panic(err)
	}
	if err := f.stored.Merge(patch); err != nil {
		panic(err)
	}
	state.DeriveMirror(f.stored)
}

// Set changes the server's state as another page or the desktop app does.
func (f *fakeServer) Set(body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.merge(body)
}

// Drop removes a top-level key from the server's state, as the desktop app can.
func (f *fakeServer) Drop(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.stored.Merge(map[string]json.RawMessage{key: nil}); err != nil {
		panic(err)
	}
}

// answerPatches answers the n oldest PATCHes that wait, one after the other. The server merges those
// that reach it.
func (f *fakeServer) answerPatches(n int, reaches bool, err error) {
	for range n {
		f.tr.settle()
		f.mu.Lock()
		i := slices.IndexFunc(f.patches, func(r *request) bool { return !r.answered })
		if i < 0 {
			f.mu.Unlock()
			panic("no PATCH is waiting")
		}
		if reaches {
			if refusal := f.take(f.patches[i]); err == nil {
				err = refusal
			}
		}
		f.release(f.patches[i], err)
		f.mu.Unlock()
		f.tr.settle()
	}
}

// LetNewest lets the newest waiting PATCH through, before the ones that were sent before it.
func (f *fakeServer) LetNewest() {
	f.tr.settle()
	f.mu.Lock()
	for i := len(f.patches) - 1; ; i-- {
		if i < 0 {
			f.mu.Unlock()
			panic("no PATCH is waiting")
		}
		if r := f.patches[i]; !r.answered {
			f.release(r, f.take(r))
			break
		}
	}
	f.mu.Unlock()
	f.tr.settle()
}

// Let lets the n oldest waiting PATCHes through.
func (f *fakeServer) Let(n int) { f.answerPatches(n, true, nil) }

// Fail fails them: they don't reach the server.
func (f *fakeServer) Fail(n int, err error) { f.answerPatches(n, false, err) }

// Lose fails them after the server has saved them: the answer got lost.
func (f *fakeServer) Lose(n int, err error) { f.answerPatches(n, true, err) }

// answer answers the oldest of rs that waits.
func (f *fakeServer) answer(rs *[]*request, err error) {
	f.tr.settle()
	f.mu.Lock()
	i := slices.IndexFunc(*rs, func(r *request) bool { return !r.answered })
	if i < 0 {
		f.mu.Unlock()
		panic("no request is waiting")
	}
	f.release((*rs)[i], err)
	f.mu.Unlock()
	f.tr.settle()
}

// Answer answers the oldest question about the server's health that is held.
func (f *fakeServer) Answer(err error) { f.answer(&f.questions, err) }

// AnswerState answers the oldest GET that is held, with what the server had when it was asked.
func (f *fakeServer) AnswerState(err error) { f.answer(&f.gets, err) }

// Hold has the questions about the server's health, or the GETs, wait from now on, or not.
func (f *fakeServer) Hold(health, state bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holdHealth, f.holdState = health, state
}

// Patches is the bodies of all PATCHes so far, answered or not.
func (f *fakeServer) Patches() (bodies []string) {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.patches {
		bodies = append(bodies, r.body)
	}
	return bodies
}

// Waiting is whether a PATCH waits for its answer.
func (f *fakeServer) Waiting() bool {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.patches, func(r *request) bool { return !r.answered })
}

func (f *fakeServer) Keepalives() (flags []bool) {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.patches {
		flags = append(flags, r.keepalive)
	}
	return flags
}

// Asked is the keys of the State calls since the page was opened.
func (f *fakeServer) Asked() [][]string {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked[1:])
}

// Stored is the server's state.
func (f *fakeServer) Stored() string {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	return compact(f.stored)
}

func compact(st *state.State) string {
	keys, keyed, err := st.Parts()
	if err != nil {
		panic(err)
	}
	for key, has := range map[string]bool{"drawings": st.Drawings != nil, "layouts": st.Layouts != nil} {
		if has {
			keys[key] = state.Join(keyed[key])
		} else if v, ok := st.Extra[key]; ok {
			keys[key] = v
		}
	}
	return string(state.Join(keys))
}

// clock is a manual Options.After.
type clock struct {
	tr *track

	mu     sync.Mutex
	now    time.Duration
	timers []*alarm
}

type alarm struct {
	at time.Duration
	f  func()
}

func newClock() *clock { return &clock{} }

func (c *clock) After(d time.Duration, f func()) (stop func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := &alarm{c.now + d, f}
	c.timers = append(c.timers, a)
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.timers = slices.DeleteFunc(c.timers, func(x *alarm) bool { return x == a })
	}
}

// Advance moves the time on by d and calls what is due, in order, each after the store has done what the
// one before set off.
func (c *clock) Advance(d time.Duration) {
	c.tr.settle()
	c.mu.Lock()
	end := c.now + d
	for {
		var next *alarm
		for _, a := range c.timers {
			if a.at <= end && (next == nil || a.at < next.at) {
				next = a
			}
		}
		if next == nil {
			break
		}
		c.now = next.at
		c.timers = slices.DeleteFunc(c.timers, func(x *alarm) bool { return x == next })
		c.mu.Unlock()
		next.f()
		c.tr.settle()
		c.mu.Lock()
	}
	c.now = end
	c.mu.Unlock()
}

// open is a page on srv. Pages on one server share the clock.
func open(t *testing.T, srv *fakeServer, clock *clock, o Options) *Store {
	t.Helper()
	o.Transport, o.After = srv, clock.After
	s := Open(context.Background(), o)
	if srv.tr == nil {
		srv.tr = newTrack()
	}
	s.track, clock.tr = srv.tr, srv.tr
	if srv.stateErrAfterOpen != nil {
		srv.stateErr = srv.stateErrAfterOpen
	}
	return s
}

// page is a page on a new server with this state. said is what OnError was called with.
func page(t *testing.T, stored string) (s *Store, srv *fakeServer, c *clock, said *[]string) {
	t.Helper()
	srv, c, said = newFakeServer(stored), newClock(), new([]string)
	s = open(t, srv, c, Options{OnError: func(err error) { *said = append(*said, err.Error()) }})
	if err := s.LoadErr(); err != nil {
		t.Fatal(err)
	}
	return s, srv, c, said
}

// set changes top-level keys of the page's state, and drawings by symbol: the JSON is merged as a patch.
func set(s *Store, body string) {
	var patch map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &patch); err != nil {
		panic(err)
	}
	s.Update("page", func(st *state.State) {
		if err := st.Merge(patch); err != nil {
			panic(err)
		}
	})
}

// drop removes a top-level key from the page's state.
func drop(s *Store, key string) {
	s.Update("page", func(st *state.State) { st.Merge(map[string]json.RawMessage{key: nil}) })
}

// view is the page's state, once the store has done what it can do without the test.
func view(s *Store) (text string) {
	s.track.(*track).settle()
	s.View(func(st *state.State) { text = compact(st) })
	return text
}

func same(t *testing.T, what, got, want string) {
	t.Helper()
	if ok, err := state.SameJSON([]byte(got), []byte(want)); err != nil || !ok {
		t.Errorf("%s is %s; want %s (%v)", what, got, want, err)
	}
}

// sent checks the bodies of all PATCHes so far.
func sent(t *testing.T, srv *fakeServer, want ...string) {
	t.Helper()
	got := srv.Patches()
	if len(got) != len(want) {
		t.Fatalf("%d PATCHes, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		same(t, "PATCH "+string(rune('0'+i)), got[i], want[i])
	}
}

func ptr[T any](v T) *T { return &v }

const (
	ms  = time.Millisecond
	sec = time.Second
)

const base = `{"layout":"1","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","indicators":[]}],` +
	`"watchlists":{"Main":["BINANCE:BTCUSDT"]},` +
	`"drawings":{"BINANCE:BTCUSDT":[{"id":"a","type":"hline","points":[{"time":1,"price":2}]}],"US:AAPL":[]},` +
	`"settings":{"theme":"dark"},"paper":null}`

// ---------- what is sent ----------

func TestNothingChangedSendsNothing(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	s.Update("page", func(*state.State) {})
	clock.Advance(60 * sec)
	sent(t, srv)
	same(t, "the page", view(s), base)
}

func TestOneChangedKeyIsTheWholePatch(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	s.Update("page", func(st *state.State) {
		list, _ := st.Watchlists.Get("Main")
		st.Watchlists.Set("Main", append(slices.Clone(list), "US:AAPL"))
	})
	clock.Advance(400 * ms)
	srv.Let(1)
	if got := srv.Patches(); len(got) != 1 || got[0] != `{"watchlists":{"Main":["BINANCE:BTCUSDT","US:AAPL"]}}` {
		t.Fatalf("patches: %q", got)
	}
}

func TestDrawingsGoBySymbol(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	s.Update("page", func(st *state.State) {
		st.Drawings.Set("US:AAPL", []state.Drawing{{ID: ptr("b"), Type: ptr("vline"), Points: []state.Point{{Time: ptr(3.0), Price: ptr(4.0)}}}})
		st.Drawings.Set("FX:EURUSD", []state.Drawing{})
	})
	clock.Advance(400 * ms)
	sent(t, srv, `{"drawings":{"US:AAPL":[{"id":"b","type":"vline","points":[{"time":3,"price":4}]}],"FX:EURUSD":[]}}`)
}

func TestGoneIsSentAsNull(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	s.Update("page", func(st *state.State) {
		st.Drawings.Delete("US:AAPL")
		st.Layout = nil
	})
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":null,"drawings":{"US:AAPL":null}}`)
}

func TestNextIsTheNewBaseline(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("light") })
	clock.Advance(400 * ms)
	sent(t, srv, `{"settingsChanged":{"theme":"light"}}`)
	srv.Let(1)
	// What was sent isn't sent again with the next edit.
	s.Update("page", func(st *state.State) {
		st.Settings.Theme = ptr("light")
		st.Layout = ptr("2v")
	})
	clock.Advance(60 * sec)
	sent(t, srv, `{"settingsChanged":{"theme":"light"}}`, `{"layout":"2v"}`)
}

// Go has no undefined: a key that the state doesn't have isn't sent.
func TestNullValues(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	s.Update("page", func(st *state.State) {
		st.Paper = json.RawMessage(`{"cash":1}`)
		st.ReplayPaper = nil
	})
	clock.Advance(400 * ms)
	sent(t, srv, `{"paper":{"cash":1}}`)
}

func TestDrawingsNullOrMissing(t *testing.T) {
	for _, stored := range []string{`{"drawings":null}`, `{}`} {
		s, srv, clock, _ := page(t, stored)
		s.Update("page", func(*state.State) {})
		clock.Advance(400 * ms)
		sent(t, srv)
		s.Update("page", func(st *state.State) {
			st.Drawings = state.NewOrdered[[]state.Drawing]()
			st.Drawings.Set("A", []state.Drawing{})
		})
		clock.Advance(400 * ms)
		sent(t, srv, `{"drawings":{"A":[]}}`)
		srv.Let(1)
		same(t, "the server of "+stored, srv.Stored(), `{"drawings":{"A":[]}}`)
	}
}

// ---------- when it is sent ----------

func TestASaveWaitsForMoreEdits(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(300 * ms)
	set(s, `{"settings":{"theme":"light"}}`)
	clock.Advance(300 * ms)
	sent(t, srv)
	clock.Advance(100 * ms)
	sent(t, srv, `{"layout":"2v","settingsChanged":{"theme":"light"}}`)
	srv.Let(1)
	set(s, `{"layout":"2v"}`)
	clock.Advance(60 * sec)
	sent(t, srv, `{"layout":"2v","settingsChanged":{"theme":"light"}}`) // nothing changed, nothing is sent
}

func TestTwoPagesKeepEachOthersEdits(t *testing.T) {
	srv, clock := newFakeServer(base), newClock()
	a, b := open(t, srv, clock, Options{}), open(t, srv, clock, Options{})
	set(a, `{"watchlists":{"Main":["BINANCE:BTCUSDT","US:AAPL"]},"drawings":{"BINANCE:BTCUSDT":[]}}`)
	set(b, `{"settings":{"theme":"light"},"drawings":{"US:AAPL":[{"id":"b"}]}}`)
	clock.Advance(400 * ms)
	srv.Let(2) // b's is for the drawings from before a's, and is refused
	srv.Let(1) // b's again, for the drawings it read after that
	same(t, "the server", srv.Stored(), `{"layout":"1","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","indicators":[]}],`+
		`"watchlists":{"Main":["BINANCE:BTCUSDT","US:AAPL"]},"drawings":{"BINANCE:BTCUSDT":[],"US:AAPL":[{"id":"b"}]},`+
		`"settings":{"theme":"light"},"paper":null}`)
}

func TestAnEditDuringAPatchIsSentAfterIt(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	set(s, `{"layout":"4"}`)
	clock.Advance(10 * sec)
	sent(t, srv, `{"layout":"2v"}`) // never beside it
	srv.Let(1)
	clock.Advance(0)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`)
	srv.Let(1)
	clock.Advance(10 * sec)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`)
	same(t, "the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"4"`, 1))
}

func TestAFailedPatchIsTriedAgainAndSaidOnce(t *testing.T) {
	s, srv, clock, said := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	for range 3 {
		srv.Fail(1, errors.New("no server"))
		clock.Advance(60 * sec)
	}
	if !slices.Equal(*said, []string{"no server"}) {
		t.Fatalf("said: %q", *said)
	}
	srv.Let(1)
	same(t, "the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"2v"`, 1))
	clock.Advance(60 * sec)
	if got := srv.Patches(); len(got) != 4 || got[3] != `{"layout":"2v"}` {
		t.Fatalf("patches: %q", got)
	}
	if !s.Leave() {
		t.Fatal("nothing is unsent, so leaving is safe")
	}
}

// A patch that the server refuses (too large, say) would otherwise be sent every 5 seconds for ever.
func TestTriesGetFurtherApart(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	failsFor := func(seconds int) {
		t.Helper()
		n := len(srv.Patches())
		srv.Fail(1, errors.New("no server"))
		clock.Advance(time.Duration(seconds)*sec - ms)
		if got := len(srv.Patches()); got != n {
			t.Fatalf("%d PATCHes before %d s, want %d", got, seconds, n)
		}
		clock.Advance(ms)
		if got := len(srv.Patches()); got != n+1 {
			t.Fatalf("%d PATCHes after %d s, want %d", got, seconds, n+1)
		}
	}
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	for _, seconds := range []int{5, 10, 20, 40, 60, 60} {
		failsFor(seconds)
	}
	// An edit is tried at once all the same: it may be the one that makes the patch small enough.
	srv.Fail(1, errors.New("no server"))
	set(s, `{"layout":"4"}`)
	clock.Advance(400 * ms)
	if got := srv.Patches(); got[len(got)-1] != `{"layout":"4"}` {
		t.Fatalf("the last PATCH is %s", got[len(got)-1])
	}
	srv.Let(1)
	set(s, `{"layout":"1"}`)
	clock.Advance(400 * ms)
	failsFor(5)
}

func TestAnEditAfterAFailedPatch(t *testing.T) {
	s, srv, clock, said := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	srv.Fail(1, errors.New("no server"))
	set(s, `{"settings":{"theme":"light"}}`)
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"2v","settingsChanged":{"theme":"light"}}`)
	srv.Fail(1, errors.New("no server"))
	if len(*said) != 2 {
		t.Errorf("the new edit isn't saved either, so it is said again: %q", *said)
	}
}

// The server saved the patch and the answer got lost. Going back to the old value is then a change too.
func TestUndoingAFailedEditReachesTheServer(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2v","drawings":{"US:AAPL":[{"id":"b"}],"FX:EURUSD":[{"id":"c"}]}}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	set(s, `{"layout":"1","drawings":{"US:AAPL":[],"FX:EURUSD":null}}`)
	clock.Advance(400 * ms)
	srv.Let(1)
	same(t, "the server", srv.Stored(), base)
}

// ---------- leaving ----------

func TestLeavingSendsAnEditAtOnce(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	if !s.Leave() {
		t.Fatal("nothing to send")
	}
	sent(t, srv)
	set(s, `{"layout":"2v"}`)
	if !s.Leave() {
		t.Fatal("a small PATCH with keepalive arrives")
	}
	sent(t, srv, `{"layout":"2v"}`) // without a move of the clock: the page may be gone in the next moment
	if !slices.Equal(srv.Keepalives(), []bool{true}) {
		t.Fatal("without keepalive")
	}
	if !s.Leave() {
		t.Fatal("the second time")
	}
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2v"}`) // pagehide after beforeunload sends nothing twice
}

func TestLeavingDuringAPatch(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	set(s, `{"settings":{"theme":"light"}}`)
	if !s.Leave() {
		t.Fatal("both are small")
	}
	sent(t, srv, `{"layout":"2v"}`, `{"settingsChanged":{"theme":"light"}}`)
	// The page stays after all, and both fail.
	srv.Fail(2, errors.New("no server"))
	clock.Advance(10 * sec)
	sent(t, srv, `{"layout":"2v"}`, `{"settingsChanged":{"theme":"light"}}`, `{"layout":"2v","settingsChanged":{"theme":"light"}}`)
}

// Leave sends beside a PATCH that is under way, and the server may take the two in the other order. Both
// are answered with ok, and the older value is what the server has. persist.js leaves it at that. A page
// that stays sends once more what two PATCHes had at the same time.
func TestTwoPatchesThatArriveInTheOtherOrder(t *testing.T) {
	s, srv, clock, said := page(t, base)
	set(s, `{"layout":"2v","drawings":{"US:AAPL":[{"id":"b"}]},"active":1}`)
	clock.Advance(400 * ms)
	set(s, `{"layout":"4","drawings":{"US:AAPL":[{"id":"c"}]},"settings":{"theme":"light"}}`)
	if !s.Leave() {
		t.Fatal("both are small")
	}
	srv.LetNewest()
	srv.Let(1)
	clock.Advance(0)
	sent(t, srv,
		`{"layout":"2v","drawings":{"US:AAPL":[{"id":"b"}]},"active":1}`,
		`{"layout":"4","drawings":{"US:AAPL":[{"id":"c"}]},"settingsChanged":{"theme":"light"}}`,
		// The first was for the drawings from before the second, so the server refused it whole. Its keys
		// go again, as the page has them now. The symbol is as the second, which the server took, left it.
		`{"layout":"4","active":1}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	clock.Advance(60 * sec)
	if got := srv.Patches(); len(got) != 3 || len(*said) != 0 {
		t.Errorf("%d PATCHes, said %q", len(got), *said)
	}
	if !s.Leave() {
		t.Error("everything is saved")
	}
}

// pair has a page with two PATCHes under way that both set layout, "2v" and then "4". The server takes
// them in one order or the other, elsewhere happens, and then the page gets its two answers, both ok.
func pair(t *testing.T, newestFirst bool, elsewhere func(*fakeServer)) (*Store, *fakeServer, *clock, *[]string) {
	t.Helper()
	s, srv, clock, said := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	set(s, `{"layout":"4"}`)
	if !s.Leave() {
		t.Fatal("both are small")
	}
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`)
	if newestFirst {
		srv.Set(`{"layout":"4"}`)
		srv.Set(`{"layout":"2v"}`)
	} else {
		srv.Set(`{"layout":"2v"}`)
		srv.Set(`{"layout":"4"}`)
	}
	if elsewhere != nil {
		elsewhere(srv)
	}
	srv.Fail(2, nil) // the answers alone: the server has both
	return s, srv, clock, said
}

// After two PATCHes with the same key the page doesn't know which the server took last, but the server
// does. The page asks, and sends its value again only when the server has the older one of the two. What
// someone else has put there since is later than both, and is taken.
func TestAChangeElsewhereAfterTwoPatches(t *testing.T) {
	for _, newestFirst := range []bool{false, true} {
		for _, when := range []string{"before the answers", "after the page has asked"} {
			var s *Store
			var srv *fakeServer
			var clock *clock
			desktop := func(srv *fakeServer) { srv.Set(`{"layout":"8"}`) }
			if when == "before the answers" {
				s, srv, clock, _ = pair(t, newestFirst, desktop)
			} else if newestFirst {
				continue // the page has sent its value again by then, as an edit that the desktop's change is under
			} else {
				s, srv, clock, _ = pair(t, newestFirst, nil)
				view(s)
				desktop(srv)
			}
			s.Remote("desktop", []string{"layout"})
			clock.Advance(60 * sec)
			same(t, when+": the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"8"`, 1))
			same(t, when+": the page", view(s), srv.Stored())
			sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`)
			if !s.Leave() {
				t.Error("nothing is unsent")
			}
		}
	}
}

// The server took the newer one first: the page finds the older value there and sends the newer again.
func TestTwoPatchesInTheOtherOrderAreAskedAbout(t *testing.T) {
	s, srv, clock, _ := pair(t, true, nil)
	askedIs(t, srv, []string{"layout"})
	clock.Advance(0)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`, `{"layout":"4"}`)
	srv.Let(1)
	clock.Advance(60 * sec)
	same(t, "the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"4"`, 1))
	same(t, "the page", view(s), srv.Stored())
	askedIs(t, srv, []string{"layout"})
}

// In the right order nothing is sent again, and the page has asked once.
func TestTwoPatchesInTheirOrder(t *testing.T) {
	s, srv, clock, _ := pair(t, false, nil)
	clock.Advance(60 * sec)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`)
	askedIs(t, srv, []string{"layout"})
	same(t, "the page", view(s), srv.Stored())
}

// The question fails: it is asked again, and until then nothing is sent over what may be newer.
func TestTheQuestionAfterTwoPatchesFails(t *testing.T) {
	srv, clock := newFakeServer(base), newClock()
	srv.stateErrAfterOpen = errors.New("no server")
	s := open(t, srv, clock, Options{})
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	set(s, `{"layout":"4"}`)
	s.Leave()
	srv.LetNewest()
	srv.Let(1) // the server has "2v"
	clock.Advance(4 * sec)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`)
	srv.mu.Lock()
	srv.stateErr = nil
	srv.mu.Unlock()
	clock.Advance(sec)
	clock.Advance(0)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`, `{"layout":"4"}`)
	srv.Let(1)
	same(t, "the page", view(s), srv.Stored())
}

// The user edits the key while the page asks: that edit is the latest, and is sent as any other.
func TestAnEditWhileThePageAsksAfterTwoPatches(t *testing.T) {
	srv, clock := newFakeServer(base), newClock()
	s := open(t, srv, clock, Options{})
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	set(s, `{"layout":"4"}`)
	s.Leave()
	srv.Hold(false, true)
	srv.LetNewest()
	srv.Let(1) // the server has "2v", and the page asks
	set(s, `{"layout":"6"}`)
	srv.Set(`{"layout":"8"}`)
	srv.AnswerState(nil) // "2v"
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`, `{"layout":"6"}`)
	srv.Hold(false, false)
	srv.Let(1)
	clock.Advance(60 * sec)
	same(t, "the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"6"`, 1))
	same(t, "the page", view(s), srv.Stored())
	if got := srv.Patches(); len(got) != 3 {
		t.Errorf("%d PATCHes", len(got))
	}
}

// One of the two failed: nobody knows whether it arrives, and when. Then the page's value is sent again
// whatever the server says, as after any failed PATCH.
func TestTwoPatchesOfWhichOneFailed(t *testing.T) {
	for _, failed := range []string{"the first", "the second"} {
		s, srv, clock, _ := page(t, base)
		set(s, `{"layout":"2v"}`)
		clock.Advance(400 * ms)
		set(s, `{"layout":"4"}`)
		s.Leave()
		if failed == "the first" {
			srv.Lose(1, errors.New("no answer"))
			srv.Let(1)
		} else {
			srv.Let(1)
			srv.Lose(1, errors.New("no answer"))
		}
		srv.Set(`{"layout":"8"}`)
		s.Remote("desktop", []string{"layout"})
		clock.Advance(60 * sec)
		sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`, `{"layout":"4"}`)
		srv.Let(1)
		same(t, failed+" failed: the page", view(s), srv.Stored())
	}
}

func TestLeavingWhileAsking(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	srv.Hold(true, false)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	sent(t, srv)
	s.Leave()
	sent(t, srv, `{"layout":"2v"}`)
	srv.Answer(nil)
	sent(t, srv, `{"layout":"2v"}`)
}

func TestLeavingIsntSafe(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"strategies":{"big":"`+strings.Repeat("€", 30000)+`"}}`) // 90,000 bytes
	if s.Leave() {
		t.Fatal("a browser drops so large a request with the page")
	}
	if !slices.Equal(srv.Keepalives(), []bool{false}) {
		t.Fatal("with keepalive")
	}
	srv.Let(1)
	if !s.Leave() {
		t.Fatal("it is saved")
	}
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	srv.Fail(1, errors.New("no server"))
	if s.Leave() {
		t.Fatal("saving fails")
	}
	if got := srv.Patches(); len(got) != 3 || got[2] != `{"layout":"2v"}` {
		t.Fatalf("leaving tries once more: %d PATCHes", len(got))
	}
	srv.Let(1)
	if !s.Leave() {
		t.Fatal("it is saved")
	}
}

// Browsers refuse keepalive requests that have more than 64 KiB together.
func TestKeepaliveLimitIsShared(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"strategies":{"a":"`+strings.Repeat("x", 40000)+`"}}`)
	clock.Advance(400 * ms)
	set(s, `{"paper":{"a":"`+strings.Repeat("x", 40000)+`"}}`)
	if s.Leave() {
		t.Fatal("the second one goes without keepalive")
	}
	if !slices.Equal(srv.Keepalives(), []bool{true, false}) {
		t.Fatalf("%v", srv.Keepalives())
	}
}

// ---------- the server ----------

func TestNothingIsSentToAServerThatIsntReady(t *testing.T) {
	s, srv, clock, said := page(t, base)
	srv.mu.Lock()
	srv.health = Health{DataDirID: "e1", DataDir: "/e", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true}
	srv.mu.Unlock()
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	clock.Advance(5 * sec)
	if s.Leave() {
		t.Fatal("the edit has nowhere to go")
	}
	sent(t, srv)
	if !slices.Equal(*said, []string{"TradeCraft now uses another data folder, /e. Reload the page to see it"}) {
		t.Fatalf("said: %q", *said)
	}
	srv.mu.Lock()
	srv.health = Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true}
	srv.mu.Unlock()
	clock.Advance(60 * sec)
	sent(t, srv, `{"layout":"2v"}`)
}

// The shell shows a default without writing it. An Update that changes nothing is no edit, and what the
// page then changes is all that is sent.
func TestAShownDefaultIsntAChange(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	s.Update("page", func(st *state.State) { st.Paper = json.RawMessage("null") })
	clock.Advance(400 * ms)
	sent(t, srv)
	if !s.Leave() {
		t.Fatal("nothing to send")
	}
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2v"}`)
	srv.Let(1)
	set(s, `{"paper":{"cash":5}}`)
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2v"}`, `{"paper":{"cash":5}}`)
}

// Leaving sends the edit while a save asks the server, and the server stops after that.
func TestAFailedQuestionWithNothingToSend(t *testing.T) {
	s, srv, clock, said := page(t, base)
	srv.Hold(true, false)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	s.Leave()
	srv.Let(1)
	srv.Answer(errors.New("no server"))
	if len(*said) != 0 {
		t.Fatalf("said: %q", *said)
	}
	if !s.Leave() {
		t.Fatal("the edit is saved")
	}
}

func TestAskingDoesntSendBesideLeaving(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	srv.Hold(true, false)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	s.Leave()
	set(s, `{"layout":"4"}`)
	srv.Answer(nil)
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2v"}`)
	srv.Hold(false, false)
	srv.Let(1)
	clock.Advance(0)
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4"}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"4"`, 1))
}

func TestWhichServersGetThisPagesChanges(t *testing.T) {
	health := Health{DataDir: "/d", DataDirID: "d1", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true}
	if err := checkServer(health, "d1"); err != nil {
		t.Error(err)
	}
	if err := checkServer(Health{DataDir: "/link-to-d", DataDirID: "d1", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true}, "d1"); err != nil {
		t.Error(err)
	}
	for _, tc := range []struct {
		h         Health
		id, wants string
	}{
		{Health{DataDir: "/e", DataDirID: "e1", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true}, "d1", "TradeCraft now uses another data folder, /e. Reload the page to see it"},
		// An earlier version reports neither, also on the same folder.
		{Health{DataDir: "/d"}, "d1", "an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes"},
		{Health{DataDir: "/d"}, "", "an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes"},
		{Health{}, "d1", "an earlier version of TradeCraft is running, which can't save from this page. Start the newer one again, or reload the page without these changes"},
	} {
		if err := checkServer(tc.h, tc.id); err == nil || err.Error() != tc.wants {
			t.Errorf("%+v: %v", tc.h, err)
		}
	}
}

// persist.test.mjs's three tests of drawingsToSave have no counterpart: a page's drawings are
// state.Drawing values, which have no "done" and which Update hands out as a copy. Its fourth is this one:
// a page that edits one drawing sends every key of the others, schema v2's and those nobody knows, as the
// file had them.
func TestTheV2FixtureSurvivesASave(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "testdata", "drawings-v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, srv, clock, _ := page(t, string(fixture))
	s.Update("page", func(st *state.State) {
		ds, _ := st.Drawings.Get("BINANCE:BTCUSDT")
		ds[1].Color = ptr("#ff0000")
		st.Drawings.Set("BINANCE:BTCUSDT", ds)
	})
	clock.Advance(400 * ms)
	srv.Let(1)

	var want map[string]any
	if err := json.Unmarshal(fixture, &want); err != nil {
		t.Fatal(err)
	}
	want["drawings"].(map[string]any)["BINANCE:BTCUSDT"].([]any)[1].(map[string]any)["color"] = "#ff0000"
	wantText, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the server's state", srv.Stored(), string(wantText))
	if got := srv.Patches(); len(got) != 1 || !strings.HasPrefix(got[0], `{"drawings":{"BINANCE:BTCUSDT":[`) {
		t.Errorf("patches: %.80q", got)
	}
}

// ---------- drawings go for the revision that was read ----------

func revs(srv *fakeServer) (out []bool) {
	srv.tr.settle()
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for _, r := range srv.patches {
		out = append(out, r.rev != "")
	}
	return out
}

// A save with drawings reads the server's first, and its PATCH is for their revision. One without
// drawings asks nothing, and neither does Leave, which has no time.
func TestASaveWithDrawingsReadsThemFirst(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2"}`)
	clock.Advance(400 * ms)
	srv.Let(1)
	if n := srv.Reads(); n != 0 {
		t.Fatalf("a save without drawings read them %d times", n)
	}
	set(s, `{"layout":"3","drawings":{"US:AAPL":[{"id":"b"}]}}`)
	clock.Advance(400 * ms)
	sent(t, srv, `{"layout":"2"}`, `{"layout":"3","drawings":{"US:AAPL":[{"id":"b"}]}}`)
	srv.Let(1)
	set(s, `{"drawings":{"US:AAPL":[{"id":"c"}]}}`)
	if !s.Leave() {
		t.Fatal("a small PATCH")
	}
	srv.Let(1)
	if got := revs(srv); !slices.Equal(got, []bool{false, true, false}) || srv.Reads() != 1 {
		t.Errorf("PATCHes with a revision: %v, after %d reads", got, srv.Reads())
	}
	askedIs(t, srv)
}

// The desktop app adds a drawing to the symbol that the page is saving, and the page has no event of it
// yet. Before the page's read: the list that is sent has it. After the read, while the PATCH is on its way:
// the server refuses the PATCH, and the next one has it.
func TestDrawingsFromElsewhereThatThePageHasntHeardOf(t *testing.T) {
	const elsewhere = `{"drawings":{"US:AAPL":[{"id":"theirs"}]}}`
	want := strings.Replace(base, `"US:AAPL":[]`, `"US:AAPL":[{"id":"theirs"},{"id":"mine"}]`, 1)
	for _, afterRead := range []bool{false, true} {
		s, srv, clock, said := page(t, base)
		heard := hear(s)
		set(s, `{"drawings":{"US:AAPL":[{"id":"mine"}]}}`)
		if !afterRead {
			srv.Set(elsewhere)
		}
		clock.Advance(400 * ms)
		if afterRead {
			sent(t, srv, `{"drawings":{"US:AAPL":[{"id":"mine"}]}}`)
			srv.Set(elsewhere)
			srv.Let(1) // refused
			if srv.refused != 1 {
				t.Fatalf("after the read: %d PATCHes were refused", srv.refused)
			}
			sent(t, srv, `{"drawings":{"US:AAPL":[{"id":"mine"}]}}`, `{"drawings":{"US:AAPL":[{"id":"theirs"},{"id":"mine"}]}}`)
		} else {
			sent(t, srv, `{"drawings":{"US:AAPL":[{"id":"theirs"},{"id":"mine"}]}}`)
		}
		srv.Let(1)
		same(t, "the server", srv.Stored(), want)
		same(t, "the page", view(s), want)
		heardIs(t, heard, state.Change{Origin: "page", Keys: []string{"drawings"}}, state.Change{Origin: OriginResync, Keys: []string{"drawings"}})
		clock.Advance(60 * sec)
		if len(*said) != 0 || !s.Leave() {
			t.Errorf("after the read %v: said %q", afterRead, *said)
		}
		if reads := map[bool]int{false: 1, true: 2}[afterRead]; srv.Reads() != reads {
			t.Errorf("after the read %v: %d reads", afterRead, srv.Reads())
		}
	}
}

// What the read finds for the symbols that the page didn't touch is taken in as well, and isn't sent.
func TestTheReadBringsOtherSymbols(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"drawings":{"US:AAPL":[{"id":"mine"}]}}`)
	srv.Set(`{"drawings":{"FX:EURUSD":[{"id":"theirs"}],"BINANCE:BTCUSDT":null}}`)
	clock.Advance(400 * ms)
	sent(t, srv, `{"drawings":{"US:AAPL":[{"id":"mine"}]}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if !strings.Contains(view(s), `"FX:EURUSD":[{"id":"theirs"}]`) || strings.Contains(view(s), "BINANCE:BTCUSDT\":[") {
		t.Errorf("the page has %s", view(s))
	}
}

// The drawings change under every PATCH. After three the save has failed, which is said once, and it is
// tried again like any other.
func TestDrawingsThatKeepChanging(t *testing.T) {
	s, srv, clock, said := page(t, base)
	set(s, `{"layout":"2","drawings":{"US:AAPL":[{"id":"mine"}]}}`)
	clock.Advance(400 * ms)
	for i := range rounds {
		srv.Set(fmt.Sprintf(`{"drawings":{"FX:EURUSD":[{"id":"e%d"}]}}`, i))
		srv.Let(1)
	}
	if got := srv.Patches(); len(got) != rounds || srv.refused != rounds || srv.Reads() != rounds {
		t.Fatalf("%d PATCHes, %d refused, %d reads", len(got), srv.refused, srv.Reads())
	}
	if len(*said) != 1 || !strings.Contains((*said)[0], "drawings changed") {
		t.Fatalf("said %q", *said)
	}
	if s.Leave() {
		t.Error("the edit isn't saved")
	}
	srv.Let(1) // leaving tries the failing save at once
	same(t, "the server", srv.Stored(), view(s))
	if !strings.Contains(srv.Stored(), `"layout":"2"`) || !strings.Contains(srv.Stored(), `"mine"`) || !strings.Contains(srv.Stored(), `"e2"`) {
		t.Errorf("the server has %s", srv.Stored())
	}
	clock.Advance(60 * sec)
	if got := srv.Patches(); len(got) != rounds+1 {
		t.Errorf("%d PATCHes: %q", len(got), got)
	}
}

// A read that fails sends nothing, and the save is tried again.
func TestTheDrawingsCantBeRead(t *testing.T) {
	s, srv, clock, said := page(t, base)
	srv.mu.Lock()
	srv.drawingsErr = errors.New("no server")
	srv.mu.Unlock()
	set(s, `{"layout":"2","drawings":{"US:AAPL":[{"id":"mine"}]}}`)
	clock.Advance(400 * ms)
	sent(t, srv)
	if len(*said) != 1 || (*said)[0] != "no server" {
		t.Fatalf("said %q", *said)
	}
	srv.mu.Lock()
	srv.drawingsErr = nil
	srv.mu.Unlock()
	clock.Advance(5 * sec)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))
	if len(*said) != 1 {
		t.Errorf("said %q", *said)
	}
}

// A save doesn't read the drawings while a fetch is under way, nor does a fetch start during the read: of
// two answers that cross, the older one would be taken in last.
func TestTheReadAndAFetchTakeTurns(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	srv.Hold(false, true)
	srv.Set(`{"drawings":{"US:AAPL":[{"id":"theirs"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	set(s, `{"drawings":{"US:AAPL":[{"id":"mine"}]}}`)
	clock.Advance(400 * ms)
	if srv.Reads() != 0 {
		t.Fatal("the drawings were read during a fetch")
	}
	srv.Hold(false, false)
	srv.AnswerState(nil)
	sent(t, srv, `{"drawings":{"US:AAPL":[{"id":"theirs"},{"id":"mine"}]}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))

	// The other way round.
	srv.mu.Lock()
	srv.holdDrawings = true
	srv.mu.Unlock()
	set(s, `{"drawings":{"US:AAPL":[{"id":"theirs"},{"id":"mine"},{"id":"more"}]}}`)
	clock.Advance(400 * ms)
	srv.Set(`{"layout":"9"}`)
	s.Remote("desktop", []string{"layout"})
	askedIs(t, srv, []string{"drawings"})
	srv.AnswerDrawings(nil)
	askedIs(t, srv, []string{"drawings"}) // the PATCH is under way, and its end asks
	srv.Let(1)
	askedIs(t, srv, []string{"drawings"}, []string{"layout"})
	same(t, "the server", srv.Stored(), view(s))
	if !strings.Contains(view(s), `"layout":"9"`) || !strings.Contains(view(s), `"more"`) {
		t.Errorf("the page has %s", view(s))
	}
}

// The answer to a PATCH got lost, and the page takes its drawing away again before the next save. The
// list that the server has then is the page's own, from that PATCH, and nothing from elsewhere: the
// drawing stays away.
func TestTheServersListIsThePagesOwnAfterALostAnswer(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"drawings":{"US:AAPL":[{"id":"mine"}],"FX:EURUSD":[{"id":"e"}]}}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	set(s, `{"drawings":{"US:AAPL":[],"FX:EURUSD":null}}`)
	clock.Advance(5 * sec)
	srv.Let(1)
	same(t, "the server", srv.Stored(), base)
	same(t, "the page", view(s), base)
}

// The answer to a PATCH got lost, and the page draws n. The desktop app adds x, which the page takes in,
// and takes it away again (undo) before the page saves. The server's list is then the very list of the
// lost PATCH, but x was on the server after it: the list is the desktop's, x stays away, and n goes.
func TestAnUndoElsewhereAfterALostAnswerStays(t *testing.T) {
	s, srv, clock, _ := page(t, `{"drawings":{"S":[{"id":"a"}]}}`)
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"n"}]}}`)
	srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"x"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	same(t, "the page", view(s), `{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"x"},{"id":"n"}]}}`)
	srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	same(t, "the page", view(s), `{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"n"}]}}`)
	clock.Advance(5 * sec)
	srv.Let(1)
	same(t, "the server", srv.Stored(), `{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"n"}]}}`)
	same(t, "the page", view(s), srv.Stored())

	// The same with a move of a that the desktop app takes back.
	s, srv, clock, _ = page(t, `{"drawings":{"S":[{"id":"a","p":1}]}}`)
	set(s, `{"drawings":{"S":[{"id":"a","p":1},{"id":"m"}]}}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	set(s, `{"drawings":{"S":[{"id":"a","p":1},{"id":"m"},{"id":"n"}]}}`)
	srv.Set(`{"drawings":{"S":[{"id":"a","p":2},{"id":"m"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	srv.Set(`{"drawings":{"S":[{"id":"a","p":1},{"id":"m"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	clock.Advance(5 * sec)
	srv.Let(1)
	same(t, "the server", srv.Stored(), `{"drawings":{"S":[{"id":"a","p":1},{"id":"m"},{"id":"n"}]}}`)
	same(t, "the page", view(s), srv.Stored())
}

// Two PATCHes lose their answers, and the page sees that the server has the list of the second. When the
// desktop app then removes what the second added, the list is the first one's again, but it is the
// desktop's: n stays away.
func TestARemovalElsewhereAfterTheServerHadThePagesListStays(t *testing.T) {
	s, srv, clock, _ := page(t, `{"drawings":{"S":[{"id":"a"}]}}`)
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"n"}]}}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	srv.Set(`{"layout":"9"}`)
	s.Remote("desktop", []string{"layout", "drawings"})
	sent(t, srv, `{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`, `{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"n"}]}}`)
	same(t, "the page", view(s), `{"layout":"9","drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"n"}]}}`)
	srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	same(t, "the page", view(s), `{"layout":"9","drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	clock.Advance(60 * sec)
	for srv.Waiting() {
		srv.Let(1)
	}
	same(t, "the server", srv.Stored(), `{"layout":"9","drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	same(t, "the page", view(s), srv.Stored())
}

// A PATCH times out before the server has written it, the retry reads the list the first PATCH was made
// for and is sent for the same revision, and then the first PATCH lands. The user deletes m meanwhile:
// the retry's 409 read finds the first PATCH's list, which is still the page's own, and m stays deleted.
func TestALostPatchThatLandsAfterItsRetryKeepsADeletion(t *testing.T) {
	s, srv, clock, _ := page(t, `{"drawings":{"S":[{"id":"a"}]}}`)
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	clock.Advance(400 * ms)
	srv.Fail(1, errors.New("timeout"))
	clock.Advance(5 * sec)
	srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	set(s, `{"drawings":{"S":[{"id":"a"}]}}`)
	clock.Advance(60 * sec)
	for srv.Waiting() {
		srv.Let(1)
		clock.Advance(60 * sec)
	}
	same(t, "the server", srv.Stored(), `{"drawings":{"S":[{"id":"a"}]}}`)
	same(t, "the page", view(s), `{"drawings":{"S":[{"id":"a"}]}}`)
}

// A lost PATCH's list is still on the server and the page reads it twice, an event and then its save,
// with the user's edits in between and a 409 round from a drawing the desktop adds: nothing of the
// page's is lost or kept.
func TestALostPatchsListReadTwiceLosesNothing(t *testing.T) {
	s, srv, clock, _ := page(t, `{"drawings":{"S":[{"id":"a"}]}}`)
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"n"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"n"},{"id":"p"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	clock.Advance(5 * sec)
	srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"m"},{"id":"x"}]}}`)
	for i := 0; srv.Waiting() && i < 6; i++ {
		srv.Let(1)
		clock.Advance(60 * sec)
	}
	same(t, "the server", srv.Stored(), `{"drawings":{"S":[{"id":"a"},{"id":"x"},{"id":"n"},{"id":"p"}]}}`)
	same(t, "the page", view(s), srv.Stored())
}

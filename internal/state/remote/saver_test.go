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
	page      string // and its page
	taken     Taken  // what the server knew of the page's PATCHes when it answered
	reached   bool   // of a PATCH: the server has taken or refused it, and not answered yet (Reach)
	refusal   error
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
	taken    map[string]*Taken // by page: "" for the only one
	forgot   bool
	asks     int
	askErr   error
	onTheWay []*request // PATCHes that timed out for the page and may still reach the server
}

func newFakeServer(stored string) *fakeServer {
	st, err := state.Parse([]byte(stored))
	if err != nil {
		panic(err)
	}
	return &fakeServer{stored: st, health: Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}, taken: map[string]*Taken{}}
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
	t := f.ledger(r.page)
	r.taken = Taken{From: t.From, Top: t.Top, Patches: slices.Clone(t.Patches)}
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
	return f.patch("", body, keepalive, rev, n)
}

func (f *fakeServer) patch(page string, body []byte, keepalive bool, rev string, n uint64) (Taken, error) {
	r := &request{body: string(body), keepalive: keepalive, rev: rev, n: n, page: page, answer: make(chan error, 1)}
	f.mu.Lock()
	if string(body) == "{}" {
		defer f.mu.Unlock()
		f.asks++
		if f.askErr != nil {
			return Taken{}, f.askErr
		}
		err := f.take(r) // late, when a PATCH with a higher number came first
		f.answered(r)
		return r.taken, err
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
	f.taken, f.forgot = map[string]*Taken{}, true
}

// ledger is what the server knows of a page's PATCHes. The caller holds mu.
func (f *fakeServer) ledger(page string) *Taken {
	if f.taken[page] == nil {
		f.taken[page] = &Taken{From: 1}
		if f.forgot {
			f.taken[page] = &Taken{}
		}
	}
	return f.taken[page]
}

// second is the fake server for a second page, whose numbers the server keeps apart.
type second struct{ *fakeServer }

func (p second) Patch(ctx context.Context, body []byte, keepalive bool, rev string, n uint64) (Taken, error) {
	return p.patch("second", body, keepalive, rev, n)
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
	taken := f.ledger(r.page)
	if taken.Top == 0 && taken.From == 0 {
		taken.From = r.n
	}
	if r.n <= taken.Top {
		f.refused++
		return fmt.Errorf("HTTP 409: %w", ErrLate)
	}
	taken.Top = r.n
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
		if took, _ := taken.Took(n); took && n >= best {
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
	had := map[string]bool{}
	for _, id := range f.stored.Layouts.Keys() {
		had[id] = true
	}
	f.merge(string(state.Join(patch)))
	// A layout that the server made by itself, of the charts of a state without layouts.
	var made []string
	for _, id := range f.stored.Layouts.Keys() {
		if _, sent := layouts[id]; !had[id] && !sent {
			made = append(made, id)
		}
	}
	taken.Patches = append(slices.Clip(taken.Patches), state.TakenPatch{N: r.n, Dropped: dropped, Made: made})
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
		if r := f.patches[i]; reaches {
			if !r.reached {
				r.refusal = f.take(r)
			}
			if err == nil {
				err = r.refusal
			}
		}
		f.release(f.patches[i], err)
		f.mu.Unlock()
		f.tr.settle()
	}
}

// Reach has the oldest waiting PATCH reach the server, which takes it and doesn't answer yet.
func (f *fakeServer) Reach() {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.patches, func(r *request) bool { return !r.answered && !r.reached })
	if i < 0 {
		panic("no PATCH is waiting")
	}
	f.patches[i].reached, f.patches[i].refusal = true, f.take(f.patches[i])
}

// Timeout fails the oldest waiting PATCH for the page while it is still on its way: Arrive has it reach
// the server after all.
func (f *fakeServer) Timeout() {
	f.tr.settle()
	f.mu.Lock()
	i := slices.IndexFunc(f.patches, func(r *request) bool { return !r.answered })
	if i < 0 {
		f.mu.Unlock()
		panic("no PATCH is waiting")
	}
	f.onTheWay = append(f.onTheWay, f.patches[i])
	f.release(f.patches[i], errors.New("timeout"))
	f.mu.Unlock()
	f.tr.settle()
}

// Arrive has the oldest PATCH that timed out reach the server, and is the server's refusal of it.
func (f *fakeServer) Arrive() error {
	f.tr.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.onTheWay[0]
	f.onTheWay = f.onTheWay[1:]
	return f.take(r)
}

// LetNewest lets the newest waiting PATCH through, before the ones that were sent before it.
func (f *fakeServer) LetNewest() { f.LetAt(-1) }

// LetAt lets one of the waiting PATCHes through: the one that k others were sent before, or with -1 the
// newest.
func (f *fakeServer) LetAt(k int) {
	f.tr.settle()
	f.mu.Lock()
	var waiting []*request
	for _, r := range f.patches {
		if !r.answered {
			waiting = append(waiting, r)
		}
	}
	if k < 0 {
		k = len(waiting) - 1
	}
	if k < 0 || k >= len(waiting) {
		f.mu.Unlock()
		panic("no PATCH is waiting")
	}
	f.release(waiting[k], f.take(waiting[k]))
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
	if o.After = clock.After; o.Transport == nil {
		o.Transport = srv
	}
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
	if got := srv.Patches(); len(got) != 1 || got[0] != `{"listsChanged":{"watchlists":{"Main":{"from":["BINANCE:BTCUSDT"],"to":["BINANCE:BTCUSDT","US:AAPL"]}}}}` {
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
	a, b := open(t, srv, clock, Options{}), open(t, srv, clock, Options{Transport: second{srv}})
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
	second := `{"layout":"2v","settingsChanged":{"theme":"light"},"after":{"1":{"settingsChanged":{"theme":"light"}}}}`
	sent(t, srv, `{"layout":"2v"}`, second)
	// The page stays after all, and both fail.
	srv.Fail(2, errors.New("no server"))
	clock.Advance(10 * sec)
	sent(t, srv, `{"layout":"2v"}`, second, `{"layout":"2v","settingsChanged":{"theme":"light"}}`)
	if srv.Asks() != 1 {
		t.Errorf("the page asked %d times which of the two the server took", srv.Asks())
	}
}

// Leave sends beside a PATCH that is under way, and the two may come in the other order. The later one
// has all that the earlier one has, and the server refuses the earlier one when it comes second: nothing is
// missing, nothing is sent again and nothing is said.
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
	clock.Advance(60 * sec)
	same(t, "the server", srv.Stored(), view(s))
	same(t, "the server", srv.Stored(), strings.NewReplacer(`"layout":"1"`, `"layout":"4","active":1`, `"US:AAPL":[]`, `"US:AAPL":[{"id":"c"}]`, "dark", "light").Replace(base))
	if got := srv.Patches(); len(got) != 2 || len(*said) != 0 || srv.Asks() != 0 {
		t.Errorf("%d PATCHes, %d questions, said %q", len(got), srv.Asks(), *said)
	}
	if !s.Leave() {
		t.Error("everything is saved")
	}
}

// pair has a page with two PATCHes under way that both set layout, "2v" and then "4".
func pair(t *testing.T) (*Store, *fakeServer, *clock, *[]string) {
	t.Helper()
	s, srv, clock, said := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	set(s, `{"layout":"4"}`)
	if !s.Leave() {
		t.Fatal("both are small")
	}
	sent(t, srv, `{"layout":"2v"}`, `{"layout":"4","after":{"1":{"layout":"4"}}}`)
	return s, srv, clock, said
}

// What someone else has put there after the two is later than both, and is taken: the page sends nothing
// again, in whichever order its two came.
func TestAChangeElsewhereAfterTwoPatches(t *testing.T) {
	for _, both := range []bool{true, false} {
		s, srv, clock, said := pair(t)
		srv.Reach()
		if both {
			srv.Reach()
		} else {
			srv.Fail(1, errors.New("no server")) // the first, which the server has
			srv.Fail(1, errors.New("no server")) // the second, which never arrives
			sent(t, srv, `{"layout":"2v"}`, `{"layout":"4","after":{"1":{"layout":"4"}}}`)
			clock.Advance(60 * sec)
			srv.Reach() // the page has asked, and sent "4" again
		}
		srv.Set(`{"layout":"8"}`)
		s.Remote("desktop", []string{"layout"})
		if both {
			srv.Let(2)
		} else {
			srv.Let(1)
		}
		clock.Advance(60 * sec)
		same(t, "the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"8"`, 1))
		same(t, "the page", view(s), srv.Stored())
		if got := srv.Patches(); len(got) != map[bool]int{true: 2, false: 3}[both] || len(*said) != map[bool]int{true: 0, false: 1}[both] {
			t.Errorf("%d PATCHes, said %q", len(got), *said)
		}
		if !s.Leave() {
			t.Error("nothing is unsent")
		}
	}
}

// One of the two got no answer. The page asks which of them the server took, and sends again only what
// the server doesn't have.
func TestTwoPatchesOfWhichOneGotNoAnswer(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lose  func(srv *fakeServer)
		again bool
	}{
		{"the first arrived", func(srv *fakeServer) { srv.Lose(1, errors.New("no answer")); srv.Let(1) }, false},
		{"the second arrived", func(srv *fakeServer) { srv.Let(1); srv.Lose(1, errors.New("no answer")) }, false},
		{"the first never arrived", func(srv *fakeServer) { srv.Fail(1, errors.New("no answer")); srv.Let(1) }, false},
		{"the second never arrived", func(srv *fakeServer) { srv.Let(1); srv.Fail(1, errors.New("no answer")) }, true},
	} {
		s, srv, clock, _ := pair(t)
		tc.lose(srv)
		clock.Advance(60 * sec)
		want := 2
		if tc.again {
			want = 3
			srv.Let(1)
		}
		if got := srv.Patches(); len(got) != want {
			t.Errorf("%s: the PATCHes are %q", tc.name, got)
		}
		same(t, tc.name+": the server", srv.Stored(), strings.Replace(base, `"layout":"1"`, `"layout":"4"`, 1))
		same(t, tc.name+": the page", view(s), srv.Stored())
		if !s.Leave() {
			t.Errorf("%s: nothing is unsent", tc.name)
		}
	}
}

// The user sets something, takes it back while the PATCH with it is under way, and leaves. Whether the
// second PATCH has to take it back on the server depends on whether the first one arrived, which the page
// doesn't know and the server does: the PATCH has a body for either case.
func TestAnEditTakenBackWhileItsPatchIsUnderWay(t *testing.T) {
	for _, first := range []string{"arrives", "never arrives", "arrives late"} {
		s, srv, clock, said := page(t, base)
		set(s, `{"settings":{"theme":"light"},"layout":"2v"}`)
		clock.Advance(400 * ms)
		set(s, `{"settings":{"theme":"dark"},"layout":"1"}`)
		if !s.Leave() {
			t.Fatal("both are small")
		}
		sent(t, srv, `{"layout":"2v","settingsChanged":{"theme":"light"}}`, `{"after":{"1":{"layout":"1","settingsChanged":{"theme":"dark"}}}}`)
		switch first {
		case "arrives":
			srv.Let(2)
		case "never arrives":
			srv.Fail(1, errors.New("no answer"))
			srv.Let(1)
		default:
			srv.LetNewest()
			srv.Let(1)
		}
		clock.Advance(60 * sec)
		same(t, "the first "+first+": the server", srv.Stored(), base)
		same(t, "the first "+first+": the page", view(s), base)
		if got := srv.Patches(); len(got) != 2 {
			t.Errorf("the first %s: the PATCHes are %q, said %q", first, got, *said)
		}
		if !s.Leave() {
			t.Errorf("the first %s: nothing is unsent", first)
		}
	}
}

// A server that was started again without the numbers it took can't say what became of a PATCH. The page
// counts it as not taken and asks for the whole state, so it shows what the server has.
func TestAServerThatForgotThePatches(t *testing.T) {
	s, srv, clock, _ := page(t, base)
	set(s, `{"layout":"2v"}`)
	clock.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	set(s, `{"layout":"1"}`) // taken back
	srv.Restart()
	clock.Advance(60 * sec)
	sent(t, srv, `{"layout":"2v"}`)
	askedIs(t, srv, nil)
	same(t, "the page", view(s), strings.Replace(base, `"layout":"1"`, `"layout":"2v"`, 1))
	same(t, "the server", srv.Stored(), view(s))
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
	srv.health = Health{DataDirID: "e1", DataDir: "/e", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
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
	srv.health = Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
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
	health := Health{DataDir: "/d", DataDirID: "d1", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}
	if err := checkServer(health, "d1"); err != nil {
		t.Error(err)
	}
	if err := checkServer(Health{DataDir: "/link-to-d", DataDirID: "d1", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}, "d1"); err != nil {
		t.Error(err)
	}
	for _, tc := range []struct {
		h         Health
		id, wants string
	}{
		{Health{DataDir: "/e", DataDirID: "e1", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}, "d1", "TradeCraft now uses another data folder, /e. Reload the page to see it"},
		// A paired browser isn't told the folder.
		{Health{DataDirID: "e1", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}, "d1", "TradeCraft now uses another data folder. Reload the page to see it"},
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
	srv.Set(`{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	s.Remote("desktop", []string{"drawings"})
	// Until the page has asked what became of its PATCH, it takes nothing in for that symbol.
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
	clock.Advance(60 * sec)
	for srv.Waiting() {
		srv.Let(1)
	}
	same(t, "the server", srv.Stored(), `{"layout":"9","drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	same(t, "the page", view(s), srv.Stored())
}

// A PATCH times out before the server has read it, the page asks and is told that the server didn't take
// it, and then the PATCH arrives after all: the server refuses it, because the question had a later number.
// The user deletes m meanwhile, and m stays deleted.
func TestALostPatchThatLandsAfterItsRetryKeepsADeletion(t *testing.T) {
	s, srv, clock, _ := page(t, `{"drawings":{"S":[{"id":"a"}]}}`)
	set(s, `{"drawings":{"S":[{"id":"a"},{"id":"m"}]}}`)
	clock.Advance(400 * ms)
	srv.Timeout()
	clock.Advance(5 * sec)
	if err := srv.Arrive(); !errors.Is(err, ErrLate) {
		t.Fatalf("the server takes a PATCH that the page had asked about: %v", err)
	}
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

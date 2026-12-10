package remote

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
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

// Two pages and the desktop app edit one state, which a real state.Store has, while everything between
// them goes wrong in an order that a seed decides. In the end both pages must show what the server has.
//
// Only the test's goroutine draws numbers, changes the store and answers requests, each after the pages'
// goroutines have done what they can. Requests that two of those goroutines start in one step come in
// the scheduler's order, so pending sorts them before anything is drawn for them: a seed gives the same
// run every time, which TestASeedRepeats checks.

// world is the server and what is on its way to and from the pages.
type world struct {
	t     *testing.T
	seed  uint64
	edits int // every edit has a number, for the tally values
	rng   *rand.Rand
	tr    *track
	clock *clock
	store *state.Store
	pages []*visitor
	log   []string // what happened, for a seed that fails

	// many is for TestManyDrawingsConverge: every edit adds, removes or changes one drawing of the symbol
	// S:many, each with an id of its own, so that the pages merge lists of several drawings.
	many bool

	mu         sync.Mutex
	opening    bool // a page is loading: its GET is answered at once
	healthDown bool
	patches    []*flown
	gets       []*asked
	// sortedPatches and sortedGets are how many of them pending has put in an order of its own.
	sortedPatches, sortedGets int
}

// visitor is one page, its event stream and what its user did.
type visitor struct {
	s      *Store
	origin string
	up     bool           // the stream is open
	events []state.Change // sent on the stream, not yet at the page
	// chose has every value that the user gave a part, as JSON text, "null" for a deletion. last is the
	// latest one. The parts are "k:<key>" and "d:<symbol>".
	chose map[string]map[string]bool
	last  map[string]string
	// For the tally parts, whose values are never chosen twice. acked has "<part>=<value>" for the values
	// that a PATCH brought to the server and that were answered with ok. failedAt has, for a part of every
	// PATCH that got an error, how many PATCHes there were by then: the next one may send the part again
	// without knowing better. sawOlder has the same counts for a part of which answers from the server had
	// an older value of the page's own: the next PATCH may put the newer one there again. Both have every
	// count, since the PATCH that one allows may still be on its way when the next comes.
	acked    map[string]bool
	failedAt map[string][]int
	sawOlder map[string][]int
	// touched has the ids of the drawings of S:many that the user added or changed (see TestManyDrawingsConverge).
	touched map[string]bool
}

// flown is a PATCH on its way. It arrives or is dropped, and is answered after that.
type flown struct {
	page                       int
	body                       []byte
	rev                        string // of the drawings it is for, or empty
	answer                     chan error
	arrived, dropped, answered bool
	refused                    bool // it arrived when the drawings had another revision
}

// asked is a GET with the answer that the server gave when it came.
type asked struct {
	page     int
	keys     []string // nil for the whole state
	reply    []byte
	rev      string // of a read of the drawings
	answer   chan error
	answered bool
}

// link is a page's Transport.
type link struct {
	w    *world
	page int
}

func (l link) Health(context.Context) (Health, error) {
	l.w.mu.Lock()
	defer l.w.mu.Unlock()
	if l.w.healthDown {
		return Health{}, errors.New("no server")
	}
	return Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true}, nil
}

func (l link) State(_ context.Context, keys, layouts []string) ([]byte, error) {
	reply := []byte(l.w.store.Raw())
	if keys != nil {
		reply = l.w.store.PickLayouts(keys, layouts)
	}
	l.w.mu.Lock()
	if l.w.opening {
		l.w.mu.Unlock()
		return reply, nil
	}
	a := &asked{page: l.page, keys: slices.Clone(keys), reply: reply, answer: make(chan error, 1)}
	l.w.gets = append(l.w.gets, a)
	l.w.mu.Unlock()
	l.w.tr.add(0, 1)
	if err := <-a.answer; err != nil {
		return nil, err
	}
	return a.reply, nil
}

// Drawings is a GET like any other on its way, which has the drawings and their revision.
func (l link) Drawings(context.Context) (string, []byte, error) {
	rev, drawings := l.w.store.Drawings()
	a := &asked{page: l.page, keys: []string{"drawings"}, rev: rev, answer: make(chan error, 1)}
	a.reply = state.Join(map[string]json.RawMessage{"drawings": drawings})
	l.w.mu.Lock()
	l.w.gets = append(l.w.gets, a)
	l.w.mu.Unlock()
	l.w.tr.add(0, 1)
	if err := <-a.answer; err != nil {
		return "", nil, err
	}
	return a.rev, drawings, nil
}

func (l link) Patch(_ context.Context, body []byte, _ bool, rev string) error {
	f := &flown{page: l.page, body: slices.Clone(body), rev: rev, answer: make(chan error, 1)}
	l.w.mu.Lock()
	l.w.patches = append(l.w.patches, f)
	l.w.mu.Unlock()
	l.w.tr.add(0, 1)
	return <-f.answer
}

const randomStart = `{"layout":"a","shared":"a","tally":"start","drawings":{"S:shared":[],"S:tally":[{"id":"t","text":"start"}]}}`

// The tally parts, a key and a symbol that everyone edits, get a new value with every edit, which names
// who chose it: "p0-17", or [{"id":"t","text":"p0-17"}]. With them the test sees whose value the server has.
//
// A symbol's list here is one drawing, always with the same id, or none. This test is about parts, which
// are sent and taken whole, and an edit of that one drawing is the whole part: a page that merges the
// server's list with its unsent edit by id (state.MergeDrawings) comes out with its own list.
var tallyParts = []string{"k:tally", "d:S:tally"}

func tallyValue(id, who string, n int) string {
	if id[0] == 'd' {
		return fmt.Sprintf(`[{"id":"t","text":"%s-%d"}]`, who, n)
	}
	return fmt.Sprintf(`"%s-%d"`, who, n)
}

// by is whether a tally value was chosen by who.
func by(value, who string) bool { return strings.Contains(value, `"`+who+`-`) }

// tallies is the tally parts' values in a state's JSON, and those of them that the keys cover.
func tallies(text []byte, keys []string) map[string]string {
	var top, symbols map[string]json.RawMessage
	json.Unmarshal(text, &top)
	json.Unmarshal(top["drawings"], &symbols)
	out := map[string]string{}
	if keys == nil || slices.Contains(keys, "tally") {
		out["k:tally"] = string(top["tally"])
	}
	if keys == nil || slices.Contains(keys, "drawings") {
		out["d:S:tally"] = string(symbols["S:tally"])
	}
	return out
}

func newWorld(t *testing.T, seed uint64) *world {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, state.File), []byte(randomStart), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	w := &world{t: t, seed: seed, rng: rand.New(rand.NewPCG(seed, 1)), tr: newTrack(), clock: newClock(), store: store, opening: true}
	w.clock.tr = w.tr
	for i := range 2 {
		v := &visitor{origin: fmt.Sprintf("http:p%d", i), up: true, chose: map[string]map[string]bool{}, last: map[string]string{},
			acked: map[string]bool{}, failedAt: map[string][]int{}, sawOlder: map[string][]int{}, touched: map[string]bool{}}
		v.s = Open(context.Background(), Options{Transport: link{w, i}, After: w.clock.After})
		if err := v.s.LoadErr(); err != nil {
			t.Fatal(err)
		}
		v.s.track = w.tr
		w.pages = append(w.pages, v)
	}
	w.opening = false
	// The server's event stream: every change goes to the pages whose stream is open.
	store.Subscribe(func(c state.Change) {
		for _, v := range w.pages {
			if v.up {
				v.events = append(v.events, c)
			}
		}
	})
	return w
}

func (w *world) note(format string, args ...any) {
	w.log = append(w.log, fmt.Sprintf(format, args...))
}

func (w *world) fail(format string, args ...any) {
	w.t.Helper()
	w.t.Fatalf("seed %d: %s\nthe server has %s\npage 0 has %s\npage 1 has %s\nthe last steps:\n%s", w.seed, fmt.Sprintf(format, args...),
		w.store.Raw(), view(w.pages[0].s), view(w.pages[1].s), strings.Join(w.log[max(0, len(w.log)-60):], "\n"))
}

// edit is a change of one or two parts by actor: 0 and 1 are the pages, 2 is the desktop app. Each has
// a key and a symbol of its own and shares two keys and a symbol with the others. The values are few, so
// that an edit often goes back to an earlier value or to what someone else chose.
func (w *world) edit(actor int) (patch map[string]json.RawMessage, chosen map[string]string) {
	name := []string{"0", "1", "D"}[actor]
	patch, chosen = map[string]json.RawMessage{}, map[string]string{}
	drawings := map[string]json.RawMessage{}
	who := []string{"p0", "p1", "D"}[actor]
	for range 1 + w.rng.IntN(2) {
		w.edits++
		switch kind := w.rng.IntN(6); {
		case kind == 0:
			chosen["k:tally"] = tallyValue("k:tally", who, w.edits)
			patch["tally"] = json.RawMessage(chosen["k:tally"])
		case kind == 1:
			chosen["d:S:tally"] = tallyValue("d:S:tally", who, w.edits)
			drawings["S:tally"] = json.RawMessage(chosen["d:S:tally"])
		case kind < 4:
			key := []string{"layout", "shared", "own" + name}[w.rng.IntN(3)]
			value := []string{`"a"`, `"b"`, `"c"`, "null"}[w.rng.IntN(4)]
			chosen["k:"+key] = value
			if value == "null" {
				patch[key] = nil // the key is removed
			} else {
				patch[key] = json.RawMessage(value)
			}
		default:
			sym := []string{"S:shared", "S:" + name}[w.rng.IntN(2)]
			value := []string{`[]`, `[{"id":"x","text":"a"}]`, `[{"id":"x","text":"b"}]`, "null"}[w.rng.IntN(4)]
			chosen["d:"+sym] = value
			drawings[sym] = json.RawMessage(value)
		}
	}
	if len(drawings) > 0 {
		patch["drawings"] = state.Join(drawings)
	}
	return patch, chosen
}

// editOne is an edit of one drawing of S:many by actor, as the app makes it: in the list as the actor has
// it. It adds a drawing with a new id, removes one, or gives one a new text or colour.
func (w *world) editOne(actor int) (edit func(*state.State), what string) {
	w.edits++
	n, kind, at := w.edits, w.rng.IntN(5), w.rng.IntN(1000)
	who := []string{"p0", "p1", "D"}[actor]
	return func(st *state.State) {
		if st.Drawings == nil {
			st.Drawings = state.NewOrdered[[]state.Drawing]()
		}
		list, _ := st.Drawings.Get("S:many")
		list = slices.Clone(list)
		touch := func(d state.Drawing) {
			if actor < 2 {
				w.pages[actor].touched[*d.ID] = true
			}
		}
		switch {
		case kind < 2 || len(list) == 0:
			list = append(list, state.Drawing{ID: ptr(fmt.Sprintf("%s-%d", who, n)), Type: ptr("hline")})
			touch(list[len(list)-1])
		case kind == 2:
			i := at % len(list)
			list = slices.Delete(list, i, i+1)
		case kind == 3:
			d := &list[at%len(list)]
			d.Text = ptr(fmt.Sprintf("%s-%d", who, n))
			touch(*d)
		default:
			d := &list[at%len(list)]
			d.Color = ptr(fmt.Sprintf("#%s-%d", who, n))
			touch(*d)
		}
		st.Drawings.Set("S:many", list)
	}, fmt.Sprintf("makes edit %d of kind %d at %d", n, kind, at)
}

// pick is one of the items for which ok holds, or nil.
func pick[T any](w *world, items []*T, ok func(*T) bool) *T {
	var fit []*T
	for _, x := range items {
		if ok(x) {
			fit = append(fit, x)
		}
	}
	if len(fit) == 0 {
		return nil
	}
	return fit[w.rng.IntN(len(fit))]
}

// arrive has a PATCH reach the server, or not. Two that are under way may arrive in either order.
func (w *world) arrive(f *flown, drop bool) {
	v := w.pages[f.page]
	var patch map[string]json.RawMessage
	if err := json.Unmarshal(f.body, &patch); err != nil {
		w.fail("a PATCH that is no object: %s", f.body)
	}
	// A PATCH for other drawings than the server has by now changes nothing.
	rev, stored := w.store.Drawings()
	f.refused = !drop && f.rev != "" && f.rev != rev
	var lists map[string]json.RawMessage
	if err := json.Unmarshal(stored, &lists); err != nil {
		w.fail("the server's drawings are no object: %s", stored)
	}
	// A page sends only what its user chose. A PATCH that was made from the server's drawings may also
	// have a list as the server has it: the page took it in while nobody knew what the server had of that
	// symbol, after a PATCH that failed, and sends the symbol again. It changes nothing.
	for k, val := range patch {
		if k != "drawings" {
			if !v.chose["k:"+k][string(val)] {
				w.fail("page %d sends %s for %s, which its user never chose", f.page, val, k)
			}
			continue
		}
		var symbols map[string]json.RawMessage
		if err := json.Unmarshal(val, &symbols); err != nil {
			w.fail("drawings that are no object: %s", val)
		}
		for sym, list := range symbols {
			same := f.rev != "" && (f.refused || drop || sameText(list, lists[sym]))
			if !w.many && !v.chose["d:"+sym][string(list)] && !same {
				w.fail("page %d sends %s for %s, which its user never chose", f.page, list, sym)
			}
		}
	}
	if f.dropped = drop; drop {
		w.note("PATCH of page %d never arrives: %s", f.page, f.body)
		return
	}
	if f.refused {
		f.arrived = true
		w.note("PATCH of page %d is refused, the drawings changed: %s", f.page, f.body)
		return
	}
	// A value that the server took and said so isn't sent again over what someone else chose after it,
	// unless the page has reason to: a PATCH with the part failed since, so that nobody knows what the
	// server will have, or the server's own answer showed an older value of the page's, which two PATCHes
	// at a time can leave there.
	who, made := fmt.Sprintf("p%d", f.page), slices.Index(w.patches, f)
	has := tallies(w.store.Raw(), nil)
	for id, value := range tallies(f.body, nil) {
		if value == "" {
			continue
		}
		first := func(at int) bool { return w.firstWith(f.page, id, at) == made }
		failed, older := slices.ContainsFunc(v.failedAt[id], first), slices.ContainsFunc(v.sawOlder[id], first)
		if v.acked[id+"="+value] && !failed && !older && has[id] != value && !by(has[id], who) {
			w.fail("page %d sends %s again, which the server had taken, over the later %s of someone else", f.page, value, has[id])
		}
	}
	if w.many && f.rev != "" {
		w.noneBack(f, lists["S:many"])
	}
	f.arrived = true
	w.note("PATCH of page %d arrives: %s", f.page, f.body)
	if err := w.store.PatchIf(v.origin, patch, f.rev); err != nil {
		w.fail("the server refuses %s: %v", f.body, err)
	}
}

// noneBack fails when a PATCH that the server takes, one made from the server's drawings as they are,
// brings back to S:many a drawing that someone else removed: one that the server doesn't have, and that the
// page's user neither added nor changed. The page has it from the server, and its list was made from a
// list without it. Only a PATCH without a revision (Leave) sends lists as they are, and may.
//
// A drawing that the page's user added or changed may come back: the page can't tell its own PATCH that
// never arrived from one that did, after which the drawing was removed elsewhere, and a change wins over a
// removal elsewhere.
func (w *world) noneBack(f *flown, stored json.RawMessage) {
	var patch struct {
		Drawings map[string][]struct{ ID string }
	}
	var has []struct{ ID string }
	json.Unmarshal(f.body, &patch)
	json.Unmarshal(stored, &has)
	list, ok := patch.Drawings["S:many"]
	if !ok {
		return
	}
	there := map[string]bool{}
	for _, d := range has {
		there[d.ID] = true
	}
	for _, d := range list {
		if !there[d.ID] && !w.pages[f.page].touched[d.ID] {
			w.fail("page %d brings back the drawing %s, which was removed elsewhere: %s", f.page, d.ID, f.body)
		}
	}
}

// firstWith is the place in w.patches of a page's first PATCH from place at on that has the tally part id:
// the one in which the page sends the part again after what it learned then.
func (w *world) firstWith(page int, id string, at int) int {
	for i := at; i < len(w.patches); i++ {
		if f := w.patches[i]; f.page == page && tallies(f.body, nil)[id] != "" {
			return i
		}
	}
	return -1
}

func (w *world) answerPatch(f *flown, lost bool) {
	var err error
	if f.dropped || lost {
		err = errors.New("no answer")
	} else if f.refused {
		err = fmt.Errorf("HTTP 409: %w", ErrDrawingsChanged)
	}
	w.note("PATCH of page %d is answered: %v", f.page, err)
	v := w.pages[f.page]
	for id, value := range tallies(f.body, nil) {
		switch {
		case value == "":
		case err != nil:
			v.failedAt[id] = append(v.failedAt[id], len(w.patches))
		case f.arrived && !f.refused:
			v.acked[id+"="+value] = true
		}
	}
	f.answered = true
	w.tr.add(0, -1)
	f.answer <- err
	w.tr.settle() // before anything else happens: what the page does next mustn't depend on who runs first
}

func (w *world) answerGet(a *asked, fails bool) {
	var err error
	if fails {
		err = errors.New("no server")
	}
	w.note("GET of page %d is answered: %s %v", a.page, a.reply, err)
	if v := w.pages[a.page]; err == nil {
		for id, value := range tallies(a.reply, a.keys) {
			if by(value, fmt.Sprintf("p%d", a.page)) && value != v.last[id] {
				v.sawOlder[id] = append(v.sawOlder[id], len(w.patches))
			}
		}
	}
	a.answered = true
	w.tr.add(0, -1)
	a.answer <- err
	w.tr.settle()
}

// deliver gives a page the oldest event of its stream. The page skips its own, as cmd/tradecraft-web does.
func (w *world) deliver(v *visitor) {
	c := v.events[0]
	v.events = v.events[1:]
	if c.Origin != v.origin {
		w.note("event for %s: %s %q", v.origin, c.Origin, c.Keys)
		v.s.Remote(c.Origin, c.Keys)
		w.tr.settle()
	}
}

// reopen opens a page's stream again. The page asks for everything, as on every open.
func (w *world) reopen(v *visitor) {
	w.note("the stream of %s opens", v.origin)
	v.up = true
	v.s.Resync()
	w.tr.settle()
}

func (w *world) pending() (patches []*flown, gets []*asked) {
	w.tr.settle()
	w.mu.Lock()
	defer w.mu.Unlock()
	// The new ones in an order that doesn't depend on which goroutine ran first.
	slices.SortStableFunc(w.patches[w.sortedPatches:], func(a, b *flown) int {
		return cmp.Or(cmp.Compare(a.page, b.page), bytes.Compare(a.body, b.body))
	})
	slices.SortStableFunc(w.gets[w.sortedGets:], func(a, b *asked) int {
		return cmp.Or(cmp.Compare(a.page, b.page), slices.Compare(a.keys, b.keys))
	})
	w.sortedPatches, w.sortedGets = len(w.patches), len(w.gets)
	return slices.Clone(w.patches), slices.Clone(w.gets)
}

// step is one thing that happens.
func (w *world) step() {
	patches, gets := w.pending()
	switch n := w.rng.IntN(100); {
	case n < 35 && w.many:
		actor := 2
		if n < 25 {
			actor = w.rng.IntN(2)
		}
		edit, what := w.editOne(actor)
		if actor == 2 {
			w.note("the desktop app %s", what)
			w.store.Update("desktop", edit)
		} else {
			w.note("page %d %s", actor, what)
			w.pages[actor].s.Update("page", edit)
		}
	case n < 25:
		i := w.rng.IntN(2)
		v := w.pages[i]
		patch, chosen := w.edit(i)
		for id, value := range chosen {
			if v.chose[id] == nil {
				v.chose[id] = map[string]bool{}
			}
			v.chose[id][value] = true
			v.last[id] = value
		}
		w.note("page %d edits: %v", i, chosen)
		v.s.Update("page", func(st *state.State) {
			if err := st.Merge(patch); err != nil {
				panic(err)
			}
		})
	case n < 35:
		patch, chosen := w.edit(2)
		w.note("the desktop app edits: %v", chosen)
		w.store.Update("desktop", func(st *state.State) {
			if err := st.Merge(patch); err != nil {
				panic(err)
			}
		})
	case n < 50:
		if f := pick(w, patches, func(f *flown) bool { return !f.arrived && !f.dropped }); f != nil {
			w.arrive(f, w.rng.IntN(100) < 15)
		}
	case n < 65:
		if f := pick(w, patches, func(f *flown) bool { return (f.arrived || f.dropped) && !f.answered }); f != nil {
			w.answerPatch(f, w.rng.IntN(100) < 10)
		}
	case n < 75:
		if a := pick(w, gets, func(a *asked) bool { return !a.answered }); a != nil {
			w.answerGet(a, w.rng.IntN(100) < 15)
		}
	case n < 85:
		if v := pick(w, w.pages, func(v *visitor) bool { return len(v.events) > 0 }); v != nil {
			w.deliver(v)
		}
	case n < 90:
		d := []time.Duration{0, 100 * ms, 400 * ms, 5 * sec, 60 * sec}[w.rng.IntN(5)]
		w.note("%v pass", d)
		w.clock.Advance(d)
	case n < 96:
		v := w.pages[w.rng.IntN(2)]
		switch w.rng.IntN(5) {
		case 0, 3, 4:
			w.note("%s leaves, and stays: %v", v.origin, v.s.Leave())
		case 1:
			w.note("%s is hidden", v.origin)
			v.s.Save()
		case 2:
			w.note("%s is back after a minute", v.origin)
			v.s.Returned(60 * sec)
		}
	case n < 98:
		// A stream ends: the server was too far ahead, or the connection is gone. What was on it is lost.
		if v := w.pages[w.rng.IntN(2)]; v.up {
			w.note("the stream of %s ends with %d events on it", v.origin, len(v.events))
			v.up, v.events = false, nil
		} else {
			w.reopen(v)
		}
	default:
		w.mu.Lock()
		w.healthDown = !w.healthDown
		w.note("the server answers questions about itself: %v", !w.healthDown)
		w.mu.Unlock()
	}
}

// calm lets everything arrive and be answered, without anything going wrong any more, until nothing is
// left to do. The pages get no last look at the server that they wouldn't take by themselves.
func (w *world) calm() {
	w.note("--- from here on nothing goes wrong")
	w.mu.Lock()
	w.healthDown = false
	w.mu.Unlock()
	for quiet, rounds := 0, 0; quiet < 3; rounds++ {
		if rounds > 500 {
			w.fail("the pages never come to rest")
		}
		busy := false
		patches, gets := w.pending()
		// Still in any order: two PATCHes of one page may be under way.
		w.rng.Shuffle(len(patches), func(i, j int) { patches[i], patches[j] = patches[j], patches[i] })
		for _, f := range patches {
			if !f.answered {
				busy = true
				if !f.arrived && !f.dropped {
					w.arrive(f, false)
				}
				w.answerPatch(f, false)
			}
		}
		for _, a := range gets {
			if !a.answered {
				busy = true
				w.answerGet(a, false)
			}
		}
		for _, v := range w.pages {
			if !v.up {
				busy = true
				w.reopen(v)
			}
			for len(v.events) > 0 {
				busy = true
				w.deliver(v)
			}
		}
		w.tr.settle()
		w.clock.mu.Lock()
		timers := len(w.clock.timers)
		w.clock.mu.Unlock()
		if timers > 0 {
			busy = true
			w.clock.Advance(60 * sec)
		}
		if busy {
			quiet = 0
		} else {
			quiet++
		}
	}
}

// withoutNulls is a state's top-level keys, without those that are null: a key that a page deleted is null
// on the server and absent in the page, which is the same to both.
func withoutNulls(t *testing.T, text string) string {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &keys); err != nil {
		t.Fatal(err)
	}
	for k, v := range keys {
		if string(v) == "null" {
			delete(keys, k)
		}
	}
	return string(state.Join(keys))
}

func (w *world) check() {
	server := withoutNulls(w.t, string(w.store.Raw()))
	var keys, symbols map[string]json.RawMessage
	json.Unmarshal([]byte(server), &keys)
	json.Unmarshal(keys["drawings"], &symbols)
	for i, v := range w.pages {
		// A shared part that has a value of this page's has the last one the page's user chose: no older
		// one came back over it, from this page or from anywhere.
		for id, value := range tallies(w.store.Raw(), nil) {
			if by(value, fmt.Sprintf("p%d", i)) && value != v.last[id] {
				w.fail("the server has %s for %s, and page %d chose %s after it", value, id, i, v.last[id])
			}
		}
		if got := withoutNulls(w.t, view(v.s)); got != server {
			if ok, err := state.SameJSON([]byte(got), []byte(server)); err != nil || !ok {
				w.fail("page %d doesn't show what the server has", i)
			}
		}
		// What only this page edits is on the server as its user left it.
		for id, want := range map[string]string{"k:own" + strconv.Itoa(i): v.last["k:own"+strconv.Itoa(i)], "d:S:" + strconv.Itoa(i): v.last["d:S:"+strconv.Itoa(i)]} {
			got := keys[id[2:]]
			if id[0] == 'd' {
				got = symbols[id[2:]]
			}
			if want == "" || want == "null" {
				want = ""
			}
			if string(got) != want {
				w.fail("the server has %q for %s, and the last edit of page %d was %q", got, id, i, want)
			}
		}
		v.s.mu.Lock()
		idle := !v.s.dirty && !v.s.failing && !v.s.saving && !v.s.fetching && v.s.underway.all == 0 && len(v.s.held)+len(v.s.want)+len(v.s.doubt) == 0 && !v.s.wantAll
		v.s.mu.Unlock()
		if !idle || !v.s.Leave() {
			w.fail("page %d isn't at rest", i)
		}
	}
	if n := len(w.pending0()); n > 0 {
		w.fail("%d requests after the end", n)
	}
	var many []struct{ ID string }
	json.Unmarshal(symbols["S:many"], &many)
	seen := map[string]bool{}
	for _, d := range many {
		if seen[d.ID] {
			w.fail("the drawing %s is on the server twice", d.ID)
		}
		seen[d.ID] = true
	}
}

// pending0 is the requests that have no answer.
func (w *world) pending0() (open []string) {
	patches, gets := w.pending()
	for _, f := range patches {
		if !f.answered {
			open = append(open, string(f.body))
		}
	}
	for _, a := range gets {
		if !a.answered {
			open = append(open, "GET")
		}
	}
	return open
}

// run is one seed's run, and what happened in it.
func run(t *testing.T, seed uint64) []string { return runWith(t, seed, false) }

func runWith(t *testing.T, seed uint64, many bool) []string {
	w := newWorld(t, seed)
	w.many = many
	for range 150 {
		w.step()
	}
	w.calm()
	w.check()
	w.store.Close()
	return w.log
}

// ciSeeds are the seeds of every run of the tests. Besides the first few they are ones that fail when a
// rule about two PATCHes at a time is taken out, which few seeds get to: 78 and 82 when the page sends
// again without asking the server, 142 when a doubt about a part that nobody has any more stays, 370 and
// 480 when two at a time aren't noticed at all. In 41231 the page sees its older value twice before its
// PATCH against it arrives, which is right.
var ciSeeds = []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 78, 82, 142, 370, 480, 41231}

// TestPagesAndTheDesktopConverge runs ciSeeds. TRADECRAFT_SEEDS=from-to runs others, by hand:
//
//	TRADECRAFT_SEEDS=1000-3000 go test ./internal/state/remote -run TestPagesAndTheDesktopConverge
func TestPagesAndTheDesktopConverge(t *testing.T) {
	for _, seed := range seedsOr(t, ciSeeds) {
		run(t, seed)
	}
}

// seedsOr is the seeds of TRADECRAFT_SEEDS=from-to, or else these.
func seedsOr(t *testing.T, seeds []uint64) []uint64 {
	r := os.Getenv("TRADECRAFT_SEEDS")
	if r == "" {
		return seeds
	}
	a, b, _ := strings.Cut(r, "-")
	from, errA := strconv.ParseUint(a, 10, 64)
	to, errB := strconv.ParseUint(b, 10, 64)
	if errA != nil || errB != nil || to < from {
		t.Fatalf("TRADECRAFT_SEEDS=%s: want from-to", r)
	}
	seeds = nil
	for seed := from; seed <= to; seed++ {
		seeds = append(seeds, seed)
	}
	return seeds
}

// A seed that fails in CI fails by hand as well.
func TestASeedRepeats(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3, 4, 5, 6} {
		first, second := run(t, seed), run(t, seed)
		for i := range first {
			if i >= len(second) || first[i] != second[i] {
				t.Fatalf("seed %d ran differently the second time, from step %d on:\n%s", seed, i, first[i])
			}
		}
		if len(first) != len(second) {
			t.Fatalf("seed %d: %d steps, then %d", seed, len(first), len(second))
		}
	}
}

// TestManyDrawingsConverge is the same world with edits of single drawings among several on one symbol, as
// the app makes them, so that a page merges the server's list with its own unsent edit, also after PATCHes
// that failed. In the end both pages show what the server has and are at rest, and no drawing is there
// twice. On the way no PATCH with a revision brings back a drawing that was removed elsewhere (noneBack).
//
// It doesn't check that every drawing someone added and nobody removed is still there. That doesn't hold
// while the server takes a symbol's list whole: a PATCH made before the page heard of a drawing from
// elsewhere takes that drawing away when it arrives, and no page can tell afterwards. What the pages do
// keep, a change from elsewhere that they have heard of before they send, has its own tests in
// store_test.go.
//
// It runs seeds 1 to 60 and 612, or those of TRADECRAFT_SEEDS=from-to. In 612 a page whose answer got lost
// takes in a drawing of the desktop app's, which the desktop then removes, so that the server has the list
// of the page's lost PATCH again: the drawing came back when that list was taken for the page's own.
func TestManyDrawingsConverge(t *testing.T) {
	seeds := []uint64{612}
	for seed := uint64(1); seed <= 60; seed++ {
		seeds = append(seeds, seed)
	}
	for _, seed := range seedsOr(t, seeds) {
		runWith(t, seed, true)
	}
}

func sameText(a, b json.RawMessage) bool {
	same, err := state.SameJSON(a, b)
	return err == nil && same && len(a) > 0 && len(b) > 0
}

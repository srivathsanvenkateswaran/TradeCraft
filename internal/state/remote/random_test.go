package remote

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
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
	dir   string // the server's data folder
	// restarts: the server is started again now and then, as the desktop app is, with the same data folder
	// (see restart). Every fourth seed.
	restarts bool
	// twice: now and then a PATCH that the server took reaches it a second time, as a browser sends a
	// request again when its connection was reset, and the page gets the second copy's answer: refused,
	// the number came before. Every third seed from twiceFrom on, so that the seeds named in this file
	// stay the runs they were.
	twice bool
	pages []*visitor
	log   []string // what happened, for a seed that fails

	// many is for TestManyDrawingsConverge: every edit adds, removes or changes one drawing of the symbol
	// S:many, each with an id of its own, so that the pages merge lists of several drawings.
	many bool
	// layouts is for TestLayoutsConverge: the state has layouts, which everyone edits, opens and deletes,
	// and a browser tab of today's version saves its charts into the layout it loaded (see editLayouts and
	// browser). loaded is that layout's id, and browserEdits counts the tab's saves.
	layouts      bool
	loaded       string
	browserEdits int
	// drawn has every drawing that someone put into a layout, by its id, which begins with the layout's:
	// "LS/p0-17". erased has those that someone removed since, alone or with everything else that their
	// copy of the layout had, and deleted the layouts that someone deleted (see draws and drawnAreKept).
	drawn   map[string]string
	erased  map[string]bool
	deleted map[string]bool
	// fields is for TestChartFieldsConverge, on a state with layouts: everyone also gives the settings a
	// member of its own, gives the first chart of LK fields of its own, and saves or discards the draft of a
	// layout (see fieldsStep). ownSetting and ownField have what the desktop app left there, as the pages'
	// visitors have it in last, and drafted the layouts of which someone saved or discarded a draft.
	fields     bool
	ownSetting string
	ownField   map[string]string
	drafted    map[string]bool
	// oldTab has the layouts into which the browser tab saved its charts whole, as a tab from before this
	// version does: of such a chart the server keeps what the browser never edits, and no more.
	oldTab map[string]bool
	// erasedOne has the drawings that someone erased one by one, as opposed to those that went with a
	// layout which someone replaced whole: of those a chart, with its drawings, stays when someone else
	// changed that chart meanwhile.
	erasedOne map[string]bool
	// replaced has the layouts that someone gave a whole new value or deleted. A chart that goes that way
	// stays, with all its drawings, when someone else changed the chart meanwhile.
	replaced map[string]bool
	// late: the state starts without layouts, with its charts in the top-level keys, and gets its first
	// layouts from whoever edits one first.
	late bool
	// lists is for TestListsAndLookConverge, on top of fields: everyone gives the chart look, one member of
	// the settings with many settings in it, a key of its own, adds symbols of its own to the watchlist Main
	// and takes them out again, and keeps a list of its own (see listsStep). look, inMain, outOfMain and
	// ownList have what each writer left there.
	lists bool
	// said has what each page's OnError was told, and mustSay whether the server dropped an edit of the
	// page's user, of a layout that was deleted: the page must then have said so.
	said      [2][]error
	mustSay   [2]bool
	look      [3]string
	inMain    [3][]string
	outOfMain map[string]bool
	ownList   [3][]string

	mu         sync.Mutex
	opening    bool // a page is loading: its GET is answered at once
	healthDown bool
	patches    []*flown
	gets       []*asked
	// sortedPatches and sortedGets are how many of them pending has put in an order of its own.
	sortedPatches, sortedGets int
	open                      [2][]*flown // each page's PATCHes without an answer
}

// visitor is one page, its event stream and what its user did.
type visitor struct {
	s      *Store
	origin string
	up     bool           // the stream is open
	events []state.Change // sent on the stream, not yet at the page
	// chose has every value that the user gave a part, as JSON text, "null" for a deletion. last is the
	// latest one. The parts are "k:<key>", "d:<symbol>" and "l:<layout id>". With layouts they also have what
	// the page's store made of an edit (see pageUpdate).
	chose map[string]map[string]bool
	last  map[string]string
	// For the tally parts, whose values are never chosen twice. acked has "<part>=<value>" for the values
	// that a PATCH brought to the server and that were answered with ok.
	acked map[string]bool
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
	refused                    bool     // it arrived when the drawings had another revision
	stale                      bool     // it arrived with top-level charts when the server kept its charts in layouts
	with                       []*flown // the page's PATCHes that had no answer yet when this one was made
	n                          uint64   // the page's number for it
	taken                      Taken    // the server's answer
	late                       bool     // it arrived after a later one of the page's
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
	return Health{DataDirID: "d1", DataDir: "/d", DrawingsBySymbol: true, DrawingsRev: true, LayoutsByID: true, StateChanges: true, PatchNumbers: true}, nil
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

func (l link) Patch(_ context.Context, body []byte, _ bool, rev string, n uint64) (Taken, error) {
	f := &flown{page: l.page, body: slices.Clone(body), rev: rev, n: n, answer: make(chan error, 1)}
	l.w.mu.Lock()
	f.with = slices.Clone(l.w.open[l.page])
	l.w.open[l.page] = append(l.w.open[l.page], f)
	l.w.patches = append(l.w.patches, f)
	l.w.mu.Unlock()
	l.w.tr.add(0, 1)
	err := <-f.answer
	return f.taken, err
}

const randomStart = `{"layout":"a","shared":"a","tally":"start","drawings":{"S:shared":[],"S:tally":[{"id":"t","text":"start"}]}}`

// layoutsStart is where TestLayoutsConverge starts: the layout LS, which everyone edits and which is open,
// the tally layout LT, one layout for each page and for the desktop app, and LK, which everyone opens, draws
// in and edits the charts of, and nobody replaces or deletes. The mirror is LS's.
const layoutsStart = `{"layout":"1","panes":[{"symbol":"S1"}],"shared":"a","tally":"start","drawings":{"S:shared":[],"S:tally":[{"id":"t","text":"start"}]},` +
	`"settings":{"syncCrosshair":true,"syncSymbol":false%s},"layoutId":"LS","layouts":{"LS":{"name":"a","layout":"s","panes":[{"symbol":"S1"}]},` +
	`"LT":{"name":"start"},"L0":{"name":"a"},"L1":{"name":"a"},"LD":{"name":"a"},"LK":{"name":"keep","layout":"s","panes":[{"symbol":"K1"}]}}}`

// lateStart is where every third seed of TestLayoutsConverge starts: the same charts in a state from before
// layouts. The pages load it so, and the first layout that anyone makes turns its charts into one.
const lateStart = `{"layout":"1","panes":[{"symbol":"S1"}],"active":0,"shared":"a","tally":"start","drawings":{"S:shared":[],"S:tally":[{"id":"t","text":"start"}]},` +
	`"settings":{"syncCrosshair":true,"syncSymbol":false%s}}`

// layoutValues are what an edit gives a layout: few, so that an edit often goes back to an earlier value
// or to what someone else chose. They are written as the state writes them.
var layoutValues = []string{
	`{"name":"a"}`,
	`{"name":"b","layout":"2h","panes":[{"symbol":"X"},{"symbol":"Y"}],"active":1,"sync":{"symbol":true,"crosshair":false}}`,
	`{"name":"c","layout":"3s","panes":[{"symbol":"Z"}],"draft":{"layout":"s","panes":[{"symbol":"W"}]}}`,
	"null",
}

// The tally parts, a key and a symbol that everyone edits, get a new value with every edit, which names
// who chose it: "p0-17", or [{"id":"t","text":"p0-17"}]. With them the test sees whose value the server has.
//
// A symbol's list here is one drawing, always with the same id, or none. This test is about parts, which
// are sent and taken whole, and an edit of that one drawing is the whole part: a page that merges the
// server's list with its unsent edit by id (state.MergeDrawings) comes out with its own list.
//
// With layouts there is a tally layout as well, LT, whose name is the value: its one field is all of it, so
// that an edit of it is the whole part here too.
var tallyParts = []string{"k:tally", "d:S:tally", "l:LT"}

func tallyValue(id, who string, n int) string {
	switch id[0] {
	case 'd':
		return fmt.Sprintf(`[{"id":"t","text":"%s-%d"}]`, who, n)
	case 'l':
		return fmt.Sprintf(`{"name":"%s-%d"}`, who, n)
	}
	return fmt.Sprintf(`"%s-%d"`, who, n)
}

// by is whether a tally value was chosen by who.
func by(value, who string) bool { return strings.Contains(value, `"`+who+`-`) }

// tallies is the tally parts' values in a state's JSON, and those of them that the keys cover.
func tallies(text []byte, keys []string) map[string]string {
	var top, symbols, byID map[string]json.RawMessage
	json.Unmarshal(text, &top)
	json.Unmarshal(top["drawings"], &symbols)
	json.Unmarshal(top["layouts"], &byID)
	out := map[string]string{}
	if keys == nil || slices.Contains(keys, "tally") {
		out["k:tally"] = string(top["tally"])
	}
	if keys == nil || slices.Contains(keys, "drawings") {
		out["d:S:tally"] = string(symbols["S:tally"])
	}
	// An answer with some of the layouts says nothing about the others: the tally layout has a value in it
	// or isn't in it.
	if lt, ok := byID["LT"]; ok && string(lt) != "null" {
		out["l:LT"] = string(lt)
	}
	return out
}

// twiceFrom is the first seed in whose runs a PATCH can come twice (world.twice).
const twiceFrom = 900000

func newWorld(t *testing.T, seed uint64, mode string) *world {
	dir := t.TempDir()
	start := randomStart
	if mode == "" && seed%5 == 2 {
		start = "{}" // a new data folder
	}
	if mode == "layouts" || mode == "fields" || mode == "lists" {
		// Every other seed with autosave off, so that the browser tab's charts go into a draft.
		start = fmt.Sprintf(layoutsStart, []string{"", `,"autosave":false`}[seed%2])
		if seed%3 == 0 {
			start = fmt.Sprintf(lateStart, []string{"", `,"autosave":false`}[seed%2])
		}
	}
	if mode == "lists" {
		start = strings.Replace(start, `"shared":"a"`, `"shared":"a","watchlists":{"Main":["AAA","###SECTION","BBB"]}`, 1)
	}
	if err := os.WriteFile(filepath.Join(dir, state.File), []byte(start), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, seed: seed, rng: rand.New(rand.NewPCG(seed, 1)), tr: newTrack(), clock: newClock(), store: store, dir: dir, opening: true}
	t.Cleanup(func() { w.store.Close() })
	w.restarts = seed%4 == 3
	w.twice = seed >= twiceFrom && seed%3 == 1
	w.lists = mode == "lists"
	w.fields = mode == "fields" || w.lists
	w.outOfMain = map[string]bool{}
	w.many, w.layouts, w.loaded = mode == "many", mode == "layouts" || w.fields, "LS"
	w.ownField, w.drafted, w.oldTab = map[string]string{}, map[string]bool{}, map[string]bool{}
	w.erasedOne, w.replaced = map[string]bool{}, map[string]bool{}
	w.drawn, w.erased, w.deleted = map[string]string{}, map[string]bool{}, map[string]bool{}
	w.late = w.layouts && seed%3 == 0
	w.clock.tr = w.tr
	// The time that a store gives a layout it writes is the number of the edit, so that a seed repeats.
	now := state.NowMS
	state.NowMS = func() float64 { return float64(1000 + w.edits) }
	t.Cleanup(func() { state.NowMS = now })
	for i := range 2 {
		v := &visitor{origin: fmt.Sprintf("http:p%d", i), up: true, chose: map[string]map[string]bool{}, last: map[string]string{},
			acked: map[string]bool{}, touched: map[string]bool{}}
		v.s = Open(context.Background(), Options{Transport: link{w, i}, After: w.clock.After, OnError: func(err error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.said[i] = append(w.said[i], err)
		}})
		if err := v.s.LoadErr(); err != nil {
			t.Fatal(err)
		}
		v.s.track = w.tr
		w.pages = append(w.pages, v)
	}
	w.opening = false
	w.listen()
	return w
}

// listen is the server's event stream: every change goes to the pages whose stream is open.
func (w *world) listen() {
	w.store.Subscribe(func(c state.Change) {
		for _, v := range w.pages {
			if v.up {
				v.events = append(v.events, c)
			}
		}
	})
}

// restart ends the server and starts it again on the same data folder, as when the desktop app is closed
// and opened. The streams end. A PATCH that is on its way arrives at the new server, which has the numbers
// that the old one took from the file beside the state.
func (w *world) restart() {
	w.note("the server is started again")
	if err := w.store.Close(); err != nil {
		w.t.Fatal(err)
	}
	store, err := state.Open(w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	w.store = store
	w.listen()
	for _, v := range w.pages {
		v.up, v.events = false, nil
	}
}

// stamp is the time that the server gives a layout it writes for the browser tab, which no run has twice.
var stamp = regexp.MustCompile(`"(updated|opened)":\d+`)

func (w *world) note(format string, args ...any) {
	w.log = append(w.log, stamp.ReplaceAllString(fmt.Sprintf(format, args...), `"$1":0`))
}

func (w *world) fail(format string, args ...any) {
	w.t.Helper()
	steps := 60 // TRADECRAFT_STEPS=n prints the last n instead
	if n, err := strconv.Atoi(os.Getenv("TRADECRAFT_STEPS")); err == nil {
		steps = n
	}
	w.t.Fatalf("seed %d: %s\nthe server has %s\npage 0 has %s\npage 1 has %s\nthe last steps:\n%s", w.seed, fmt.Sprintf(format, args...),
		w.store.Raw(), view(w.pages[0].s), view(w.pages[1].s), strings.Join(w.log[max(0, len(w.log)-steps):], "\n"))
}

// edit is a change of one or two parts by actor: 0 and 1 are the pages, 2 is the desktop app. Each has
// a key and a symbol of its own and shares two keys and a symbol with the others. The values are few, so
// that an edit often goes back to an earlier value or to what someone else chose.
func (w *world) edit(actor int) (patch map[string]json.RawMessage, chosen map[string]string) {
	if w.layouts {
		return w.editLayouts(actor)
	}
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

// editLayouts is edit for a state with layouts. Besides a key and a symbol's drawings, as there, an actor
// edits or deletes the shared layout LS or its own one (L0, L1, LD), gives the tally layout LT a new value,
// which the desktop app also deletes, and opens a layout: the shared one, its own, or one that isn't there.
// Here nobody writes the mirror; the store derives it, and with it the two sync switches in the settings.
// chartEdit has the edits of the top-level charts.
func (w *world) editLayouts(actor int) (patch map[string]json.RawMessage, chosen map[string]string) {
	name := []string{"0", "1", "D"}[actor]
	who := []string{"p0", "p1", "D"}[actor]
	patch, chosen = map[string]json.RawMessage{}, map[string]string{}
	drawings, layouts := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	for range 1 + w.rng.IntN(2) {
		w.edits++
		switch kind := w.rng.IntN(10); {
		case kind == 0:
			chosen["k:tally"] = tallyValue("k:tally", who, w.edits)
			patch["tally"] = json.RawMessage(chosen["k:tally"])
		case kind == 1:
			chosen["d:S:tally"] = tallyValue("d:S:tally", who, w.edits)
			drawings["S:tally"] = json.RawMessage(chosen["d:S:tally"])
		case kind < 4:
			chosen["l:LT"] = tallyValue("l:LT", who, w.edits)
			if actor == 2 && w.rng.IntN(4) == 0 {
				chosen["l:LT"] = "null" // deleted, and no page may bring it back as it was
			}
			layouts["LT"] = json.RawMessage(chosen["l:LT"])
		case kind < 8:
			id := []string{"LS", "L" + name}[w.rng.IntN(2)]
			value := layoutValues[w.rng.IntN(len(layoutValues))]
			chosen["l:"+id] = value
			layouts[id] = json.RawMessage(value)
		case kind == 8:
			value := []string{`"LS"`, `"L` + name + `"`, `"gone"`, `"LK"`}[w.rng.IntN(4)]
			chosen["k:layoutId"] = value
			patch["layoutId"] = json.RawMessage(value)
		default:
			key := []string{"shared", "own" + name}[w.rng.IntN(2)]
			value := []string{`"a"`, `"b"`, "null"}[w.rng.IntN(3)]
			chosen["k:"+key] = value
			if value == "null" {
				patch[key] = nil // the key is removed
			} else {
				patch[key] = json.RawMessage(value)
			}
		}
	}
	if len(drawings) > 0 {
		patch["drawings"] = state.Join(drawings)
	}
	// Nobody deletes the last layout that it has: the shell puts an Unnamed one in its place
	// (layouts.Delete), so an app that has had layouts never shows charts that are in none.
	var has []string
	view := func(st *state.State) { has = st.Layouts.Keys() }
	if actor < 2 {
		w.pages[actor].s.View(view)
	} else {
		w.store.View(view)
	}
	left := len(has)
	for id, v := range layouts {
		switch there := slices.Contains(has, id); {
		case string(v) == "null" && there:
			left--
		case string(v) != "null" && !there:
			left++
		}
	}
	if len(has) > 0 && left == 0 {
		for id, v := range layouts {
			if string(v) == "null" {
				delete(layouts, id)
				delete(chosen, "l:"+id)
			}
		}
	}
	if len(layouts) > 0 {
		patch["layouts"] = state.Join(layouts)
	}
	return patch, chosen
}

// chartEdit is an edit as the shell makes it today, in the desktop app and in a page: of the top-level
// charts, the two sync switches in the settings, or the theme, which is a setting of no layout. On a state
// with layouts the actor's store puts the charts and the switches into the layout that is open there.
//
// The charts are edited only while that layout is nobody else's own or the tally's, so that the test still
// knows who wrote those. changed is that layout's id, or "" when the edit is of no layout. stuck reports
// whether a state shows the edit, as the actor's must right after it: the mirror derived from the layouts
// has it only if the store put it into the open layout first.
func (w *world) chartEdit(actor int) (fn func(*state.State), what, changed string, stuck func(*state.State) bool) {
	who := []string{"p0", "p1", "D"}[actor]
	var open string
	var had bool
	var symbol bool
	look := func(st *state.State) {
		open, had = st.OpenLayoutID()
		symbol = st.Settings != nil && st.Settings.SyncSymbol != nil && *st.Settings.SyncSymbol
	}
	if actor == 2 {
		w.store.View(look)
	} else {
		w.pages[actor].s.View(look)
	}
	others := []string{"L0", "L1", "LD", "LT"}
	others = slices.DeleteFunc(others, func(id string) bool { return id == "L"+[]string{"0", "1", "D"}[actor] })
	w.edits++
	n := w.edits
	kind := w.rng.IntN(5)
	if slices.Contains(others, open) || kind == 3 && !had {
		kind = 0
	}
	switch kind {
	case 1:
		return func(st *state.State) {
				if len(st.Panes) == 0 {
					st.Panes = []state.Pane{{}}
				}
				st.Panes[0].Symbol = ptr(fmt.Sprintf("%s-%d", who, n))
			}, fmt.Sprintf("shows %s-%d in the first chart", who, n), open, func(st *state.State) bool {
				return len(st.Panes) > 0 && st.Panes[0].Symbol != nil && *st.Panes[0].Symbol == fmt.Sprintf("%s-%d", who, n)
			}
	case 2:
		grid := []string{"1", "2v", "4"}[w.rng.IntN(3)]
		return func(st *state.State) { st.Layout = &grid }, "takes the grid " + grid, open, func(st *state.State) bool {
			return st.Layout != nil && *st.Layout == grid
		}
	case 3:
		return func(st *state.State) { st.Settings.SyncSymbol = ptr(!symbol) }, fmt.Sprintf("sets symbol sync to %v", !symbol), open, func(st *state.State) bool {
			return st.Settings != nil && st.Settings.SyncSymbol != nil && *st.Settings.SyncSymbol == !symbol
		}
	case 4:
		active := w.rng.IntN(2)
		return func(st *state.State) { st.Active = &active }, fmt.Sprintf("makes chart %d the active one", active), open, func(st *state.State) bool {
			return st.Active != nil && *st.Active == active
		}
	}
	theme := []string{"dark", "light"}[w.rng.IntN(2)]
	return func(st *state.State) {
			if st.Settings == nil {
				st.Settings = &state.Settings{}
			}
			st.Settings.Theme = &theme
		}, "takes the theme " + theme, "", func(st *state.State) bool {
			return st.Settings != nil && st.Settings.Theme != nil && *st.Settings.Theme == theme
		}
}

// chartsKept fails when a change gave a state its first layouts and the charts that its top-level keys had
// are in none of them. before and after are the state's JSON. A writer that names one of its own layouts
// as the open one, as the app's migration does, has said where the charts are, and nothing is checked.
func (w *world) chartsKept(what, before, after string, own ...string) {
	var was, now struct {
		Panes    json.RawMessage
		LayoutID string
		Layouts  map[string]json.RawMessage
	}
	json.Unmarshal([]byte(before), &was)
	json.Unmarshal([]byte(after), &now)
	if len(was.Layouts) > 0 || len(now.Layouts) == 0 || len(was.Panes) == 0 || slices.Contains(own, now.LayoutID) {
		return
	}
	for _, l := range now.Layouts {
		if strings.Contains(string(l), `"panes":`+string(was.Panes)) {
			return
		}
	}
	w.fail("%s made the first layouts, and the charts %s are in none of them", what, was.Panes)
}

// unsynced is a "settings" value without the two sync switches, which a store derives from the open layout.
func unsynced(settings json.RawMessage) string {
	var keys map[string]json.RawMessage
	if json.Unmarshal(settings, &keys) != nil {
		return string(settings)
	}
	delete(keys, "syncSymbol")
	delete(keys, "syncCrosshair")
	return string(state.Join(keys))
}

// pageUpdate is an Update of a page by its user. With layouts, what the page's store makes of the edit is
// the user's choice too, and what the page may send: a layout that the edit changed, made or removed (the
// open one, when the user edited the top-level charts, and the one made of those charts when the user made
// the state's first layout), the id of the open layout, the settings when more than the sync switches
// changed in them, and the top-level charts while the page has no layouts.
func (w *world) pageUpdate(i int, fn func(*state.State)) {
	v := w.pages[i]
	if !w.layouts {
		v.s.Update("page", fn)
		return
	}
	shot := func() (p parts) {
		v.s.View(func(st *state.State) { p, _ = partsOf(st) })
		return p
	}
	choose := func(id, value string) {
		if v.chose[id] == nil {
			v.chose[id] = map[string]bool{}
		}
		v.chose[id][value] = true
		v.last[id] = value
	}
	before, text := shot(), view(v.s)
	v.s.Update("page", fn)
	after := shot()
	var made []string
	for id := range after.layouts {
		if _, ok := before.layouts[id]; !ok {
			made = append(made, id)
		}
	}
	// The layout that the store made of the charts is the last one, and isn't the user's to name.
	slices.Sort(made)
	w.chartsKept(fmt.Sprintf("page %d", i), text, view(v.s), slices.DeleteFunc(made, func(id string) bool { return !strings.HasPrefix(id, "L") })...)
	for id, l := range after.layouts {
		if was, ok := before.layouts[id]; !ok || !bytes.Equal(was, l) {
			choose("l:"+id, string(l))
		}
	}
	for id := range before.layouts {
		if _, ok := after.layouts[id]; !ok {
			choose("l:"+id, "null")
		}
	}
	for _, k := range append([]string{"layoutId", "settings", "watchlists"}, state.MirrorKeys()...) {
		now, ok := after.keys[k]
		switch was := before.keys[k]; {
		case !ok || bytes.Equal(now, was):
		case k == "watchlists":
			choose("k:"+k, string(now))
		case k == "settings":
			var had, has map[string]json.RawMessage
			json.Unmarshal(was, &had)
			json.Unmarshal(now, &has)
			for m, to := range has {
				if !sameText(to, had[m]) {
					choose("m:"+m, string(to))
					var in, was map[string]json.RawMessage
					json.Unmarshal(had[m], &was)
					if json.Unmarshal(to, &in) == nil {
						for key, val := range in {
							if !sameText(val, was[key]) {
								choose("mk:"+m+"."+key, string(val))
							}
						}
						for key := range was {
							if _, ok := in[key]; !ok {
								choose("mk:"+m+"."+key, "null")
							}
						}
					}
				}
			}
			for m := range had {
				if _, ok := has[m]; !ok {
					choose("m:"+m, "null")
				}
			}
		case k == "layoutId" || len(after.layouts) == 0:
			choose("k:"+k, string(now))
		}
	}
}

// layoutsOf is the server's layouts by id, as their JSON.
func (w *world) layoutsOf() map[string]string {
	var byID map[string]json.RawMessage
	json.Unmarshal(w.store.Get("layouts"), &byID)
	out := map[string]string{}
	for id, l := range byID {
		out[id] = string(l)
	}
	return out
}

// othersKept fails when a change that was for these layouts alone left another layout different from what
// it was before, or made or removed one. The first layouts of a state come with one more, which the store
// makes of the top-level charts.
func (w *world) othersKept(what string, before map[string]string, changed ...string) {
	after := w.layoutsOf()
	for id := range after {
		if _, was := before[id]; !was && !slices.Contains(changed, id) && len(before) > 0 {
			w.fail("%s made the layout %s: %s", what, id, after[id])
		}
	}
	for id, was := range before {
		if now, ok := after[id]; !slices.Contains(changed, id) && (!ok || now != was) {
			w.fail("%s changed the layout %s, which it didn't have, from %s to %s", what, id, was, now)
		}
	}
}

// browser is a tab of today's browser version, which knows no layouts. It was loaded when the layout
// w.loaded was open, shows that layout's charts for as long as it stays, and saves them whole with the
// layout's id in a header, whichever layout is open by then. Now and then it is reloaded, on the layout
// that is open at that time, if that is one of the two it uses (the shared one and the desktop app's), or
// sends its charts without the header, as a tab with an older script does.
//
// Its charts must land in its own layout and in no other, and the mirror stays the open layout's. Without a
// layout to put them in, because its layout was deleted or it named none, the server refuses them and
// changes nothing.
func (w *world) browser() {
	st, _ := state.Parse(w.store.Raw())
	open, _ := st.OpenLayoutID() // the one whose charts a tab that loads now shows
	named := strings.Trim(string(w.store.Get("layoutId")), `"`)
	switch w.rng.IntN(6) {
	case 0:
		// The id that the tab will name is the state's layoutId, as it is.
		if named == "LS" || named == "LD" || named == "LK" {
			w.note("the browser tab is reloaded, on %s", named)
			w.loaded = named
		}
		return
	case 1:
		before, layouts := string(w.store.Raw()), w.layoutsOf()
		err := w.store.PatchFrom("http:browser", "", map[string]json.RawMessage{"panes": json.RawMessage(`[{"symbol":"old-tab"}]`), "shared": json.RawMessage(`"old-tab"`)})
		w.note("a browser tab with an older script saves its charts: %v", err)
		switch {
		case len(layouts) > 0 && (!errors.Is(err, state.ErrStaleLayout) || string(w.store.Raw()) != before):
			w.fail("charts without a layout's id weren't refused whole: %v", err)
		case len(layouts) == 0 && err != nil:
			w.fail("charts for a state without layouts were refused: %v", err)
		}
		return
	}
	w.browserEdits++
	symbol := fmt.Sprintf("br-%d", w.browserEdits)
	// A tab of this version sends the fields that changed. One that was loaded before that sends its charts
	// whole, as they were then, without what the desktop app and the pages have put into them since.
	old := w.rng.IntN(3) == 0
	patch := map[string]json.RawMessage{state.PanesChangedKey: json.RawMessage(`{"0":{"symbol":"` + symbol + `"}}`), "active": json.RawMessage("0")}
	if old {
		patch = map[string]json.RawMessage{"panes": json.RawMessage(`[{"symbol":"` + symbol + `"}]`), "active": json.RawMessage("0")}
		// Its settings are from before autosave was turned off.
		var set map[string]json.RawMessage
		if json.Unmarshal(w.store.Get("settings"), &set) == nil && set != nil {
			delete(set, "autosave")
			patch["settings"] = state.Join(set)
		}
	}
	if w.rng.IntN(3) == 0 {
		patch["layout"] = json.RawMessage(`"2h"`)
		if old {
			patch["panes"] = json.RawMessage(`[{"symbol":"` + symbol + `"},{"symbol":"second"}]`)
		} else {
			patch[state.PanesChangedKey] = json.RawMessage(`{"0":{"symbol":"` + symbol + `"},"1":{"symbol":"second"}}`)
		}
	}
	before, layouts, mirror := string(w.store.Raw()), w.layoutsOf(), string(w.store.Pick(state.MirrorKeys()))
	settings := unsynced(w.store.Get("settings"))
	err := w.store.PatchBy(state.Sender{Origin: "http:browser", Layout: w.loaded, OldCopy: old}, patch)
	if now := unsynced(w.store.Get("settings")); now != settings {
		w.fail("the browser tab's save changed the settings from %s to %s", settings, now)
	}
	w.note("the browser tab, loaded on %s while %s is open, saves the chart %s: %v", w.loaded, open, symbol, err)
	_, has := layouts[w.loaded]
	switch {
	case len(layouts) == 0:
		// The tab loaded a layout, and none is left: the charts that stayed aren't its.
		if !errors.Is(err, state.ErrStaleLayout) || string(w.store.Raw()) != before {
			w.fail("charts for the layout %s, on a state without layouts, weren't refused whole: %v", w.loaded, err)
		}
	case !has:
		if !errors.Is(err, state.ErrStaleLayout) || string(w.store.Raw()) != before {
			w.fail("charts for the layout %s, which is gone, weren't refused whole: %v", w.loaded, err)
		}
	case err != nil:
		w.fail("the browser tab's charts for %s were refused: %v", w.loaded, err)
	default:
		if old {
			w.oldTab[w.loaded] = true
		}
		w.othersKept("the browser tab's save for "+w.loaded, layouts, w.loaded)
		if !strings.Contains(w.layoutsOf()[w.loaded], symbol) {
			w.fail("the layout %s doesn't have the browser tab's chart %s: %s", w.loaded, symbol, w.layoutsOf()[w.loaded])
		}
		if now := string(w.store.Pick(state.MirrorKeys())); open != w.loaded && now != mirror {
			w.fail("the browser tab's save for %s changed the mirror of %s from %s to %s", w.loaded, open, mirror, now)
		}
	}
	w.mirrorIsTheOpenLayouts()
}

// mirrorIsTheOpenLayouts fails when the server's mirror isn't what its open layout derives.
func (w *world) mirrorIsTheOpenLayouts() {
	st, err := state.Parse(w.store.Raw())
	if err != nil {
		w.fail("the server's state can't be read: %v", err)
	}
	before := compact(st)
	state.DeriveMirror(st)
	if after := compact(st); after != before {
		w.fail("the server's mirror isn't its open layout's: it would be %s", after)
	}
}

// copyOf is the layout id as an actor has it, as JSON, or "" when it has none: a page's copy, or for the
// desktop app the server's.
func (w *world) copyOf(actor int, id string) (text string) {
	look := func(st *state.State) {
		if p, err := partsOf(st); err == nil {
			text = string(p.layouts[id])
		}
	}
	if actor == 2 {
		w.store.View(look)
	} else {
		w.pages[actor].s.View(look)
	}
	return text
}

// replaces notes what an edit that gives layouts a whole new value, or deletes them, removes: every drawing
// that the actor's copy of such a layout has. One that was drawn there elsewhere and that the actor hasn't
// heard of isn't the actor's to remove, and must stay.
func (w *world) replaces(actor int, chosen map[string]string) {
	for part, value := range chosen {
		id, ok := strings.CutPrefix(part, "l:")
		if !ok {
			continue
		}
		if value == "null" {
			w.deleted[id] = true
		}
		w.replaced[id] = true
		has := w.copyOf(actor, id)
		for d, in := range w.drawn {
			if in == id && strings.Contains(has, `"`+d+`"`) {
				w.erased[d] = true
			}
		}
	}
}

// draws is an actor drawing in a layout that it has, or removing a drawing that it sees there: in the shared
// layout, its own, or the one that nobody replaces, and in the layout's working copy, as the app does. A new
// drawing goes into the first chart's own list or into the layout's, and has an id that says which layout it
// was made for.
func (w *world) draws(actor int) {
	who := []string{"p0", "p1", "D"}[actor]
	ids := []string{"LS", "L" + []string{"0", "1", "D"}[actor], "LK"}
	id := ids[w.rng.IntN(len(ids))]
	has := w.copyOf(actor, id)
	w.edits++
	n, inPane, remove := w.edits, w.rng.IntN(2) == 0, w.rng.IntN(4) == 0
	if has == "" {
		return
	}
	var seen []string
	for d, in := range w.drawn {
		if in == id && strings.Contains(has, `"`+d+`"`) {
			seen = append(seen, d)
		}
	}
	slices.Sort(seen)
	var edit func(w *state.Layout)
	var what string
	if remove && len(seen) > 0 {
		gone := seen[w.rng.IntN(len(seen))]
		w.erased[gone], w.erasedOne[gone] = true, true
		what = "removes the drawing " + gone
		without := func(list []state.Drawing) []state.Drawing {
			return slices.DeleteFunc(list, func(d state.Drawing) bool { return d.ID != nil && *d.ID == gone })
		}
		edit = func(l *state.Layout) {
			for i := range l.Panes {
				l.Panes[i].Drawings = without(l.Panes[i].Drawings)
			}
			if l.Drawings != nil {
				for _, sym := range l.Drawings.Keys() {
					list, _ := l.Drawings.Get(sym)
					l.Drawings.Set(sym, without(list))
				}
			}
		}
	} else {
		d := fmt.Sprintf("%s/%s-%d", id, who, n)
		w.drawn[d] = id
		what = "draws " + d
		edit = func(l *state.Layout) {
			if inPane && len(l.Panes) > 0 {
				l.Panes[0].Drawings = append(l.Panes[0].Drawings, state.Drawing{ID: &d})
				return
			}
			if l.Drawings == nil {
				l.Drawings = state.NewOrdered[[]state.Drawing]()
			}
			list, _ := l.Drawings.Get("S")
			l.Drawings.Set("S", append(list, state.Drawing{ID: &d}))
		}
	}
	fn := func(st *state.State) {
		l, ok := st.Layouts.Get(id)
		if !ok {
			return
		}
		edit(l.Working())
		if remove && l.Draft != nil {
			edit(&l) // out of the saved copy too
		}
		st.Layouts.Set(id, l)
	}
	if actor == 2 {
		w.note("the desktop app %s", what)
		layouts := w.layoutsOf()
		w.store.Update("desktop", fn)
		w.othersKept("the desktop app's drawing", layouts, id)
		w.mirrorIsTheOpenLayouts()
		return
	}
	w.note("page %d %s", actor, what)
	w.pageUpdate(actor, fn)
}

// fieldsStep is one of the edits of TestChartFieldsConverge by an actor.
//
//   - A member of the settings that is the actor's own gets a new value or is removed. Nobody else writes
//     it, so in the end it is as the actor left it: no writer's settings, sent from an older copy or put
//     over the server's, took it back.
//   - The first chart of LK, the layout that nobody replaces, gets a field that is the actor's own: an
//     entry of its own in "compareOpts" and one in "heights", which all three write, and a field that the
//     actor alone writes (the interval, the scale or the sync tag). Each is in the end as its writer left it.
//   - The draft of the shared layout or of the actor's own is saved or discarded, as the app does it.
func (w *world) fieldsStep(actor int) {
	who, name := []string{"p0", "p1", "D"}[actor], []string{"0", "1", "D"}[actor]
	w.edits++
	n := w.edits
	value := fmt.Sprintf("%s-%d", who, n)
	var fn func(*state.State)
	var what string
	switch kind := w.rng.IntN(6); {
	case kind < 2:
		gone := w.rng.IntN(4) == 0
		what = fmt.Sprintf("sets its own setting to %s", value)
		if gone {
			what = "removes its own setting"
		}
		fn = func(st *state.State) {
			if st.Settings == nil {
				st.Settings = &state.Settings{}
			}
			st.Settings.Extra = maps.Clone(st.Settings.Extra)
			if st.Settings.Extra == nil {
				st.Settings.Extra = map[string]json.RawMessage{}
			}
			if gone {
				delete(st.Settings.Extra, "mine"+name)
			} else {
				st.Settings.Extra["mine"+name] = json.RawMessage(`"` + value + `"`)
			}
		}
		if actor == 2 {
			if w.ownSetting = `"` + value + `"`; gone {
				w.ownSetting = "null"
			}
		}
	case kind < 5:
		which := w.rng.IntN(3)
		what = fmt.Sprintf("gives LK's first chart its %s %s", []string{"compare options", "pane height", "own field"}[which], value)
		done := false
		fn = func(st *state.State) {
			l, ok := st.Layouts.Get("LK")
			if !ok || len(l.Working().Panes) == 0 {
				return
			}
			done = true
			c := l.Working()
			c.Panes = slices.Clone(c.Panes)
			p := &c.Panes[0]
			switch which {
			case 0:
				opts := state.NewOrdered[state.CompareOpt]()
				if p.CompareOpts != nil {
					for _, k := range p.CompareOpts.Keys() {
						o, _ := p.CompareOpts.Get(k)
						opts.Set(k, o)
					}
				}
				opts.Set("C"+name, state.CompareOpt{Color: &value})
				p.CompareOpts = opts
			case 1:
				by := state.NewOrdered[float64]()
				if p.Heights != nil && p.Heights.ByOwner != nil {
					for _, k := range p.Heights.ByOwner.Keys() {
						h, _ := p.Heights.ByOwner.Get(k)
						by.Set(k, h)
					}
				}
				by.Set("h"+name, float64(n))
				p.Heights = &state.PaneHeights{ByOwner: by}
			default:
				switch actor {
				case 0:
					p.TF = &value
				case 1:
					p.Scale = &value
				default:
					p.SyncGroup = &value
				}
			}
			st.Layouts.Set("LK", l)
		}
		defer func() {
			if done {
				w.ownField[fmt.Sprintf("%d:%d", actor, which)] = value
			}
		}()
	default:
		id := []string{"LS", "L" + name}[w.rng.IntN(2)]
		save := w.rng.IntN(2) == 0
		what = fmt.Sprintf("discards the draft of %s", id)
		if save {
			what = fmt.Sprintf("saves the draft of %s", id)
		}
		fn = func(st *state.State) {
			l, ok := st.Layouts.Get(id)
			if !ok || l.Draft == nil {
				return
			}
			w.drafted[id] = true
			if save {
				l.SaveDraft()
			} else {
				l.Draft = nil
			}
			st.Layouts.Set(id, l)
		}
	}
	if actor == 2 {
		w.note("the desktop app %s", what)
		layouts := w.layoutsOf()
		w.store.Update("desktop", fn)
		w.othersKept("the desktop app's edit", layouts, "LK", "LS", "LD")
		w.mirrorIsTheOpenLayouts()
		return
	}
	w.note("page %d %s", actor, what)
	w.pageUpdate(actor, fn)
}

// fieldsAreKept is the end of a run of TestChartFieldsConverge: every writer's own member of the settings
// and its own fields of LK's first chart are on the server as that writer left them.
func (w *world) fieldsAreKept() {
	st, err := state.Parse(w.store.Raw())
	if err != nil {
		w.fail("the server's state can't be read: %v", err)
	}
	for actor, name := range []string{"0", "1", "D"} {
		want := w.ownSetting
		if actor < 2 {
			want = w.pages[actor].last["m:mine"+name]
		}
		got := "null"
		if st.Settings != nil && st.Settings.Extra["mine"+name] != nil {
			got = string(st.Settings.Extra["mine"+name])
		}
		if want == "" {
			want = "null"
		}
		if got != want {
			w.fail("the setting of %s alone is %s on the server, and it was left as %s", name, got, want)
		}
		l, ok := st.Layouts.Get("LK")
		if !ok || len(l.Working().Panes) == 0 {
			if len(w.ownField) > 0 {
				w.fail("LK, which nobody replaces, has no chart")
			}
			continue // a state that began without layouts
		}
		p := l.Working().Panes[0]
		for which, want := range w.ownField {
			field, mine := strings.CutPrefix(which, strconv.Itoa(actor)+":")
			if !mine {
				continue
			}
			got := ""
			switch field {
			case "0":
				if p.CompareOpts != nil {
					if o, ok := p.CompareOpts.Get("C" + name); ok && o.Color != nil {
						got = *o.Color
					}
				}
			case "1":
				if p.Heights != nil && p.Heights.ByOwner != nil {
					if h, ok := p.Heights.ByOwner.Get("h" + name); ok {
						got = fmt.Sprintf("%s-%d", []string{"p0", "p1", "D"}[actor], int(h))
					}
				}
			default:
				if actor < 2 && w.oldTab["LK"] {
					continue // the interval and the scale of a chart that an old tab sent whole are that tab's
				}
				if v := []*string{p.TF, p.Scale, p.SyncGroup}[actor]; v != nil {
					got = *v
				}
			}
			if got != want {
				w.fail("field %s of LK's first chart, which only %s writes, is %q, and was left as %q: %s", field, name, got, want, w.layoutsOf()["LK"])
			}
		}
	}
}

// drawnAreKept is the end of a run for the drawings in the layouts. Whatever came between the writers, a
// drawing that one of them made and that nobody removed is still in its layout, unless that layout was
// deleted, and no drawing is in another of the layouts that the writers name.
func (w *world) drawnAreKept() {
	layouts := w.layoutsOf()
	for _, d := range slices.Sorted(maps.Keys(w.drawn)) {
		in := w.drawn[d]
		for id, text := range layouts {
			// But for the layout that a store makes of the charts which the last layout left in the
			// top-level keys when it was deleted: those charts were that layout's, with their drawings.
			if id != in && strings.HasPrefix(id, "L") && strings.Contains(text, `"`+d+`"`) {
				w.fail("the drawing %s is in the layout %s: %s", d, id, text)
			}
		}
		// A layout of which a draft was saved or discarded while others drew in it is left out: a drawing
		// that was only in the draft goes with it, and one that was erased from a draft which another
		// window saved meanwhile is in the saved copy.
		if w.drafted[in] {
			continue
		}
		if w.erased[d] {
			// What someone erased by itself stays erased, whatever was on its way with it, in a layout that
			// nobody replaced whole: there a chart that one writer removes and another changes meanwhile
			// stays as the second has it, with the drawings of that writer's copy. And but for a drawing
			// in a PATCH that arrived and whose page never learnt so: the page sends it again.
			if text, ok := layouts[in]; ok && w.erasedOne[d] && !w.replaced[in] && strings.Contains(text, `"`+d+`"`) {
				w.fail("the drawing %s is back, and it was erased: %s has %s", d, in, text)
			}
			continue
		}
		if w.deleted[in] {
			continue
		}
		if text, ok := layouts[in]; !ok {
			w.fail("the layout %s is gone, with the drawing %s, and nobody deleted it", in, d)
		} else if !strings.Contains(text, `"`+d+`"`) {
			w.fail("the drawing %s is lost, and nobody removed it: %s has %s", d, in, text)
		}
	}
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
	//
	// Of the layouts it removes only those its user removed. One that it sends is the server's with what
	// its user did to it, which drawnAreKept looks at. It never sends the mirror: the top-level charts go only from a page that had no
	// layouts when its user edited them, and never with layouts. And it sends the settings only as its user
	// left them, whatever the two sync switches in them are, which follow the open layout.
	var sentLayouts []string
	charts := false
	var checkBody func(patch map[string]json.RawMessage)
	checkBody = func(patch map[string]json.RawMessage) {
		_, withLayouts := patch["layouts"]
		for k, val := range patch {
			if k == "after" {
				// One body for each of the page's earlier PATCHes that the server may have taken.
				var cases map[string]map[string]json.RawMessage
				if err := json.Unmarshal(val, &cases); err != nil || len(cases) == 0 {
					w.fail("bodies for the earlier PATCHes that are no object: %s", val)
				}
				for _, c := range cases {
					checkBody(c)
				}
				continue
			}
			if k == state.ListsChangedKey {
				continue // listsAreKept looks at what became of the lists
			}
			if k == state.SettingsKeysChangedKey {
				var members map[string]map[string]json.RawMessage
				if err := json.Unmarshal(val, &members); err != nil {
					w.fail("changed keys of settings that are no objects: %s", val)
				}
				for m, keys := range members {
					for key, to := range keys {
						if !v.chose["mk:"+m+"."+key][string(to)] {
							w.fail("page %d sends %s for %s of the setting %s, which its user never chose: %s", f.page, to, key, m, f.body)
						}
					}
				}
				continue
			}
			if w.layouts && slices.Contains(state.MirrorKeys(), k) {
				if charts = true; withLayouts || !v.chose["k:"+k][string(val)] {
					w.fail("page %d sends the mirror key %s: %s", f.page, k, f.body)
				}
				continue
			}
			if w.layouts && k == "settings" {
				w.fail("page %d sends its settings whole, with what it never changed: %s", f.page, val)
			}
			if k == state.SettingsChangedKey {
				// Of the settings a page sends the members that its user changed, as the user left them.
				var members map[string]json.RawMessage
				if err := json.Unmarshal(val, &members); err != nil {
					w.fail("changed settings that are no object: %s", val)
				}
				for m, to := range members {
					if !v.chose["m:"+m][string(to)] {
						w.fail("page %d sends %s for the setting %s, which its user never chose: %s", f.page, to, m, f.body)
					}
				}
				continue
			}
			if k == "layouts" {
				var byID map[string]json.RawMessage
				if err := json.Unmarshal(val, &byID); err != nil {
					w.fail("layouts that are no object: %s", val)
				}
				for id, l := range byID {
					sentLayouts = append(sentLayouts, id)
					if string(l) == "null" && !v.chose["l:"+id]["null"] {
						w.fail("page %d removes the layout %s, which its user never removed", f.page, id)
					}
				}
				continue
			}
			if k == state.LayoutsFromKey {
				continue
			}
			if k == "layoutId" && w.late && !v.chose["k:layoutId"][string(val)] {
				// A page that showed the top-level charts when the state got its first layouts elsewhere opens
				// the layout that was made of them (keepCharts), which its user didn't choose by name. It does
				// that only with an edit of those charts that it hadn't sent, which goes into that layout in
				// the same PATCH: a page without one writes nothing.
				if !withLayouts {
					w.fail("page %d opens %s, which its user didn't choose, without an edit: %s", f.page, val, f.body)
				}
				continue
			}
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
	}
	checkBody(patch)
	sender := state.Sender{Origin: v.origin, DrawingsRev: f.rev, Client: fmt.Sprintf("p%d", f.page), Number: f.n}
	if f.dropped = drop; drop {
		w.note("PATCH of page %d never arrives: %s", f.page, f.body)
		return
	}
	if f.refused {
		f.arrived = true
		w.note("PATCH of page %d is refused, the drawings changed: %s", f.page, f.body)
		if _, err := w.store.PatchNumbered(sender, patch); !errors.Is(err, state.ErrDrawingsChanged) && !errors.Is(err, state.ErrLate) {
			w.fail("the server doesn't refuse a PATCH for other drawings: %v", err)
		}
		return
	}
	if len(patch) == 0 {
		// The page asks which of its PATCHes the server took.
		f.arrived = true
		taken, err := w.store.PatchNumbered(sender, patch)
		f.taken, f.late = taken, errors.Is(err, state.ErrLate)
		w.note("question %d of page %d arrives: %+v %v", f.n, f.page, taken, err)
		return
	}
	// A value that the server took and said so isn't sent again over what someone else chose after it,
	// whatever failed since: the page knows what the server took.
	who := fmt.Sprintf("p%d", f.page)
	has := tallies(w.store.Raw(), nil)
	// Of the bodies that the PATCH has for what the server took before, the one that counts.
	patch = state.CaseOf(patch, w.store.TakenOf(sender.Client))
	f.body = state.Join(patch)
	for id, value := range tallies(f.body, nil) {
		if value == "" || f.n <= w.store.TakenOf(sender.Client).Top {
			continue // nothing, or a PATCH that the server refuses: a later one came first
		}
		if v.acked[id+"="+value] && has[id] != value && !by(has[id], who) {
			w.fail("page %d sends %s again, which the server had taken, over the later %s of someone else", f.page, value, has[id])
		}
	}
	if w.many && f.rev != "" {
		w.noneBack(f, lists["S:many"])
	}
	f.arrived = true
	w.note("PATCH %d of page %d arrives: %s", f.n, f.page, f.body)
	layouts, before := w.layoutsOf(), string(w.store.Raw())
	taken, err := w.store.PatchNumbered(sender, patch)
	f.taken = taken
	if errors.Is(err, state.ErrLate) {
		// A later PATCH of the page came first, and had all that this one has.
		if string(w.store.Raw()) != before {
			w.fail("the server refuses %s as late, and not whole", f.body)
		}
		f.late = true
		w.note("PATCH %d of page %d is refused: a later one came first", f.n, f.page)
		return
	}
	// The server dropped the page's edit of a layout that was deleted. When that edit had a drawing of
	// the page's user, the page must say so.
	for _, p := range taken.Patches {
		for _, id := range p.Dropped {
			if p.N == f.n && bytes.Contains(f.body, []byte(fmt.Sprintf(`"%s/p%d-`, id, f.page))) {
				w.mustSay[f.page] = true
			}
		}
	}
	if errors.Is(err, state.ErrStaleLayout) {
		// The page edited the top-level charts before it heard that the state has layouts.
		if !charts || len(layouts) == 0 || string(w.store.Raw()) != before {
			w.fail("the server refuses %s for its charts, or not whole", f.body)
		}
		f.stale = true
		w.note("PATCH of page %d is refused, the state has layouts by now", f.page)
		return
	}
	if err != nil {
		w.fail("the server refuses %s: %v", f.body, err)
	}
	if w.layouts {
		w.chartsKept(fmt.Sprintf("the PATCH of page %d", f.page), before, string(w.store.Raw()), sentLayouts...)
		// What others saved in other layouts is as it was.
		w.othersKept(fmt.Sprintf("the PATCH of page %d", f.page), layouts, sentLayouts...)
		w.mirrorIsTheOpenLayouts()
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

func (w *world) answerPatch(f *flown, lost bool) {
	var err error
	if f.dropped || lost {
		err = errors.New("no answer")
	} else if f.refused {
		err = fmt.Errorf("HTTP 409: %w", ErrDrawingsChanged)
	} else if f.stale {
		err = fmt.Errorf("HTTP 409: %w", ErrStaleLayout)
	} else if f.late {
		err = fmt.Errorf("HTTP 409: %w", ErrLate)
	} else if w.twice && f.arrived && len(f.body) > 2 && (f.n+uint64(f.page))%4 == 0 {
		// The second copy of the request, which the store refuses whatever it is: its number came before.
		f.taken = w.store.TakenOf(fmt.Sprintf("p%d", f.page))
		err = fmt.Errorf("HTTP 409: %w", ErrLate)
		w.note("PATCH %d of page %d came twice", f.n, f.page)
	}
	w.note("PATCH of page %d is answered: %v", f.page, err)
	v := w.pages[f.page]
	w.mu.Lock()
	w.open[f.page] = slices.DeleteFunc(w.open[f.page], func(g *flown) bool { return g == f })
	w.mu.Unlock()
	for id, value := range tallies(f.body, nil) {
		switch {
		case value == "":
		case err != nil:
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
		w.note("event for %s: %s %q %q", v.origin, c.Origin, c.Keys, c.IDs["layouts"])
		v.s.RemoteChange(c)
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
	if w.lists && w.rng.IntN(4) == 0 {
		w.listsStep(w.rng.IntN(3))
		return
	}
	if w.fields && w.rng.IntN(5) == 0 {
		w.fieldsStep(w.rng.IntN(3))
		return
	}
	switch n := w.rng.IntN(100); {
	case n < 6 && w.layouts:
		w.browser()
	case n < 12 && w.layouts:
		actor := w.rng.IntN(3)
		edit, what, changed, stuck := w.chartEdit(actor)
		shows := false
		if actor < 2 {
			w.note("page %d %s", actor, what)
			w.pageUpdate(actor, edit)
			w.pages[actor].s.View(func(st *state.State) { shows = stuck(st) })
		} else {
			w.note("the desktop app %s", what)
			layouts := w.layoutsOf()
			w.store.Update("desktop", edit)
			w.othersKept("the desktop app's edit of its charts", layouts, changed)
			w.mirrorIsTheOpenLayouts()
			w.store.View(func(st *state.State) { shows = stuck(st) })
		}
		if !shows {
			w.fail("the edit of the charts didn't stay: %s", what)
		}
	case n < 19 && w.layouts:
		w.draws(w.rng.IntN(3))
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
			w.pageUpdate(actor, edit)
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
		w.replaces(i, chosen)
		w.pageUpdate(i, func(st *state.State) {
			if err := st.Merge(patch); err != nil {
				panic(err)
			}
		})
	case n < 35:
		patch, chosen := w.edit(2)
		w.note("the desktop app edits: %v", chosen)
		w.replaces(2, chosen)
		layouts, before := w.layoutsOf(), string(w.store.Raw())
		w.store.Update("desktop", func(st *state.State) {
			if err := st.Merge(patch); err != nil {
				panic(err)
			}
		})
		if w.layouts {
			var changed []string
			for id := range chosen {
				changed = append(changed, strings.TrimPrefix(id, "l:"))
			}
			w.chartsKept("the desktop app's edit", before, string(w.store.Raw()), changed...)
			w.othersKept("the desktop app's edit", layouts, changed...)
			w.mirrorIsTheOpenLayouts()
		}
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
	case n == 97 && w.restarts:
		w.restart()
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
		for id, want := range map[string]string{"k:own" + strconv.Itoa(i): v.last["k:own"+strconv.Itoa(i)], "d:S:" + strconv.Itoa(i): v.last["d:S:"+strconv.Itoa(i)],
			"l:L" + strconv.Itoa(i): v.last["l:L"+strconv.Itoa(i)]} {
			got := keys[id[2:]]
			if id[0] == 'd' {
				got = symbols[id[2:]]
			}
			if id[0] == 'l' {
				if !w.layouts || want == "" {
					continue // never edited: it is as the test began
				}
				got = json.RawMessage(w.layoutsOf()[id[2:]])
			}
			if want == "" || want == "null" {
				want = ""
			}
			if string(got) != want {
				w.fail("the server has %q for %s, and the last edit of page %d was %q", got, id, i, want)
			}
		}
		v.s.mu.Lock()
		idle := !v.s.dirty && !v.s.failing && !v.s.saving && !v.s.fetching && v.s.underway.all == 0 && len(v.s.held)+len(v.s.want)+len(v.s.open) == 0 && !v.s.wantAll
		v.s.mu.Unlock()
		if !idle || !v.s.Leave() {
			w.fail("page %d isn't at rest", i)
		}
	}
	for i := range w.pages {
		w.mu.Lock()
		said := slices.Clone(w.said[i])
		w.mu.Unlock()
		told := false
		for _, err := range said {
			switch {
			case errors.Is(err, ErrLayoutDeleted):
				// Only about a layout that someone deleted.
				told = true
				if len(w.deleted) == 0 {
					w.fail("page %d says %q, and nobody deleted a layout", i, err)
				}
			case errors.Is(err, ErrChartsDropped):
				if !w.late {
					w.fail("page %d says %q on a state that had layouts from the start", i, err)
				}
			case errors.Is(err, ErrDrawingsChanged), errors.Is(err, ErrStaleLayout), strings.Contains(err.Error(), "no answer"), strings.Contains(err.Error(), "no server"):
				// A save that failed, and was tried again.
			default:
				w.fail("page %d says %q, which nothing in this run is a reason for", i, err)
			}
		}
		if w.mustSay[i] && !told {
			w.fail("the server dropped an edit of page %d, of a layout that was deleted, and the page never said so: %v", i, said)
		}
	}
	if n := len(w.pending0()); n > 0 {
		w.fail("%d requests after the end", n)
	}
	if w.layouts {
		w.mirrorIsTheOpenLayouts()
		w.drawnAreKept()
	}
	if w.lists {
		w.listsAreKept()
	}
	if w.fields {
		w.fieldsAreKept()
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
func run(t *testing.T, seed uint64) []string { return runWith(t, seed, "") }

// runWith is run in a mode: "many" (TestManyDrawingsConverge) or "layouts" (TestLayoutsConverge).
func runWith(t *testing.T, seed uint64, mode string) []string {
	w := newWorld(t, seed, mode)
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
	for _, seed := range []uint64{1, 2, 3, 4, 5, 6, 1001, 1002} {
		mode := ""
		if seed > 1000 {
			mode = "layouts"
		}
		first, second := runWith(t, seed, mode), runWith(t, seed, mode)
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
// It runs seeds 1 to 60, 612 and 701231, or those of TRADECRAFT_SEEDS=from-to. In 701231 a save's PATCH is
// refused for its revision while a leaving PATCH with the same list has no answer, and the save read the
// drawings again without taking them in. In 612 a page whose answer got lost
// takes in a drawing of the desktop app's, which the desktop then removes, so that the server has the list
// of the page's lost PATCH again: the drawing came back when that list was taken for the page's own.
func TestManyDrawingsConverge(t *testing.T) {
	seeds := []uint64{612, 701231}
	for seed := uint64(1); seed <= 60; seed++ {
		seeds = append(seeds, seed)
	}
	for _, seed := range seedsOr(t, seeds) {
		runWith(t, seed, "many")
	}
}

// TestLayoutsConverge is the same world on a state with layouts. Two pages and the desktop app edit, delete
// and open layouts, one that all share and one each of their own, while a tab of today's browser version
// saves its charts into the layout it loaded, also after another one was opened, and requests fail in the
// order the seed decides. A layout is a part of its own: it is sent with the copy it is an edit of, and the
// edit is put over the server's layout field by field, chart by chart and drawing by drawing. Everyone also
// draws in the layouts and removes drawings there, in the working copy as the app does, and the browser tab
// is sometimes one from before it sent only what changed, which sends its charts and settings whole.
//
// In the end both pages show what the server has, mirror included, and are at rest. On the way:
//   - a page removes only the layouts its user removed, and never sends the mirror (arrive);
//   - a drawing that anyone made in a layout and that nobody removed is in that layout at the end, unless the
//     layout was deleted, and in none of the others: whatever was delayed, failed or sent whole by an old
//     tab, nothing that one writer added was lost to another's edit of the same layout (drawnAreKept);
//   - a drawing that anyone erased by itself, in a layout that nobody replaced whole, is in no layout at the
//     end, unless a PATCH with it arrived and its page was never told, which that page can't tell from a
//     PATCH that never arrived (drawnAreKept);
//   - a page writes "layoutId" only when its user opened a layout, or with an edit of the charts that it
//     puts into the layout made of them; a page whose user did nothing writes nothing (arrive);
//   - no PATCH of a page, no edit of the desktop app and no save of the browser tab changes, makes or removes
//     a layout it wasn't for: what another writer saved in another layout is never lost (othersKept);
//   - the browser tab's charts land in its own layout, whichever is open, and are refused whole when that
//     layout is gone or the tab names none (browser);
//   - a value of the tally layout that the server took isn't sent again over a later one of someone else's,
//     nor after the desktop app deleted the layout: nothing deleted comes back, unless the page has reason
//     to send again, as for every tally part (arrive);
//   - the server's mirror is its open layout's after every change (mirrorIsTheOpenLayouts);
//   - an edit of the top-level charts, as the shell makes it in the desktop app and in a page, stays: the
//     actor's store shows it right after, from the open layout (chartEdit);
//   - a page sends its settings only as its user left them, and not because the open layout's sync switches
//     are others than the server's (arrive);
//   - every third seed starts on a state from before layouts, and whoever makes its first layouts, there or
//     after all were deleted, loses no charts: they are in a layout afterwards (chartsKept). A page that
//     edited those charts before it heard of the layouts is refused, and comes to rest all the same.
//
// And in the end the layout that only one page edits is on the server as that page's user left it, deleted
// when the user deleted it.
//
// It runs seeds 1 to 60 and a few more, or those of TRADECRAFT_SEEDS=from-to.
func TestLayoutsConverge(t *testing.T) {
	var seeds []uint64
	for seed := uint64(1); seed <= 60; seed++ {
		seeds = append(seeds, seed)
	}
	// And seeds that lost a drawing or left a layout other than its only writer's while the merge of a
	// layout was written: 484 and 1158 with two PATCHes of one layout under way at a time, 1281 with a
	// layout that the page made and the server had too, 1660 with one of two PATCHes at a time unanswered.
	// In 900004 a PATCH comes twice (world.twice), and the page took the second copy's refusal for the
	// server not having taken it.
	seeds = append(seeds, 219, 484, 1158, 1281, 1660, 900004)
	for _, seed := range seedsOr(t, seeds) {
		runWith(t, seed, "layouts")
	}
}

// TestChartFieldsConverge is TestLayoutsConverge with three more kinds of edit (fieldsStep): everyone gives
// the settings a member of its own, gives the first chart of the layout that nobody replaces compare
// options, a pane height and one more field of its own, and saves or discards drafts. In the end, besides
// everything that TestLayoutsConverge checks, each of those members and fields is on the server as its only
// writer left it (fieldsAreKept): no settings sent from an older copy and no chart merged from one took
// them back.
//
// It runs seeds 1 to 40 and a few more, or those of TRADECRAFT_SEEDS=from-to.
func TestChartFieldsConverge(t *testing.T) {
	var seeds []uint64
	for seed := uint64(1); seed <= 40; seed++ {
		seeds = append(seeds, seed)
	}
	// And seeds that failed while this was written: 12 and 2607 with two PATCHes of one settings member
	// taken in the other order, the second with another setting changed before the page had asked; 560
	// and 613 with a drawing that the server took in the later of two PATCHes and that was erased elsewhere.
	// In 721464 the state lost its layouts again, and the server kept its charts as a layout when a page
	// that still had layouts sent one: the page never heard of that layout.
	// 900118 is the same as 900004 of TestLayoutsConverge.
	seeds = append(seeds, 560, 613, 2607, 51236, 60257, 721464, 900118)
	for _, seed := range seedsOr(t, seeds) {
		runWith(t, seed, "fields")
	}
}

// TestListsAndLookConverge is TestChartFieldsConverge with edits of what several writers share inside one
// key: the chart look, which is one member of the settings, and the watchlists (listsStep). In the end
// every writer's own key of the look is as that writer left it, the shared list has every symbol that
// someone added and didn't take out again, and none that was taken out (listsAreKept).
func TestListsAndLookConverge(t *testing.T) {
	var seeds []uint64
	for seed := uint64(1); seed <= 40; seed++ {
		seeds = append(seeds, seed)
	}
	seeds = append(seeds, 900034) // a PATCH that comes twice, as 900004 of TestLayoutsConverge
	for _, seed := range seedsOr(t, seeds) {
		runWith(t, seed, "lists")
	}
}

// listsStep is one of the edits of TestListsAndLookConverge by an actor.
func (w *world) listsStep(actor int) {
	who, name := []string{"p0", "p1", "D"}[actor], []string{"0", "1", "D"}[actor]
	w.edits++
	value := fmt.Sprintf("%s-%d", who, w.edits)
	var fn func(*state.State)
	var what string
	lists := func(st *state.State) *state.Ordered[[]string] {
		out := state.NewOrdered[[]string]()
		if st.Watchlists != nil {
			for _, k := range st.Watchlists.Keys() {
				l, _ := st.Watchlists.Get(k)
				out.Set(k, slices.Clone(l))
			}
		}
		return out
	}
	switch kind := w.rng.IntN(5); {
	case kind == 0:
		gone := w.rng.IntN(4) == 0
		what = fmt.Sprintf("sets its key of the look to %s", value)
		if w.look[actor] = `"` + value + `"`; gone {
			what, w.look[actor] = "removes its key of the look", "null"
		}
		fn = func(st *state.State) {
			if st.Settings == nil {
				st.Settings = &state.Settings{}
			}
			look := state.Look{}
			if st.Settings.Look != nil {
				look = *st.Settings.Look
			}
			look.Extra = maps.Clone(look.Extra)
			if look.Extra == nil {
				look.Extra = map[string]json.RawMessage{}
			}
			if gone {
				delete(look.Extra, "k"+name)
			} else {
				look.Extra["k"+name] = json.RawMessage(`"` + value + `"`)
			}
			st.Settings.Look = &look
		}
	case kind < 3:
		sym := strings.ToUpper(value)
		what = fmt.Sprintf("adds %s to Main", sym)
		first := w.rng.IntN(3) == 0
		w.inMain[actor] = append(w.inMain[actor], sym)
		fn = func(st *state.State) {
			all := lists(st)
			l, _ := all.Get("Main")
			if first {
				l = append([]string{sym}, l...)
			} else {
				l = append(l, sym)
			}
			all.Set("Main", l)
			st.Watchlists = all
		}
	case kind == 3 && len(w.inMain[actor]) > 0:
		i := w.rng.IntN(len(w.inMain[actor]))
		sym := w.inMain[actor][i]
		w.inMain[actor] = slices.Delete(slices.Clone(w.inMain[actor]), i, i+1)
		w.outOfMain[sym] = true
		what = fmt.Sprintf("takes %s out of Main", sym)
		fn = func(st *state.State) {
			all := lists(st)
			l, _ := all.Get("Main")
			all.Set("Main", slices.DeleteFunc(l, func(s string) bool { return s == sym }))
			st.Watchlists = all
		}
	default:
		sym := strings.ToUpper(value)
		what = fmt.Sprintf("adds %s to its own list", sym)
		w.ownList[actor] = append(w.ownList[actor], sym)
		fn = func(st *state.State) {
			all := lists(st)
			l, _ := all.Get("W" + name)
			all.Set("W"+name, append(l, sym))
			st.Watchlists = all
		}
	}
	if actor == 2 {
		w.note("the desktop app %s", what)
		w.store.Update("desktop", fn)
		return
	}
	w.note("page %d %s", actor, what)
	w.pageUpdate(actor, fn)
}

// listsAreKept is the end of a run of TestListsAndLookConverge.
func (w *world) listsAreKept() {
	st, err := state.Parse(w.store.Raw())
	if err != nil {
		w.fail("the server's state can't be read: %v", err)
	}
	var main []string
	if st.Watchlists != nil {
		main, _ = st.Watchlists.Get("Main")
	}
	for _, sym := range []string{"AAA", "###SECTION", "BBB"} {
		if !slices.Contains(main, sym) {
			w.fail("Main lost %s, which nobody took out: %v", sym, main)
		}
	}
	for sym := range w.outOfMain {
		if slices.Contains(main, sym) {
			w.fail("Main has %s again, which was taken out: %v", sym, main)
		}
	}
	for actor, name := range []string{"0", "1", "D"} {
		want := w.look[actor]
		if want == "" {
			want = "null"
		}
		got := "null"
		if st.Settings != nil && st.Settings.Look != nil && st.Settings.Look.Extra["k"+name] != nil {
			got = string(st.Settings.Look.Extra["k"+name])
		}
		if got != want {
			w.fail("the look's key of %s alone is %s on the server, and it was left as %s", name, got, want)
		}
		for _, sym := range w.inMain[actor] {
			if !slices.Contains(main, sym) {
				w.fail("Main lost %s, which %s added and nobody took out: %v", sym, name, main)
			}
		}
		var own []string
		if st.Watchlists != nil {
			own, _ = st.Watchlists.Get("W" + name)
		}
		if !slices.Equal(own, w.ownList[actor]) {
			w.fail("the list of %s alone is %v on the server, and it was left as %v", name, own, w.ownList[actor])
		}
	}
}

func sameText(a, b json.RawMessage) bool {
	same, err := state.SameJSON(a, b)
	return err == nil && same && len(a) > 0 && len(b) > 0
}

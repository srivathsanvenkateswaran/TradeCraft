package state

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func write(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, File), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func file(t *testing.T, dir string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, File))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// names is what the folder holds.
func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func open(t *testing.T, dir string) *Store {
	t.Helper()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// delay sets WriteDelay for one test. The store's timers read it only when an Update starts one.
func delay(t *testing.T, d time.Duration) {
	old := WriteDelay
	WriteDelay = d
	t.Cleanup(func() { WriteDelay = old })
}

type patch = map[string]json.RawMessage

func mustPatch(t *testing.T, st *Store, body string) {
	t.Helper()
	var p patch
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	if err := st.Patch("http", p); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
}

// is checks the file and the state in memory.
func is(t *testing.T, st *Store, dir, want string) {
	t.Helper()
	inMemory, err := func() (b []byte, err error) {
		st.View(func(s *State) { b, err = s.Marshal() })
		return b, err
	}()
	if err != nil {
		t.Fatal(err)
	}
	for what, got := range map[string][]byte{"the file": file(t, dir), "Raw": st.Raw(), "View": inMemory} {
		if same, err := SameJSON([]byte(want), got); err != nil || !same {
			t.Errorf("%s is %s; want %s (%v)", what, got, want, err)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestOpenAMissingFile(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	if got := string(st.Raw()); got != "{}" {
		t.Errorf("Raw: %s", got)
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("Open wrote %q", got)
	}
}

// A file that is there and can't be read isn't an empty state: the next write would replace it.
func TestOpenAFileItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, File), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("no error")
	}
}

func TestPatchMergesTopLevelKeys(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"layout":"4","watchlists":{"Main":["A"]},"x-new":1}`)
	st := open(t, dir)
	mustPatch(t, st, `{"watchlists":{"Main":["A","B"]}}`)
	is(t, st, dir, `{"layout":"4","watchlists":{"Main":["A","B"]},"x-new":1}`)
	mustPatch(t, st, `{"layout":null,"active":"x","x-new":{"b":1,"a":2}}`)
	is(t, st, dir, `{"layout":null,"active":"x","watchlists":{"Main":["A","B"]},"x-new":{"b":1,"a":2}}`)
	mustPatch(t, st, `{"layout":"1","active":2}`)
	is(t, st, dir, `{"layout":"1","active":2,"watchlists":{"Main":["A","B"]},"x-new":{"b":1,"a":2}}`)
	if got := names(t, dir); !slices.Equal(got, []string{File}) {
		t.Errorf("the folder has %q", got)
	}
}

// The browser's whole state, sent as today's browser sends it, is saved as it is, lists in order.
func TestPatchWithTheBrowsersState(t *testing.T) {
	full := read(t, "browser-full.json")
	dir := t.TempDir()
	st := open(t, dir)
	mustPatch(t, st, string(full))
	is(t, st, dir, string(full))
	mustPatch(t, st, `{"watchlists":{"Z":[],"Main":["A"],"B":[]}}`)
	again := open(t, dir)
	again.View(func(s *State) {
		if got := s.Watchlists.Keys(); !slices.Equal(got, []string{"Z", "Main", "B"}) {
			t.Errorf("order of the lists: %q", got)
		}
		if got := s.Drawings.Keys(); !slices.Equal(got, []string{"BINANCE:BTCUSDT", "BINANCE:SOLUSDT"}) {
			t.Errorf("order of the drawings: %q", got)
		}
	})
}

func TestPatchMergesDrawingsPerSymbol(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"drawings":{"A":[{"id":"1"}],"B":[{"id":"2"}]}}`)
	st := open(t, dir)
	mustPatch(t, st, `{"drawings":{"A":[{"id":"3"}],"C":[]}}`)
	is(t, st, dir, `{"drawings":{"A":[{"id":"3"}],"B":[{"id":"2"}],"C":[]}}`)
	st.View(func(s *State) {
		if got := s.Drawings.Keys(); !slices.Equal(got, []string{"A", "B", "C"}) {
			t.Errorf("order: %q", got)
		}
	})
	mustPatch(t, st, `{"drawings":{"B":null}}`)
	is(t, st, dir, `{"drawings":{"A":[{"id":"3"}],"C":[]}}`)
	mustPatch(t, st, `{"drawings":{}}`)
	is(t, st, dir, `{"drawings":{"A":[{"id":"3"}],"C":[]}}`)
	mustPatch(t, st, `{"drawings":null}`)
	is(t, st, dir, `{"drawings":null}`)
	mustPatch(t, st, `{"drawings":{"A":[],"B":null}}`)
	is(t, st, dir, `{"drawings":{"A":[]}}`)
}

// One symbol's odd value makes the whole object unreadable for the Drawings field. The other symbols
// must survive a patch all the same.
func TestPatchMergesDrawingsThatDoNotFit(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"drawings":{"A":[{"id":"1"}],"B":"odd"}}`)
	st := open(t, dir)
	mustPatch(t, st, `{"drawings":{"C":[]}}`)
	is(t, st, dir, `{"drawings":{"A":[{"id":"1"}],"B":"odd","C":[]}}`)
	mustPatch(t, st, `{"drawings":{"B":null}}`)
	is(t, st, dir, `{"drawings":{"A":[{"id":"1"}],"C":[]}}`)
	st.View(func(s *State) {
		if s.Drawings.Len() != 2 {
			t.Error("the drawings fit now, but the field is empty")
		}
	})
}

func TestPatchRefusesWhatIsNoJSON(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"layout":"4"}`)
	st := open(t, dir)
	for _, v := range []json.RawMessage{nil, json.RawMessage(`{`), json.RawMessage(`1,"x":2`)} {
		if err := st.Patch("http", patch{"paper": v, "layout": json.RawMessage(`"1"`)}); err == nil {
			t.Errorf("%q: no error", v)
		}
	}
	is(t, st, dir, `{"layout":"4"}`)
}

// A patch that can't be written isn't in memory either: its sender is told that it failed.
func TestPatchThatCannotBeWritten(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	st := open(t, dir)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	st.Subscribe(func(c Change) { t.Errorf("%+v", c) })
	if err := st.Patch("http", patch{"layout": json.RawMessage(`"1"`)}); err == nil {
		t.Error("no error")
	}
	if got := string(st.Raw()); got != "{}" {
		t.Errorf("Raw: %s", got)
	}
}

func TestUpdateWritesLater(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	st := open(t, dir)
	st.Update("desktop", func(s *State) { s.Settings = &Settings{Theme: ptr("light")} })
	st.Update("desktop", func(s *State) { s.Layout = ptr("2v") })
	st.View(func(s *State) {
		if *s.Settings.Theme != "light" || *s.Layout != "2v" {
			t.Errorf("%+v", s)
		}
	})
	if got := names(t, dir); len(got) != 0 {
		t.Fatalf("written at once: %q", got)
	}
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"layout":"2v","settings":{"theme":"light"}}`)
	// A write replaces the file, so the same file after another Flush means that it wrote nothing.
	one, _ := os.Stat(filepath.Join(dir, File))
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	if two, _ := os.Stat(filepath.Join(dir, File)); !os.SameFile(one, two) {
		t.Error("Flush wrote with nothing to write")
	}
}

func TestUpdateWritesWithoutFlush(t *testing.T) {
	delay(t, 10*time.Millisecond)
	dir := t.TempDir()
	st := open(t, dir)
	for _, layout := range []string{"2v", "4"} { // the second starts a timer of its own
		st.Update("desktop", func(s *State) { s.Layout = &layout })
		want := fmt.Sprintf("%q", layout)
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			if b, _ := os.ReadFile(filepath.Join(dir, File)); strings.Contains(string(b), want) {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("layout %s was never written", layout)
			}
		}
	}
}

// A patch writes the whole state, so it also saves what Update left.
func TestPatchWritesPendingUpdates(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	st := open(t, dir)
	st.Update("desktop", func(s *State) { s.Layout = ptr("2v") })
	mustPatch(t, st, `{"active":1}`)
	is(t, st, dir, `{"layout":"2v","active":1}`)
}

func TestUpdateThatChangesNothing(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	st := open(t, dir)
	st.Subscribe(func(c Change) { t.Errorf("%+v", c) })
	st.Update("desktop", func(s *State) {})
	st.Update("desktop", func(s *State) { s.Layout = ptr("1"); s.Layout = nil })
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("wrote %q", got)
	}
}

// A raw value that isn't JSON would stop every later save. The store leaves that key as it was.
func TestUpdateWithBrokenRawJSON(t *testing.T) {
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"paper":{"cash":1},"layout":"1"}`)
	st := open(t, dir)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	st.Update("desktop", func(s *State) {
		s.Paper = json.RawMessage(`{"cash":`)
		s.Extra = patch{"x": json.RawMessage(`}`)}
		s.Layout = ptr("4")
	})
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"paper":{"cash":1},"layout":"4"}`)
	if want := []Change{{"desktop", []string{"layout"}}}; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestSubscribe(t *testing.T) {
	delay(t, time.Hour)
	st := open(t, t.TempDir())
	var got []Change
	cancel := st.Subscribe(func(c Change) {
		st.View(func(*State) {}) // the lock is free
		got = append(got, c)
	})
	other := 0
	st.Subscribe(func(Change) { other++ })
	mustPatch(t, st, `{"watchlists":{"Main":[]},"layout":"1"}`)
	st.Update("desktop", func(s *State) { s.Settings = &Settings{Theme: ptr("light")} })
	want := []Change{{"http", []string{"layout", "watchlists"}}, {"desktop", []string{"settings"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	cancel()
	cancel()
	st.Update("desktop", func(s *State) { s.Settings = nil })
	if len(got) != 2 || other != 3 {
		t.Errorf("after cancel: %+v, and the other one had %d", got, other)
	}
}

func TestOpenKeepsAnUnreadableFile(t *testing.T) {
	delay(t, time.Hour)
	const broken = `{"panes":[`
	for name, save := range map[string]func(*Store) error{
		"Patch": func(st *Store) error { return st.Patch("http", patch{"layout": json.RawMessage(`"1"`)}) },
		"Update": func(st *Store) error {
			st.Update("desktop", func(s *State) { s.Layout = ptr("1") })
			return st.Flush()
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, broken)
			st := open(t, dir)
			if got := string(st.Raw()); got != "{}" {
				t.Errorf("Raw: %s", got)
			}
			if got := names(t, dir); !slices.Equal(got, []string{File}) || string(file(t, dir)) != broken {
				t.Fatalf("Open touched the folder: %q", got)
			}
			if err := save(st); err != nil {
				t.Fatal(err)
			}
			is(t, st, dir, `{"layout":"1"}`)
			mustPatch(t, st, `{"layout":"2v"}`)
			bad, _ := filepath.Glob(filepath.Join(dir, File+".bad-*"))
			if len(bad) != 1 || len(names(t, dir)) != 2 {
				t.Fatalf("the folder has %q", names(t, dir))
			}
			if b, _ := os.ReadFile(bad[0]); string(b) != broken {
				t.Errorf("kept %q", b)
			}
		})
	}
}

// A kept file of an earlier start isn't overwritten.
func TestTwoUnreadableFilesInOneSecond(t *testing.T) {
	dir := t.TempDir()
	for _, broken := range []string{"{1", "{2", "{3"} {
		write(t, dir, broken)
		mustPatch(t, open(t, dir), `{"layout":"1"}`)
	}
	bad, _ := filepath.Glob(filepath.Join(dir, File+".bad-*"))
	got := []string{}
	for _, f := range bad {
		b, _ := os.ReadFile(f)
		got = append(got, string(b))
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"{1", "{2", "{3"}) {
		t.Errorf("kept %q", got)
	}
}

func TestPatchAndUpdateTogether(t *testing.T) {
	delay(t, time.Millisecond)
	dir := t.TempDir()
	st := open(t, dir)
	const n = 50
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			err := st.Patch("http", patch{
				fmt.Sprintf("p%d", i): json.RawMessage(`1`),
				"drawings":            json.RawMessage(fmt.Sprintf(`{"P%d":[]}`, i)),
			})
			if err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			st.Update("desktop", func(s *State) {
				if s.Extra == nil {
					s.Extra = patch{}
				}
				s.Extra[fmt.Sprintf("u%d", i)] = json.RawMessage(`1`)
				if s.Drawings == nil {
					s.Drawings = NewOrdered[[]Drawing]()
				}
				s.Drawings.Set(fmt.Sprintf("U%d", i), []Drawing{})
			})
		})
		wg.Go(func() { st.View(func(s *State) { s.Drawings.Keys() }); st.Raw() })
	}
	wg.Wait()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	want := object{}
	drawings := object{}
	for i := range n {
		want[fmt.Sprintf("p%d", i)], want[fmt.Sprintf("u%d", i)] = 1, 1
		drawings[fmt.Sprintf("P%d", i)], drawings[fmt.Sprintf("U%d", i)] = []int{}, []int{}
	}
	want["drawings"] = drawings
	text, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, string(text))
}

// An Update that comes in while a Patch is writing isn't in that write, and nothing after it may take
// it for saved.
func TestUpdateDuringAPatch(t *testing.T) {
	delay(t, time.Hour)
	for i := range 40 {
		dir := t.TempDir()
		st := open(t, dir)
		var wg sync.WaitGroup
		wg.Go(func() {
			if err := st.Patch("http", patch{"layout": json.RawMessage(`"4"`), "drawings": json.RawMessage(`{"A":[]}`)}); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			time.Sleep(time.Duration(i) * 50 * time.Microsecond)
			st.Update("desktop", func(s *State) { s.Active = ptr(1) })
		})
		wg.Wait()
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		is(t, st, dir, `{"layout":"4","active":1,"drawings":{"A":[]}}`)
	}
}

func TestClose(t *testing.T) {
	delay(t, 20*time.Millisecond)
	dir := t.TempDir()
	st := open(t, dir)
	st.Update("desktop", func(s *State) { s.Layout = ptr("4") })
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"layout":"4"}`)
	if err := st.Patch("http", patch{"layout": json.RawMessage(`"1"`)}); err == nil {
		t.Error("Patch after Close: no error")
	}
	st.Update("desktop", func(s *State) { s.Layout = ptr("1") })
	time.Sleep(60 * time.Millisecond)
	is(t, st, dir, `{"layout":"4"}`)
	if err := st.Close(); err != nil {
		t.Errorf("a second Close: %v", err)
	}
}

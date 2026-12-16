package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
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

// stat identifies the state's file, to compare with os.SameFile. On Windows a FileInfo gets its file's
// identity in its first SameFile, so that happens here, before the file is replaced.
func stat(t *testing.T, dir string) os.FileInfo {
	t.Helper()
	fi, err := os.Stat(filepath.Join(dir, File))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(fi, fi) {
		t.Fatal("the file has no identity")
	}
	return fi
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

// quiet drops the log of a test that makes writes fail.
func quiet(t *testing.T) {
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
}

// kept is the contents of the copies that the store made of old states, sorted.
func kept(t *testing.T, dir string) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, File+".bad-*"))
	got := []string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, string(b))
	}
	slices.Sort(got)
	return got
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

func TestGet(t *testing.T) {
	st := open(t, t.TempDir())
	if got := st.Get("watchlists"); got != nil {
		t.Errorf("no key: %s", got)
	}
	mustPatch(t, st, `{"watchlists":{"Main":["A"]}}`)
	st.Update("desktop", func(s *State) { s.Watchlists.Set("Tech", []string{"B"}) })
	got := st.Get("watchlists")
	if string(got) != `{"Main":["A"],"Tech":["B"]}` {
		t.Errorf("%s", got)
	}
	got[0] = 'x'
	if again := st.Get("watchlists"); again[0] != '{' {
		t.Error("a caller can change the state through it")
	}
}

func TestPatchMergesTopLevelKeys(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"layout":"4","watchlists":{"Main":["A"]},"x-new":1}`)
	st := open(t, dir)
	mustPatch(t, st, `{"watchlists":{"Main":["A","B"]}}`)
	is(t, st, dir, `{"layout":"4","watchlists":{"Main":["A","B"]},"x-new":1}`)
	mustPatch(t, st, `{"layout":null,"active":null,"x-new":{"b":1,"a":2}}`)
	is(t, st, dir, `{"layout":null,"active":null,"watchlists":{"Main":["A","B"]},"x-new":{"b":1,"a":2}}`)
	mustPatch(t, st, `{"layout":"1","active":2}`)
	is(t, st, dir, `{"layout":"1","active":2,"watchlists":{"Main":["A","B"]},"x-new":{"b":1,"a":2}}`)
	if got := names(t, dir); !slices.Equal(got, []string{File}) {
		t.Errorf("the folder has %q", got)
	}
}

// The browser's whole state, sent as today's browser sends it, is saved as it is, lists in order. Its
// paper account is the one the paper engine wrote, as the browser read it.
func TestPatchWithTheBrowsersState(t *testing.T) {
	full := read(t, "browser-full.json")
	dir := t.TempDir()
	st := open(t, dir)
	var whole patch
	if err := json.Unmarshal(full, &whole); err != nil {
		t.Fatal(err)
	}
	if err := st.Patch(PaperOrigin, patch{"paper": whole["paper"]}); err != nil {
		t.Fatal(err)
	}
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
			t.Error("the drawings aren't all in the field")
		}
	})
	mustPatch(t, st, `{"drawings":{"A":[]}}`)
	if got := kept(t, dir); len(got) != 1 || !strings.Contains(got[0], "odd") {
		t.Errorf("kept %q", got)
	}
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
	before := stat(t, dir)
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, stat(t, dir)) {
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
	quiet(t)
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
	if want := []Change{{Origin: "desktop", Keys: []string{"layout"}}}; !reflect.DeepEqual(got, want) {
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
	want := []Change{{Origin: "http", Keys: []string{"layout", "watchlists"}}, {Origin: "desktop", Keys: []string{"settings"}}}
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

// What the subscribers hear is in the order of the changes, also when goroutines make them at once, and a
// subscriber that takes its time holds up neither View nor the next change.
func TestSubscribersHearChangesInOrder(t *testing.T) {
	delay(t, time.Hour)
	st := open(t, t.TempDir())
	var made, heard []string
	hold, held := make(chan struct{}), make(chan struct{})
	st.Subscribe(func(c Change) {
		if c.Origin == "first" {
			close(held)
			<-hold
		}
		heard = append(heard, c.Origin)
	})
	change := func(origin string) {
		st.Update(origin, func(s *State) {
			made = append(made, origin)
			s.Active = ptr(len(made))
		})
	}
	var wg sync.WaitGroup
	wg.Go(func() { change("first") })
	<-held
	change("second") // returns, though the first one's subscriber doesn't
	mustPatch(t, st, `{"layout":"2"}`)
	close(hold)
	for g := range 4 {
		wg.Go(func() {
			for i := range 50 {
				change(fmt.Sprint(g, ":", i))
			}
		})
	}
	wg.Wait()
	want := slices.Insert(slices.Clone(made), 2, "http")
	if !slices.Equal(heard, want) {
		t.Errorf("made %q\nheard %q", want, heard)
	}
}

// A subscriber that changes the state, and one that panics, leave the others their changes.
func TestSubscriberThatChangesOrPanics(t *testing.T) {
	delay(t, time.Hour)
	st := open(t, t.TempDir())
	var heard []string
	st.Subscribe(func(c Change) {
		switch heard = append(heard, c.Origin); c.Origin {
		case "a":
			st.Update("b", func(s *State) { s.Active = ptr(2) })
		case "panics":
			panic("in a subscriber")
		}
	})
	st.Update("a", func(s *State) { s.Active = ptr(1) })
	func() {
		defer func() { recover() }()
		st.Update("panics", func(s *State) { s.Active = ptr(3) })
	}()
	st.Update("c", func(s *State) { s.Active = ptr(4) })
	if want := []string{"a", "b", "panics", "c"}; !slices.Equal(heard, want) {
		t.Errorf("%q", heard)
	}
}

// A patch names the keys whose values are new, and a key that is sent again as it is isn't one.
func TestPatchTellsWhatChanged(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	mustPatch(t, st, `{"layout":"1","mine":{"a":1},"drawings":{"A":[],"B":[]}}`)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	mustPatch(t, st, `{}`)
	mustPatch(t, st, `{"layout":"1","mine":{"a":1},"drawings":{"A":[]}}`)
	if len(got) != 0 {
		t.Errorf("nothing changed: %+v", got)
	}
	mustPatch(t, st, `{"layout":"1","mine":{"a":2},"drawings":{"B":null},"new":null}`)
	if want := []Change{{Origin: "http", Keys: []string{"drawings", "mine", "new"}}}; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	is(t, st, dir, `{"layout":"1","mine":{"a":2},"drawings":{"A":[]},"new":null}`)

	// The file is indented and a page's patch isn't. A value that is kept as it came (an unknown key, an
	// indicator's params, a paper account) is the same value after a restart all the same.
	body := `{"mine":{"a":[1,{"b":"x y"}]},"panes":[{"symbol":"A","indicators":[{"id":"sma","params":{"length":20,"source":"close"},"colors":{"sma":"#ff0000"}}]}],` +
		`"paper":{"cash":1,"orders":[{"id":1}]},"strategies":{"s":{"code":"a\n  b"}},"drawings":{"A":[{"id":"d","style":{"width":2,"dash":[1,2]}}]}}`
	if err := st.Patch(PaperOrigin, patch{"paper": json.RawMessage(`{"cash":1,"orders":[{"id":1}]}`)}); err != nil {
		t.Fatal(err) // the paper engine's account, which the page carries along
	}
	mustPatch(t, st, body)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	again := open(t, dir)
	got = nil
	again.Subscribe(func(c Change) { got = append(got, c) })
	mustPatch(t, again, body)
	spaced := strings.NewReplacer(":", " : ", ",", " ,\n").Replace(`{"mine":{"a":[1,{"b":"x y"}]},"paper":{"cash":1,"orders":[{"id":1}]}}`)
	mustPatch(t, again, spaced)
	if len(got) != 0 {
		t.Errorf("nothing changed after a restart: %+v", got)
	}
}

func TestPick(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"mine":[1],"layout":"1","panes":[]}`)
	st := open(t, dir)
	for want, keys := range map[string][]string{
		`{"layout":"1","mine":[1]}`: {"mine", "nothing", "layout", "mine"},
		`{}`:                        nil,
	} {
		if got := string(st.Pick(keys)); got != want {
			t.Errorf("%q: %s", keys, got)
		}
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
			if got := kept(t, dir); !slices.Equal(got, []string{broken}) || len(names(t, dir)) != 2 {
				t.Fatalf("kept %q, and the folder has %q", got, names(t, dir))
			}
		})
	}
}

// Who starts TradeCraft and finds no charts reads in the terminal why, and where the file goes.
func TestOpenSaysWhenItCannotReadTheFile(t *testing.T) {
	const whole = `{"layout":"4"}`
	for _, c := range []struct {
		name, file, temp string
		want             []string // in the line, or no line
	}{
		{"cut off", `{"panes":[`, "", []string{"isn't valid JSON", "starts empty", File + ".bad-"}},
		{"no object", `[1]`, "", []string{"isn't a JSON object", "starts empty", File + ".bad-"}},
		{"cut off, with a whole temp file", `{"panes":[`, whole, []string{"isn't valid JSON", "interrupted save", File + ".bad-"}},
		{"empty", " ", "", []string{"is empty", "starts empty"}},
		{"empty, with a whole temp file", "", whole, []string{"is empty", "interrupted save"}},
		{"good", whole, "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, c.file)
			if c.temp != "" {
				if err := os.WriteFile(filepath.Join(dir, File+".1.tmp"), []byte(c.temp), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			log.SetOutput(&out)
			defer log.SetOutput(os.Stderr)
			open(t, dir)
			if c.want == nil {
				if out.Len() > 0 {
					t.Errorf("%s", &out)
				}
				return
			}
			for _, want := range append(c.want, filepath.Join(dir, File)) {
				if !strings.Contains(out.String(), want) {
					t.Errorf("%q doesn't say %q", &out, want)
				}
			}
			if strings.Count(out.String(), "\n") != 1 {
				t.Errorf("%q isn't one line", &out)
			}
		})
	}
	out := new(bytes.Buffer)
	log.SetOutput(out)
	defer log.SetOutput(os.Stderr)
	if open(t, t.TempDir()); out.Len() > 0 {
		t.Errorf("a new folder: %s", out)
	}
}

// A kept file of an earlier start isn't overwritten.
func TestTwoUnreadableFilesInOneSecond(t *testing.T) {
	dir := t.TempDir()
	for _, broken := range []string{"{1", "{2", "{3"} {
		write(t, dir, broken)
		mustPatch(t, open(t, dir), `{"layout":"1"}`)
	}
	if got := kept(t, dir); !slices.Equal(got, []string{"{1", "{2", "{3"}) {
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

// An Update comes in while a Patch is writing. It isn't held up and isn't in that write, nothing after it
// may take it for saved, and the patch is merged with what it left.
func TestUpdateDuringAPatch(t *testing.T) {
	delay(t, time.Hour)
	var once sync.Once
	var st *Store
	update := func() {
		st.Update("desktop", func(s *State) {
			s.Active = ptr(1)
			s.Layout = ptr("2v")
			s.Drawings.Set("A", []Drawing{{ID: ptr("new")}})
			s.Drawings.Set("C", []Drawing{})
		})
	}
	setVar(t, &syncFile, func(f *os.File) error { once.Do(update); return f.Sync() })
	dir := t.TempDir()
	write(t, dir, `{"drawings":{"A":[],"B":[]}}`)
	st = open(t, dir)
	mustPatch(t, st, `{"layout":"4","drawings":{"B":[{"id":"1"}]}}`)
	if want := `{"layout":"4","drawings":{"A":[],"B":[{"id":"1"}]}}`; !sameText(want, file(t, dir)) {
		t.Errorf("the patch wrote %s", file(t, dir))
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"layout":"4","active":1,"drawings":{"A":[{"id":"new"}],"B":[{"id":"1"}],"C":[]}}`)
}

func sameText(want string, got []byte) bool {
	same, err := SameJSON([]byte(want), got)
	return same && err == nil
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

// A patch of one symbol leaves others alone whose names aren't Unicode.
func TestPatchBesideHalfAnEmoji(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"drawings":{"\ud83d":[{"id":"1"}],"\ud83e":[{"id":"2"}]},"\ud83d":1,"\ud83e":2}`)
	st := open(t, dir)
	mustPatch(t, st, `{"drawings":{"A":[],"\ud83e":[]}}`)
	for _, b := range [][]byte{file(t, dir), st.Raw()} {
		var out bytes.Buffer
		json.Compact(&out, b)
		if want := `{"drawings":{"\ud83d":[{"id":"1"}],"\ud83e":[],"A":[]},"\ud83d":1,"\ud83e":2}`; out.String() != want {
			t.Errorf("%s", &out)
		}
	}
}

// ---------- values that don't fit ----------

// A typed value takes the place of one that didn't fit: the store keeps the old state first, once.
func TestReplacingAnOddValueKeepsACopy(t *testing.T) {
	delay(t, time.Hour)
	edit := func(s *State) {
		if s.Watchlists == nil {
			s.Watchlists = NewOrdered[[]string]()
		}
		s.Watchlists.Set("Old", []string{"X"})
		s.Active = ptr(1)
		if s.Settings == nil {
			s.Settings = &Settings{}
		}
		s.Settings.Bars = ptr(500)
	}
	for in, keeps := range map[string]bool{
		`{"watchlists":{"Old":null}}`:            false,
		`{"watchlists":null,"active":null}`:      false,
		`{"settings":{"theme":"dark","bars":1}}`: false,
		`{"watchlists":["A"],"layout":"1"}`:      true,
		`{"watchlists":{"A":["1"],"Old":"B,C"}}`: true,
		`{"active":"x","settings":{"bars":1}}`:   true,
		`{"settings":{"bars":3000.5}}`:           true,
	} {
		dir := t.TempDir()
		write(t, dir, in)
		st := open(t, dir)
		for i := range 3 {
			st.Update("desktop", edit)
			st.Update("desktop", func(s *State) { s.ActiveWatchlist = ptr(fmt.Sprint(i)) })
			if err := st.Flush(); err != nil {
				t.Fatal(err)
			}
		}
		got := kept(t, dir)
		if !keeps {
			if len(got) != 0 {
				t.Errorf("%s: kept %q", in, got)
			}
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: kept %q", in, got)
		} else if same, _ := SameJSON([]byte(in), []byte(got[0])); !same {
			t.Errorf("%s: kept %s", in, got[0])
		}
	}
}

func TestPatchReplacingAnOddValueKeepsACopy(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"watchlists":["A"],"active":null}`)
	st := open(t, dir)
	mustPatch(t, st, `{"active":1,"layout":"1"}`)
	if got := kept(t, dir); len(got) != 0 {
		t.Errorf("kept %q", got)
	}
	for range 2 {
		mustPatch(t, st, `{"watchlists":{"Main":[]}}`)
	}
	if got := kept(t, dir); len(got) != 1 || !strings.Contains(got[0], `"A"`) {
		t.Errorf("kept %q", got)
	}
}

// Members of the lists and drawings that aren't lists are lost when someone builds the object anew or
// sends one without them. The store keeps the old state first.
func TestLosingAnOddMemberKeepsACopy(t *testing.T) {
	delay(t, time.Hour)
	const old = `{"watchlists":{"A":["1"],"New format":{"symbols":["2"]},"Empty":null},"drawings":{"X":"odd","Y":[]}}`
	send := func(body string) func(*Store) {
		return func(st *Store) { mustPatch(t, st, body) }
	}
	edit := func(fn func(*State)) func(*Store) {
		return func(st *Store) {
			st.Update("desktop", fn)
			if err := st.Flush(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name  string
		do    func(*Store)
		keeps bool
	}{
		{"rebuild the lists", edit(func(s *State) {
			lists := NewOrdered[[]string]()
			for _, k := range s.Watchlists.Keys() {
				v, _ := s.Watchlists.Get(k)
				lists.Set(k, v)
			}
			s.Watchlists = lists
		}), true},
		{"remove the drawings", edit(func(s *State) { s.Drawings = nil }), true},
		{"rename over it", edit(func(s *State) { s.Watchlists.Rename("A", "New format") }), true},
		{"rename, move, add and delete", edit(func(s *State) {
			s.Watchlists.Rename("A", "B")
			s.Watchlists.Set("C", []string{})
			s.Watchlists.Move("C", 0)
			s.Watchlists.Delete("B")
		}), false},
		{"a copy that is changed", edit(func(s *State) {
			lists := s.Watchlists.Clone(slices.Clone)
			lists.Set("A", []string{})
			s.Watchlists = lists
		}), false},
		{"send lists without it", send(`{"watchlists":{"A":["1"]}}`), true},
		{"send lists with a list for it", send(`{"watchlists":{"A":["1"],"New format":[],"Empty":[]}}`), true},
		{"send lists with it", send(`{"watchlists":{"New format":{"symbols":["2"]}}}`), false},
		{"send lists with it changed", send(`{"watchlists":{"New format":{"symbols":["3"]}}}`), false},
		{"send another symbol", send(`{"drawings":{"Y":[{"id":"1"}]}}`), false},
		{"send its symbol", send(`{"drawings":{"X":[]}}`), true},
		{"remove its symbol", send(`{"drawings":{"X":null}}`), true},
		{"send drawings that are null", send(`{"drawings":null}`), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, old)
			c.do(open(t, dir))
			got := kept(t, dir)
			if !c.keeps {
				if len(got) != 0 {
					t.Errorf("kept %q", got)
				}
			} else if len(got) != 1 || !sameText(old, []byte(got[0])) {
				t.Errorf("kept %q", got)
			}
		})
	}
}

// The browser tries a failed save again every few seconds.
func TestFailingPatchesKeepOneCopy(t *testing.T) {
	const old = `{"watchlists":["A"],"layout":"1"}`
	patchLists := func(st *Store) error {
		return st.Patch("http", patch{"watchlists": json.RawMessage(`{"Main":[]}`)})
	}
	for name, failing := range map[string]func(file string) bool{
		"the state": func(file string) bool { return strings.HasSuffix(file, ".tmp") },
		"the copy":  func(file string) bool { return strings.Contains(file, ".bad-") },
	} {
		t.Run(name, func(t *testing.T) {
			full := true
			setVar(t, &syncFile, func(f *os.File) error {
				if full && failing(f.Name()) {
					return errDisk
				}
				return f.Sync()
			})
			dir := t.TempDir()
			write(t, dir, old)
			st := open(t, dir)
			for range 3 {
				if err := patchLists(st); !errors.Is(err, errDisk) {
					t.Fatalf("Patch: %v", err)
				}
			}
			full = false
			if err := patchLists(st); err != nil {
				t.Fatal(err)
			}
			is(t, st, dir, `{"watchlists":{"Main":[]},"layout":"1"}`)
			if got := kept(t, dir); len(got) != 1 || !sameText(old, []byte(got[0])) {
				t.Errorf("kept %q", got)
			}
			// Another state that gets lost is another copy.
			mustPatch(t, st, `{"watchlists":["B"]}`)
			mustPatch(t, st, `{"watchlists":{"Main":[]}}`)
			if got := kept(t, dir); len(got) != 2 {
				t.Errorf("kept %q", got)
			}
		})
	}
}

// ---------- a disk that fails ----------

// setVar sets a package variable for one test. Call it before open, so that the store is closed first.
func setVar[T any](t *testing.T, p *T, v T) {
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

var errDisk = errors.New("the test's disk failed")

// A reader that has the file open makes the rename fail on Windows, for a moment.
func TestRenameIsTriedAgain(t *testing.T) {
	tries := 0
	setVar(t, &renameWait, time.Minute)
	setVar(t, &rename, func(from, to string) error {
		if tries++; tries < 3 {
			return errDisk
		}
		return os.Rename(from, to)
	})
	dir := t.TempDir()
	write(t, dir, `{"layout":"1"}`)
	before := stat(t, dir)
	st := open(t, dir)
	mustPatch(t, st, `{"layout":"4"}`)
	is(t, st, dir, `{"layout":"4"}`)
	if tries != 3 || os.SameFile(before, stat(t, dir)) {
		t.Errorf("%d tries, or the file was written in place", tries)
	}
}

// On Windows the rename fails for as long as the reader is there, and the store writes in place.
func TestWriteUnderAReader(t *testing.T) {
	setVar(t, &renameWait, 50*time.Millisecond)
	dir := t.TempDir()
	write(t, dir, `{"layout":"a long name, longer than the next"}`)
	st := open(t, dir)
	reader, err := os.Open(filepath.Join(dir, File))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	mustPatch(t, st, `{"layout":"4"}`)
	is(t, st, dir, `{"layout":"4"}`)
	if got := names(t, dir); !slices.Equal(got, []string{File}) {
		t.Errorf("the folder has %q", got)
	}
}

// noRename makes every rename fail, so that the store writes in place.
func noRename(t *testing.T) {
	setVar(t, &renameWait, time.Millisecond)
	setVar(t, &rename, func(string, string) error { return errDisk })
}

func TestWriteInPlace(t *testing.T) {
	noRename(t)
	dir := t.TempDir()
	write(t, dir, `{"layout":"a long name, longer than the next"}`)
	st := open(t, dir)
	for _, layout := range []string{"1", "a longer name"} {
		mustPatch(t, st, fmt.Sprintf(`{"layout":%q}`, layout))
		is(t, st, dir, fmt.Sprintf(`{"layout":%q}`, layout))
	}
	if got := names(t, dir); !slices.Equal(got, []string{File}) {
		t.Errorf("the folder has %q", got)
	}
}

// fullDisk cuts state.json to five bytes and fails its write, while *on is true. Temp files are fine.
func fullDisk(t *testing.T, on *atomic.Bool) {
	setVar(t, &syncFile, func(f *os.File) error {
		if on.Load() && filepath.Base(f.Name()) == File {
			f.Truncate(5)
			return errDisk
		}
		return f.Sync()
	})
}

// A write in place fails halfway. The patch has failed, so the old state must be there after a crash,
// and the next write must repair the file although nothing has changed since.
func TestWriteInPlaceThatFails(t *testing.T) {
	quiet(t)
	const old = `{"layout":"1","x":1}`
	for name, repair := range map[string]func(*Store) error{
		"Flush": (*Store).Flush,
		"Close": (*Store).Close,
		"timer": nil,
	} {
		t.Run(name, func(t *testing.T) {
			var full atomic.Bool
			noRename(t)
			fullDisk(t, &full)
			if repair == nil {
				setVar(t, &retryDelay, 20*time.Millisecond)
			} else {
				setVar(t, &retryDelay, time.Hour)
			}
			dir := t.TempDir()
			write(t, dir, old)
			st := open(t, dir)

			full.Store(true)
			for range 2 {
				if err := st.Patch("http", patch{"layout": json.RawMessage(`"4"`)}); !errors.Is(err, errDisk) {
					t.Fatalf("Patch: %v", err)
				}
			}
			if same, _ := SameJSON([]byte(old), st.Raw()); !same {
				t.Errorf("Raw after the failed patch: %s", st.Raw())
			}
			if repair != nil {
				if err := repair(st); !errors.Is(err, errDisk) {
					t.Errorf("the disk is still full, but the error is %v", err)
				}
				if b := file(t, dir); json.Valid(b) {
					t.Fatalf("the test didn't cut the file: %s", b)
				}
				crashed, err := Open(dir) // as if the process had ended here
				if err != nil {
					t.Fatal(err)
				}
				if same, _ := SameJSON([]byte(old), crashed.Raw()); !same {
					t.Errorf("after a crash the state is %s", crashed.Raw())
				}
			}

			full.Store(false)
			if repair != nil {
				if err := repair(st); err != nil {
					t.Fatal(err)
				}
				is(t, st, dir, old)
			}
			for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
				if same, _ := SameJSON([]byte(old), file(t, dir)); same && len(names(t, dir)) == 1 {
					break
				}
				if time.Now().After(end) {
					t.Fatalf("never repaired: %s in %q", file(t, dir), names(t, dir))
				}
			}
		})
	}
}

// The whole text is in the file and only then the disk reports a failure. The patch has failed, so its
// text mustn't be the state after a crash.
func TestWriteInPlaceThatFailsAtTheEnd(t *testing.T) {
	quiet(t)
	noRename(t)
	setVar(t, &retryDelay, time.Hour)
	var bad atomic.Bool
	setVar(t, &syncFile, func(f *os.File) error {
		if bad.Load() && filepath.Base(f.Name()) == File {
			return errDisk
		}
		return f.Sync()
	})
	const old = `{"layout":"1","x":1}`
	dir := t.TempDir()
	write(t, dir, old)
	st := open(t, dir)
	bad.Store(true)
	for range 2 { // the second finds the file damaged already
		if err := st.Patch("http", patch{"layout": json.RawMessage(`"4"`)}); !errors.Is(err, errDisk) {
			t.Fatalf("Patch: %v", err)
		}
		crashed, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !sameText(old, crashed.Raw()) {
			t.Errorf("after a crash the state is %s", crashed.Raw())
		}
	}
	bad.Store(false)
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, old)
	if got := names(t, dir); !slices.Equal(got, []string{File}) {
		t.Errorf("the folder has %q", got)
	}
}

// The same for a first save: there was no file, and there is none after the failure.
func TestFirstWriteInPlaceThatFails(t *testing.T) {
	var full atomic.Bool
	noRename(t)
	fullDisk(t, &full)
	dir := t.TempDir()
	st := open(t, dir)
	full.Store(true)
	for range 2 {
		if err := st.Patch("http", patch{"layout": json.RawMessage(`"4"`)}); err == nil {
			t.Fatal("no error")
		}
		if got := names(t, dir); len(got) != 0 {
			t.Errorf("the folder has %q", got)
		}
	}
	full.Store(false)
}

// An Update whose write fails is written by a later try.
func TestUpdateIsTriedAgain(t *testing.T) {
	quiet(t)
	delay(t, time.Millisecond)
	setVar(t, &retryDelay, 10*time.Millisecond)
	var tries atomic.Int32
	setVar(t, &syncFile, func(f *os.File) error {
		if tries.Add(1) < 3 {
			return errDisk
		}
		return f.Sync()
	})
	dir := t.TempDir()
	write(t, dir, `{"layout":"1"}`)
	st := open(t, dir)
	st.Update("desktop", func(s *State) { s.Layout = ptr("4") })
	// Wait for the third try without reading the file: on Windows a reader holding it open makes the
	// store's rename over it fail, which would be a fourth try for a reason of the test's own.
	for end := time.Now().Add(10 * time.Second); tries.Load() < 3; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d tries in 10 s", tries.Load())
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(file(t, dir)), `"4"`) {
		t.Error("never written")
	}
	if n := tries.Load(); n != 3 {
		t.Errorf("%d tries", n)
	}
}

// When the disk doesn't confirm the new file, the old one must stay.
func TestSyncErrors(t *testing.T) {
	for _, c := range []struct {
		err  error
		fail bool
	}{
		{syscall.ENOSPC, true},
		{syscall.EIO, true},
		{syscall.ENOTSUP, false},
		{syscall.EINVAL, false},
	} {
		t.Run(c.err.Error(), func(t *testing.T) {
			setVar(t, &syncFile, func(f *os.File) error { return &os.PathError{Op: "sync", Path: f.Name(), Err: c.err} })
			dir := t.TempDir()
			write(t, dir, `{"layout":"1"}`)
			st := open(t, dir)
			err := st.Patch("http", patch{"layout": json.RawMessage(`"4"`)})
			if (err != nil) != c.fail {
				t.Errorf("Patch: %v", err)
			}
			if c.fail {
				is(t, st, dir, `{"layout":"1"}`)
			} else {
				is(t, st, dir, `{"layout":"4"}`)
			}
			if got := names(t, dir); !slices.Equal(got, []string{File}) {
				t.Errorf("the folder has %q", got)
			}
		})
	}
}

func TestOpenRecoversFromATempFile(t *testing.T) {
	const whole = `{"layout":"4"}`
	for _, c := range []struct {
		name, file string
		temps      []string // oldest first
		want       string
		kept       []string
	}{
		{"an empty file", ``, []string{whole}, whole, []string{}},
		{"a cut file", `{"lay`, []string{whole}, whole, []string{`{"lay`}},
		{"the youngest", ``, []string{`{"layout":"1"}`, whole}, whole, []string{}},
		{"the youngest that is whole", ``, []string{whole, `{"la`, ``}, whole, []string{}},
		{"none is whole", `{"lay`, []string{`{"l`}, `{}`, []string{`{"lay`}},
		{"a good file", `{"layout":"2v"}`, []string{whole}, `{"layout":"2v"}`, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, c.file)
			for i, text := range c.temps {
				pid := 90 - i
				if i == 0 {
					pid = os.Getpid() // the store's own name for its temp file
				}
				name := filepath.Join(dir, fmt.Sprintf("%s.%d.tmp", File, pid))
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				at := time.Now().Add(time.Duration(i-10) * time.Minute)
				if err := os.Chtimes(name, at, at); err != nil {
					t.Fatal(err)
				}
			}
			before := names(t, dir)
			st := open(t, dir)
			if same, _ := SameJSON([]byte(c.want), st.Raw()); !same {
				t.Errorf("Raw: %s", st.Raw())
			}
			if got := names(t, dir); !slices.Equal(got, before) {
				t.Errorf("Open changed the folder from %q to %q", before, got)
			}
			// The recovered state goes into the file without any change to it.
			if err := st.Flush(); err != nil {
				t.Fatal(err)
			}
			if c.want == whole {
				is(t, st, dir, whole)
			}
			mustPatch(t, st, `{"active":1}`)
			if got := kept(t, dir); !slices.Equal(got, c.kept) {
				t.Errorf("kept %q", got)
			}
		})
	}
}

// Who deletes state.json wants to start afresh.
func TestOpenDoesNotRecoverADeletedFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, File+".1.tmp"), []byte(`{"layout":"4"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := string(open(t, dir).Raw()); got != "{}" {
		t.Errorf("%s", got)
	}
}

// Two browser tabs read the same drawings and both send their list of one symbol. The second one's is
// based on a list that the first has replaced, so it is refused whole, and the first one's new drawing
// stays.
func TestPatchIfRefusesDrawingsBasedOnAnOlderList(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"layout":"1","drawings":{"A":[{"id":"a"}]}}`)
	st := open(t, dir)
	rev, drawings := st.Drawings()
	if !sameText(`{"A":[{"id":"a"}]}`, drawings) {
		t.Fatalf("drawings: %s", drawings)
	}
	patchIf := func(body, rev string) error {
		var p patch
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		return st.PatchIf("http:tab", p, rev)
	}
	if err := patchIf(`{"drawings":{"A":[{"id":"a"},{"id":"x"}]}}`, rev); err != nil {
		t.Fatal(err)
	}
	var told []Change
	defer st.Subscribe(func(c Change) { told = append(told, c) })()
	if err := patchIf(`{"layout":"4","drawings":{"A":[{"id":"a"},{"id":"y"}]}}`, rev); !errors.Is(err, ErrDrawingsChanged) {
		t.Fatalf("the second tab's patch: %v", err)
	}
	is(t, st, dir, `{"layout":"1","drawings":{"A":[{"id":"a"},{"id":"x"}]}}`)
	// No subscriber hears of a refused patch, so no page gets a "state" event for it.
	if len(told) != 0 {
		t.Errorf("a refused patch was announced: %+v", told)
	}
	next, _ := st.Drawings()
	if next == rev || next == "" {
		t.Fatalf("the revision after a change is %q, before it %q", next, rev)
	}
	if err := patchIf(`{"drawings":{"A":[{"id":"a"},{"id":"x"},{"id":"y"}]}}`, next); err != nil {
		t.Fatal(err)
	}
	if want := []Change{{Origin: "http:tab", Keys: []string{"drawings"}}}; !reflect.DeepEqual(told, want) {
		t.Errorf("the patch that was taken was announced as %+v", told)
	}
	is(t, st, dir, `{"layout":"1","drawings":{"A":[{"id":"a"},{"id":"x"},{"id":"y"}]}}`)

	// Without a revision nothing is asked, as for the desktop app and every caller before this.
	mustPatch(t, st, `{"drawings":{"A":[]}}`)
	is(t, st, dir, `{"layout":"1","drawings":{"A":[]}}`)
	// A patch without drawings is refused too when its revision is old: the caller asked.
	if err := patchIf(`{"layout":"2v"}`, next); !errors.Is(err, ErrDrawingsChanged) {
		t.Errorf("a patch of another key with an old revision: %v", err)
	}
	// The desktop app's changes count.
	before, _ := st.Drawings()
	st.Update("desktop", func(s *State) { s.Drawings.Set("B", []Drawing{{ID: ptr("d")}}) })
	if after, _ := st.Drawings(); after == before {
		t.Error("an Update of the drawings left their revision")
	}
	if err := patchIf(`{"drawings":{"A":[{"id":"z"}]}}`, before); !errors.Is(err, ErrDrawingsChanged) {
		t.Errorf("a patch based on the drawings before an Update: %v", err)
	}
}

// The revision is the same for the same stored drawings, whoever opens the folder: also with keys that
// TradeCraft doesn't know, a symbol whose value is no list and a list with what is no drawing, which are
// kept as they came. A change of another key leaves it.
func TestDrawingsRevision(t *testing.T) {
	dir := t.TempDir()
	st := open(t, dir)
	empty, drawings := st.Drawings()
	if empty == "" || string(drawings) != "{}" {
		t.Fatalf("no drawings: %q %s", empty, drawings)
	}
	mustPatch(t, st, `{"drawings":{"A":[{"id":"a","points":[{"time":1,"price":1.0}],"q":{"r":[1.0, 2]}}],"odd":{"weird": true},"B":[1,"x",null]}}`)
	rev, _ := st.Drawings()
	st.Update("desktop", func(s *State) { s.Layout = ptr("4") })
	if after, _ := st.Drawings(); after != rev {
		t.Errorf("an Update of the layout changed the drawings' revision")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if again, _ := open(t, dir).Drawings(); again != rev || rev == empty {
		t.Errorf("after opening again %q, before %q, empty %q", again, rev, empty)
	}
}

// The desktop app changes the drawings while a patch with a revision is being written. The patch is
// refused, and neither the state nor the file keeps anything of it.
func TestPatchIfWithAnUpdateDuringItsWrite(t *testing.T) {
	delay(t, time.Hour)
	var once sync.Once
	var st *Store
	update := func() {
		st.Update("desktop", func(s *State) { s.Drawings.Set("A", []Drawing{{ID: ptr("a")}, {ID: ptr("desktop")}}) })
	}
	setVar(t, &syncFile, func(f *os.File) error { once.Do(update); return f.Sync() })
	dir := t.TempDir()
	write(t, dir, `{"layout":"1","drawings":{"A":[{"id":"a"}]}}`)
	st = open(t, dir)
	rev, _ := st.Drawings()
	err := st.PatchIf("http", patch{"layout": json.RawMessage(`"4"`), "drawings": json.RawMessage(`{"A":[{"id":"a"},{"id":"x"}]}`)}, rev)
	if !errors.Is(err, ErrDrawingsChanged) {
		t.Fatalf("the patch: %v", err)
	}
	is(t, st, dir, `{"layout":"1","drawings":{"A":[{"id":"a"},{"id":"desktop"}]}}`)
}

// An element of a symbol's list that isn't an object, as a file from elsewhere may have, stays where it is:
// the list still has its drawings, and an edit of it writes the element back and keeps no copy of the file.
func TestAnElementThatIsNoObjectStaysInItsList(t *testing.T) {
	delay(t, time.Hour)
	a := `{"id":"a","type":"hline","points":[{"time":1,"price":1}]}`
	for in, want := range map[string]string{
		`{"drawings":{"S":[` + a + `,null]}}`:         `{"drawings":{"S":[` + a + `,null,{"id":"new","type":"hline"}]}}`,
		`{"drawings":{"S":[7,` + a + `,"x",[1.50]]}}`: `{"drawings":{"S":[7,` + a + `,"x",[1.50],{"id":"new","type":"hline"}]}}`,
	} {
		dir := t.TempDir()
		write(t, dir, in)
		st := open(t, dir)
		var ids []string
		st.Update("desktop", func(s *State) {
			list, ok := s.Drawings.Get("S")
			if !ok {
				t.Errorf("%s: the app has no list for S", in)
			}
			for _, d := range list {
				if d.ID != nil {
					ids = append(ids, *d.ID)
				}
			}
			s.Drawings.Set("S", append(list, Drawing{ID: ptr("new"), Type: ptr("hline")}))
		})
		if err := st.Flush(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids, []string{"a"}) {
			t.Errorf("%s: the list's drawings are %q", in, ids)
		}
		is(t, st, dir, want)
		if strings.Contains(in, "1.50") && !bytes.Contains(st.Raw(), []byte("1.50")) {
			t.Errorf("%s: the element isn't as it was in %s", in, st.Raw())
		}
		if got := kept(t, dir); len(got) != 0 {
			t.Errorf("%s: kept %q", in, got)
		}
		var clone *State
		st.View(func(s *State) { clone = s.Clone() })
		if b, err := clone.Marshal(); err != nil {
			t.Fatal(err)
		} else if same, _ := SameJSON([]byte(want), b); !same {
			t.Errorf("%s: a clone is %s", in, b)
		}
	}
}

// The same, and the write that takes the refused patch out of the file again fails. The next write has the
// state, and still nobody has heard of the patch.
func TestPatchIfThatCannotBeTakenBack(t *testing.T) {
	quiet(t)
	delay(t, time.Hour)
	setVar(t, &retryDelay, time.Hour)
	var st *Store
	syncs, broken := 0, true
	setVar(t, &syncFile, func(f *os.File) error {
		syncs++
		if syncs == 1 {
			st.Update("desktop", func(s *State) { s.Drawings.Set("A", []Drawing{{ID: ptr("a")}, {ID: ptr("desktop")}}) })
			return f.Sync()
		}
		if broken {
			return errDisk
		}
		return f.Sync()
	})
	dir := t.TempDir()
	write(t, dir, `{"layout":"1","drawings":{"A":[{"id":"a"}]}}`)
	st = open(t, dir)
	var told []Change
	defer st.Subscribe(func(c Change) { told = append(told, c) })()
	rev, _ := st.Drawings()
	err := st.PatchIf("http", patch{"layout": json.RawMessage(`"4"`), "drawings": json.RawMessage(`{"A":[{"id":"a"},{"id":"x"}]}`)}, rev)
	if !errors.Is(err, ErrDrawingsChanged) || syncs < 2 {
		t.Fatalf("the patch: %v, after %d writes", err, syncs)
	}
	want := `{"layout":"1","drawings":{"A":[{"id":"a"},{"id":"desktop"}]}}`
	if got := st.Raw(); !sameText(want, got) {
		t.Errorf("the state is %s", got)
	}
	broken = false
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, want)
	if want := []Change{{Origin: "desktop", Keys: []string{"drawings"}}}; !reflect.DeepEqual(told, want) {
		t.Errorf("announced: %+v", told)
	}
}

// Tabs that each add drawings to one symbol, by reading the drawings, adding to the list and sending it
// for the revision they read, and again when that is refused, while the desktop app adds its own. Every
// drawing is there in the end, in memory and in the file.
func TestManyWritersLoseNoDrawing(t *testing.T) {
	delay(t, time.Millisecond)
	dir := t.TempDir()
	write(t, dir, `{"drawings":{"A":[]}}`)
	st := open(t, dir)
	const tabs, each, desktop = 4, 8, 20
	var wg sync.WaitGroup
	var refused atomic.Int64
	for tab := range tabs {
		wg.Go(func() {
			for i := range each {
				for {
					rev, drawings := st.Drawings()
					var lists map[string][]json.RawMessage
					if err := json.Unmarshal(drawings, &lists); err != nil {
						t.Error(err)
						return
					}
					list, _ := json.Marshal(append(lists["A"], json.RawMessage(fmt.Sprintf(`{"id":"t%d-%d"}`, tab, i))))
					err := st.PatchIf("http", patch{"drawings": json.RawMessage(`{"A":` + string(list) + `}`)}, rev)
					if err == nil {
						break
					}
					if !errors.Is(err, ErrDrawingsChanged) {
						t.Error(err)
						return
					}
					refused.Add(1)
				}
			}
		})
	}
	wg.Go(func() {
		for i := range desktop {
			st.Update("desktop", func(s *State) {
				list, _ := s.Drawings.Get("A")
				s.Drawings.Set("A", append(slices.Clone(list), Drawing{ID: ptr(fmt.Sprintf("d%d", i))}))
			})
			time.Sleep(time.Millisecond)
		}
	})
	wg.Wait()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	_, drawings := open(t, dir).Drawings()
	for _, got := range [][]byte{drawings, file(t, dir)} {
		if n := bytes.Count(got, []byte(`"id"`)); n != tabs*each+desktop {
			t.Fatalf("%d drawings of %d, after %d refusals: %s", n, tabs*each+desktop, refused.Load(), got)
		}
	}
}

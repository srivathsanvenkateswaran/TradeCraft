package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// numbered sends a patch as a page's, with a number.
func numbered(t *testing.T, st *Store, page string, n uint64, body string) (Taken, error) {
	t.Helper()
	var p patch
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	return st.PatchNumbered(Sender{Origin: "http", Client: page, Number: n}, p)
}

func tookIs(t *testing.T, taken Taken, n uint64, took, known bool) {
	t.Helper()
	if a, b := taken.Took(n); a != took || b != known {
		t.Errorf("of %d the store says taken %v, known %v; want %v, %v (%+v)", n, a, b, took, known, taken)
	}
}

// A page's patches are taken in the order of their numbers. One that comes after a later one is refused,
// and the answer to any of them says which were taken.
func TestAPatchAfterALaterOneIsRefused(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"tally":"a","settings":{"theme":"dark"}}`)
	st := open(t, dir)
	if _, err := numbered(t, st, "p", 1, `{"tally":"b"}`); err != nil {
		t.Fatal(err)
	}
	taken, err := numbered(t, st, "p", 3, `{"settingsChanged":{"bars":300}}`)
	if err != nil {
		t.Fatal(err)
	}
	tookIs(t, taken, 1, true, true)
	tookIs(t, taken, 2, false, true)
	tookIs(t, taken, 3, true, true)
	tookIs(t, taken, 4, false, false)
	taken, err = numbered(t, st, "p", 2, `{"tally":"late"}`)
	if !errors.Is(err, ErrLate) {
		t.Errorf("the late patch: %v", err)
	}
	tookIs(t, taken, 2, false, true)
	isJSON(t, "the tally", st.Get("tally"), `"b"`)
	// Another page's numbers are its own.
	if _, err := numbered(t, st, "q", 1, `{"tally":"q"}`); err != nil {
		t.Errorf("another page's first patch: %v", err)
	}
	// An empty patch asks, and takes a number: what comes with a lower one afterwards is refused.
	was, _ := os.ReadFile(filepath.Join(dir, File))
	taken, err = numbered(t, st, "p", 6, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	tookIs(t, taken, 3, true, true)
	tookIs(t, taken, 6, false, true)
	if now, _ := os.ReadFile(filepath.Join(dir, File)); string(now) != string(was) {
		t.Error("the question wrote the state")
	}
	if _, err := numbered(t, st, "p", 5, `{"tally":"late"}`); !errors.Is(err, ErrLate) {
		t.Errorf("a patch from before the question: %v", err)
	}
	// A patch that is refused for what it says has used its number too.
	if _, err := numbered(t, st, "p", 7, `{"layoutsFrom":3}`); !errors.Is(err, ErrBadPatch) {
		t.Errorf("a bad patch: %v", err)
	}
	taken, _ = numbered(t, st, "p", 8, `{}`)
	tookIs(t, taken, 7, false, true)
}

// A patch that was made while an earlier one had no answer comes with a body for each case, and the store
// picks by what it took.
func TestAPatchWithABodyForEachCase(t *testing.T) {
	delay(t, time.Hour)
	second := `{"settingsChanged":{"bars":300},"after":{"1":{"settingsChanged":{"bars":300,"theme":null}},"2":{"tally":"after 2"}}}`
	for _, first := range []bool{false, true} {
		dir := t.TempDir()
		write(t, dir, `{"settings":{"syncSymbol":true}}`)
		st := open(t, dir)
		if first {
			if _, err := numbered(t, st, "p", 1, `{"settingsChanged":{"theme":"light"}}`); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := numbered(t, st, "p", 3, second); err != nil {
			t.Fatal(err)
		}
		isJSON(t, "the settings", st.Get("settings"), `{"syncSymbol":true,"bars":300}`)
		if st.Get("after") != nil || st.Get("tally") != nil {
			t.Errorf("the state is %s", st.Raw())
		}
	}
	// The highest number that was taken counts.
	dir := t.TempDir()
	st := open(t, dir)
	numbered(t, st, "p", 1, `{"tally":"1"}`)
	numbered(t, st, "p", 2, `{"tally":"2"}`)
	if _, err := numbered(t, st, "p", 3, second); err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the tally", st.Get("tally"), `"after 2"`)
	// What is refused: cases without a number, of a later number, within a case, or with a bad patch.
	for _, bad := range []struct {
		n    uint64
		body string
	}{
		{0, `{"after":{"1":{}}}`},
		{4, `{"after":{"4":{}}}`},
		{4, `{"after":{"x":{}}}`},
		{4, `{"after":{"01":{}}}`},
		{4, `{"after":[]}`},
		{4, `{"after":{"1":null}}`},
		{4, `{"after":{"1":{"after":{}}}}`},
		{4, `{"after":{"1":{"layoutsFrom":3}}}`},
		{4, `{"after":{"1":{},"2":{},"3":{},"5":{},"6":{},"7":{},"8":{},"9":{},"10":{}}}`},
	} {
		var p patch
		json.Unmarshal([]byte(bad.body), &p)
		by := Sender{Origin: "http", Number: bad.n}
		if bad.n > 0 {
			by.Client = "bad"
		}
		if _, err := st.PatchNumbered(by, p); !errors.Is(err, ErrBadPatch) {
			t.Errorf("%s: %v", bad.body, err)
		}
	}
}

// The numbers are kept beside the state, so a store that is started again still refuses a late patch and
// still says what it took.
func TestTheTakenNumbersOutliveTheStore(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	numbered(t, st, "p", 1, `{"tally":"1"}`)
	numbered(t, st, "p", 3, `{"tally":"3"}`)
	st.Close()
	st = open(t, dir)
	if _, err := numbered(t, st, "p", 2, `{"tally":"late"}`); !errors.Is(err, ErrLate) {
		t.Errorf("the late patch after a restart: %v", err)
	}
	taken, err := numbered(t, st, "p", 4, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	tookIs(t, taken, 1, true, true)
	tookIs(t, taken, 2, false, true)
	tookIs(t, taken, 3, true, true)
}

// A process that ends after it wrote the state and before it wrote the numbers leaves a patch that was
// taken and isn't noted. The next store can't tell it from one that never came, and says that it doesn't
// know, of every number between the last it has and the first it sees.
func TestAPatchThatWasTakenAndNotNoted(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	numbered(t, st, "p", 1, `{"tally":"1"}`)
	noted, err := os.ReadFile(filepath.Join(dir, TakenFile))
	if err != nil {
		t.Fatal(err)
	}
	numbered(t, st, "p", 2, `{"tally":"2"}`)
	st.Close()
	if err := os.WriteFile(filepath.Join(dir, TakenFile), noted, 0o644); err != nil {
		t.Fatal(err)
	}
	st = open(t, dir)
	taken, err := numbered(t, st, "p", 3, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	tookIs(t, taken, 1, true, true)
	tookIs(t, taken, 2, false, false)
	tookIs(t, taken, 3, false, true)
	// Later numbers are known again, and a number that is skipped while the store runs wasn't taken.
	numbered(t, st, "p", 4, `{"tally":"4"}`)
	taken, _ = numbered(t, st, "p", 6, `{}`)
	tookIs(t, taken, 2, false, false)
	tookIs(t, taken, 4, true, true)
	tookIs(t, taken, 5, false, true)
	// A file that can't be read is a store that knows nothing yet.
	st.Close()
	os.WriteFile(filepath.Join(dir, TakenFile), []byte(`{"senders":`), 0o644)
	st = open(t, dir)
	taken, err = numbered(t, st, "p", 9, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	tookIs(t, taken, 4, false, false)
}

// The store remembers the last patches of a sender and not all of them, and the senders that sent last.
func TestTheStoreForgetsOldNumbers(t *testing.T) {
	delay(t, time.Hour)
	st := open(t, t.TempDir())
	var taken Taken
	for n := uint64(1); n <= 40; n++ {
		taken, _ = numbered(t, st, "p", n, `{"tally":"`+strings.Repeat("x", int(n))+`"}`)
	}
	tookIs(t, taken, 40, true, true)
	tookIs(t, taken, 9, true, true)
	tookIs(t, taken, 8, false, false)
	if len(taken.Patches) != 32 {
		t.Errorf("%d patches are kept", len(taken.Patches))
	}
	for i := range 300 {
		numbered(t, st, "s"+strings.Repeat("i", i), 1, `{}`)
	}
	if got := st.TakenOf("p"); got.Top != 0 {
		t.Errorf("the oldest sender is still known: %+v", got)
	}
}

// The answer names the layouts whose edit the patch lost, because they had been deleted.
func TestTheAnswerNamesDroppedLayouts(t *testing.T) {
	st, _ := layoutsStore(t)
	st.Update("desktop", func(s *State) { s.Layouts.Delete("B") })
	taken, err := numbered(t, st, "p", 1, `{"layouts":{"A":{"name":"mine"},"B":{"name":"b too"},"C":{"name":"new"}},"layoutsFrom":{"A":[{"name":"a"}],"B":[{"name":"b"}],"C":[null]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := taken.Patches; len(got) != 1 || len(got[0].Dropped) != 1 || got[0].Dropped[0] != "B" {
		t.Errorf("the answer is %+v", taken)
	}
	if layoutText(t, st, "B") != "" || layoutText(t, st, "C") == "" {
		t.Errorf("the layouts are %s", st.Get("layouts"))
	}
}

// A patch of the drawings comes with the revision they were read at. While its file is written the desktop
// app changes a setting, so the patch is made again without the store's lock, and during that the desktop
// app draws. The revision was only checked once, before the patch was made again, and the desktop's
// drawing went without a word. It is checked every time the lock is taken again.
func TestTheRevisionIsCheckedAfterAPatchIsMadeAgain(t *testing.T) {
	delay(t, time.Hour)
	var st *Store
	syncs, again := 0, 0
	setVar(t, &syncFile, func(f *os.File) error {
		if syncs++; syncs == 1 {
			st.Update("desktop", func(s *State) { s.Settings.Bars = ptr(2) })
		}
		return f.Sync()
	})
	setVar(t, &madeAgain, func() {
		if again++; again == 1 {
			st.Update("desktop", func(s *State) { s.Drawings.Set("X", []Drawing{{ID: ptr("x0")}, {ID: ptr("desk")}}) })
		}
	})
	dir := t.TempDir()
	write(t, dir, `{"drawings":{"X":[{"id":"x0"}]},"settings":{"theme":"dark"}}`)
	st = open(t, dir)
	rev, _ := st.Drawings()
	syncs = 0
	err := st.PatchIf("http", patch{"drawings": json.RawMessage(`{"X":[{"id":"x0"},{"id":"page"}]}`)}, rev)
	if again == 0 {
		t.Fatal("the patch wasn't made again")
	}
	if !errors.Is(err, ErrDrawingsChanged) {
		t.Errorf("the patch: %v", err)
	}
	isJSON(t, "the drawings", st.Get("drawings"), `{"X":[{"id":"x0"},{"id":"desk"}]}`)
}

// A copy in "layoutsFrom" can stand for far more than it is: a run of {"same":[0,1]} copies a drawing of
// the layout each time. What it stands for is counted before anything is copied.
func TestACopyThatUnpacksToTooMuchIsRefused(t *testing.T) {
	d := strings.Repeat("x", 50000)
	run := strings.TrimSuffix(strings.Repeat(`{"same":[0,1]},`, 20000), ",")
	body := `{"layouts":{"A":{"drawings":{"X":[{"id":"a","text":"` + d + `"}]}}},"layoutsFrom":{"A":[{"drawings":{"X":[` + run + `]}}]}}`
	var p patch
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	var a, z runtime.MemStats
	runtime.ReadMemStats(&a)
	err := checkPatch(p)
	runtime.ReadMemStats(&z)
	if !errors.Is(err, ErrBadPatch) {
		t.Errorf("a body of %d KB that stands for a gigabyte: %v", len(body)>>10, err)
	}
	if mb := (z.TotalAlloc - a.TotalAlloc) >> 20; mb > 32 {
		t.Errorf("checking it allocated %d MB", mb)
	}
}

// What the copies stand for is counted over the whole patch: every layout's copy, in the body and in every
// body under "after". Each of these copies stands for 15 MB, which one copy may, and there are eight of
// them, in the cases of one patch or beside each other in one body.
func TestCopiesThatUnpackToTooMuchTogetherAreRefused(t *testing.T) {
	d := strings.Repeat("x", 50000)
	run := strings.TrimSuffix(strings.Repeat(`{"same":[0,1]},`, 300), ",")
	layout := `{"drawings":{"X":[{"id":"a","text":"` + d + `"}]}}`
	copied := `[{"drawings":{"X":[` + run + `]}}]`
	one := `"layouts":{"A":` + layout + `},"layoutsFrom":{"A":` + copied + `}`
	var cases, layouts, from []string
	for i := 1; i <= 8; i++ {
		cases = append(cases, `"`+strconv.Itoa(i)+`":{`+one+`}`)
		layouts = append(layouts, `"L`+strconv.Itoa(i)+`":`+layout)
		from = append(from, `"L`+strconv.Itoa(i)+`":`+copied)
	}
	for what, body := range map[string]string{
		"one copy":      `{` + one + `}`,
		"eight cases":   `{"tally":"a","after":{` + strings.Join(cases, ",") + `}}`,
		"eight layouts": `{"layouts":{` + strings.Join(layouts, ",") + `},"layoutsFrom":{` + strings.Join(from, ",") + `}}`,
	} {
		var p patch
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		var a, z runtime.MemStats
		runtime.ReadMemStats(&a)
		err := checkCases(Sender{Client: "p", Number: 9}, p)
		runtime.ReadMemStats(&z)
		mb := (z.TotalAlloc - a.TotalAlloc) >> 20
		if what == "one copy" {
			if err != nil {
				t.Errorf("%s, of 15 MB: %v", what, err)
			}
			continue
		}
		if !errors.Is(err, ErrBadPatch) {
			t.Errorf("%s: a body of %d KB that stands for 120 MB: %v", what, len(body)>>10, err)
		}
		if mb > 64 {
			t.Errorf("%s: checking it allocated %d MB", what, mb)
		}
	}
}

// A patch that brings a state without layouts its first ones makes the store keep the charts it had as a
// layout of its own. The answer names it, since its sender gets no event for a change of its own.
func TestTheAnswerNamesLayoutsThatTheStoreMade(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"layout":"1","panes":[{"symbol":"OLD"}],"active":0,"layoutId":"gone","layouts":{}}`)
	st := open(t, dir)
	taken, err := numbered(t, st, "p", 1, `{"layouts":{"N":{"name":"new"}},"layoutsFrom":{"N":[null]}}`)
	if err != nil {
		t.Fatal(err)
	}
	made := taken.Patches[0].Made
	if len(made) != 1 || made[0] == "N" || !strings.Contains(layoutText(t, st, made[0]), `"OLD"`) {
		t.Errorf("the answer is %+v, the layouts %s", taken, st.Get("layouts"))
	}
	taken, _ = numbered(t, st, "p", 2, `{"layouts":{"M":{"name":"more"}},"layoutsFrom":{"M":[null]}}`)
	if len(taken.Patches[1].Made) != 0 {
		t.Errorf("the second answer is %+v", taken)
	}
}

// The file with the numbers is its owner's alone, as the state is: it has the ids of the pages.
func TestTheTakenNumbersAreTheirOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no such bits")
	}
	delay(t, time.Hour)
	dir := t.TempDir()
	st := open(t, dir)
	numbered(t, st, "p", 1, `{"tally":"1"}`)
	st.Close()
	for _, name := range []string{File, TakenFile} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", name, info.Mode().Perm(), err)
		}
	}
}

// The file with the numbers is on the disk before a numbered patch is answered, as the state is, and so is
// the folder that has both names: after a power cut the numbers aren't older than the state they are of.
func TestTheTakenNumbersAreSynced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a folder can't be synced there")
	}
	delay(t, time.Hour)
	dir := t.TempDir()
	st := open(t, dir)
	var synced []string
	setVar(t, &syncFile, func(f *os.File) error {
		name := filepath.Base(f.Name())
		if info, err := f.Stat(); err == nil && info.IsDir() {
			name = "the folder"
		} else if strings.HasSuffix(name, ".tmp") {
			name = strings.SplitN(name, ".", 2)[0] + "." + strings.Split(name, ".")[1]
		}
		synced = append(synced, name)
		return f.Sync()
	})
	if _, err := numbered(t, st, "p", 1, `{"tally":"1"}`); err != nil {
		t.Fatal(err)
	}
	if want := []string{"state.json", "state.taken", "the folder"}; !slices.Equal(synced, want) {
		t.Errorf("a numbered patch synced %q; want %q", synced, want)
	}
	// A folder that can't be synced, as on some network drives, is no reason to refuse or to shout.
	setVar(t, &syncFile, func(f *os.File) error {
		if info, err := f.Stat(); err == nil && info.IsDir() {
			return syscall.EINVAL
		}
		return f.Sync()
	})
	if taken, err := numbered(t, st, "p", 2, `{"tally":"2"}`); err != nil || len(taken.Patches) != 2 {
		t.Errorf("with a folder that can't be synced: %+v, %v", taken, err)
	}
	// Any other failure of the folder's sync is said as what it is: the file was written.
	setVar(t, &syncFile, func(f *os.File) error {
		if info, err := f.Stat(); err == nil && info.IsDir() {
			return syscall.EIO
		}
		return f.Sync()
	})
	var said bytes.Buffer
	log.SetOutput(&said)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	taken, err := numbered(t, st, "p", 3, `{"tally":"3"}`)
	log.SetOutput(os.Stderr)
	if err != nil || len(taken.Patches) != 3 {
		t.Errorf("with a folder whose sync fails: %+v, %v", taken, err)
	}
	if got := said.String(); !strings.Contains(got, "couldn't sync the folder of "+TakenFile) || strings.Contains(got, "couldn't write") {
		t.Errorf("the log says %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, TakenFile)); err != nil {
		t.Errorf("the file with the numbers: %v", err)
	}
}

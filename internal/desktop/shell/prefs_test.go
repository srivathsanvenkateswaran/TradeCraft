package shell

import (
	"encoding/json"
	"errors"
	"image"
	"strings"
	"testing"
	"time"
)

// Keys this build doesn't know, and known keys with values that don't fit, are written back as they were.
func TestPrefsRoundTrip(t *testing.T) {
	in := `{"window":{"w":1000,"h":600,"mode":"maximized"},"zoom":{"a":[1,2]},"sideW":"wide","sideOpen":true,"z":null}`
	var p Prefs
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	if p.Window.W != 1000 || p.Window.H != 600 || p.Window.Mode != "maximized" || p.SideW != 0 || p.SideOpen == nil || !*p.SideOpen {
		t.Fatalf("read %+v", p)
	}
	if len(p.Extra) != 3 || string(p.Extra["sideW"]) != `"wide"` {
		t.Fatalf("extra %v", p.Extra)
	}
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(t, out, in) {
		t.Errorf("wrote %s, want %s", out, in)
	}

	// A known key that is set replaces the odd value kept for it.
	p.SideW = 320
	out, _ = json.Marshal(p)
	if !sameJSON(t, out, `{"window":{"w":1000,"h":600,"mode":"maximized"},"zoom":{"a":[1,2]},"sideW":320,"sideOpen":true,"z":null}`) {
		t.Errorf("wrote %s", out)
	}

	// The window's own unknown keys, and its keys with odd values, are kept too.
	in = `{"window":{"w":"wide","h":600,"mode":"windowed","x":12,"display":{"id":2}}}`
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	if p.Window.W != 0 || p.Window.H != 600 || len(p.Window.Extra) != 3 {
		t.Fatalf("read the window as %+v", p.Window)
	}
	out, _ = json.Marshal(p)
	if !sameJSON(t, out, in) {
		t.Errorf("wrote %s, want %s", out, in)
	}
	p.Window.W = 1100
	out, _ = json.Marshal(p)
	if !sameJSON(t, out, `{"window":{"w":1100,"h":600,"mode":"windowed","x":12,"display":{"id":2}}}`) {
		t.Errorf("wrote %s", out)
	}
	// A window that isn't an object is kept as it was.
	in = `{"window":[1,2]}`
	if err := json.Unmarshal([]byte(in), &p); err != nil || p.Window.H != 0 {
		t.Fatalf("read %+v, %v", p, err)
	}
	if out, _ = json.Marshal(p); !sameJSON(t, out, in) {
		t.Errorf("wrote %s", out)
	}

	// Nothing set is an empty object.
	out, _ = json.Marshal(Prefs{})
	if string(out) != "{}" {
		t.Errorf("empty prefs are %s", out)
	}
	if err := json.Unmarshal([]byte(`[1]`), &p); err == nil {
		t.Error("an array read as prefs")
	}
}

// The shell keeps unknown keys through a load and a save, and a store that has nothing gives no size and
// is written only when there is something to write.
func TestPrefsThroughTheShell(t *testing.T) {
	prefs := &memPrefs{b: []byte(`{"window":{"w":1000,"h":600,"mode":"windowed"},"zoom":{"a":1},"sideW":320}`)}
	ts := openTestShell(t, "", prefs, image.Pt(1280, 800), 1)
	ts.SetWindow(image.Pt(1200, 750), "windowed")
	ts.Close()
	b, _ := prefs.saved()
	if !sameJSON(t, b, `{"window":{"w":1200,"h":750,"mode":"windowed"},"zoom":{"a":1},"sideW":320}`) {
		t.Errorf("saved %s", b)
	}

	empty := &memPrefs{}
	ts = openTestShell(t, "", empty, image.Pt(1280, 800), 1)
	if _, _, ok := ts.WindowSize(); ok {
		t.Error("an empty store has a window size")
	}
	ts.Close()
	if _, saves := empty.saved(); saves != 0 {
		t.Errorf("%d saves with nothing changed", saves)
	}

	// Preferences that aren't JSON are logged and ignored.
	logged := quiet(t)
	bad := &memPrefs{b: []byte(`{"window":`)}
	ts = openTestShell(t, "", bad, image.Pt(1280, 800), 1)
	if _, _, ok := ts.WindowSize(); ok {
		t.Error("broken preferences have a window size")
	}
	if len(*logged) != 1 || !strings.Contains((*logged)[0], "preferences") {
		t.Errorf("logged %q", *logged)
	}
}

// Changes are saved once, a pause after the last one, on another goroutine.
func TestPrefsAreSavedAfterAPause(t *testing.T) {
	old := prefsDelay
	prefsDelay = 50 * time.Millisecond
	t.Cleanup(func() { prefsDelay = old })
	prefs := &memPrefs{}
	ts := openTestShell(t, "", prefs, image.Pt(1280, 800), 1)
	for w := 1000; w < 1010; w++ {
		ts.SetWindow(image.Pt(w, 700), "windowed")
	}
	ts.SetWindow(image.Pt(1009, 700), "windowed") // no change
	if _, saves := prefs.saved(); saves != 0 {
		t.Fatalf("%d saves before the pause", saves)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if b, saves := prefs.saved(); saves > 0 {
			if saves != 1 || !sameJSON(t, b, `{"window":{"w":1009,"h":700,"mode":"windowed"}}`) {
				t.Fatalf("%d saves, the last %s", saves, b)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("nothing was saved")
		}
		time.Sleep(5 * time.Millisecond)
	}
	ts.Close() // nothing left to save
	if _, saves := prefs.saved(); saves != 1 {
		t.Errorf("%d saves after Close", saves)
	}
}

// A save that fails is tried again at the next change or at Close.
func TestPrefsSaveFailureIsRetried(t *testing.T) {
	logged := quiet(t)
	prefs := &memPrefs{err: errors.New("disk full")}
	ts := openTestShell(t, "", prefs, image.Pt(1280, 800), 1)
	ts.SetWindow(image.Pt(900, 600), "windowed")
	ts.prefs.flush(false)
	prefs.mu.Lock()
	prefs.err = nil
	prefs.mu.Unlock()
	ts.Close()
	if b, saves := prefs.saved(); saves != 2 || !sameJSON(t, b, `{"window":{"w":900,"h":600,"mode":"windowed"}}`) {
		t.Errorf("%d saves, the last %s", saves, b)
	}
	if len(*logged) != 1 || !strings.Contains((*logged)[0], "disk full") {
		t.Errorf("logged %q", *logged)
	}
}

func sameJSON(t *testing.T, got []byte, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("%s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// After close a flush that was waiting for the lock, as the timer's can be, saves nothing.
func TestNoSaveAfterClose(t *testing.T) {
	prefs := &memPrefs{}
	k := openPrefs(prefs)
	k.change(func(p *Prefs) bool { p.SideW = 300; return true })
	k.close()
	if _, saves := prefs.saved(); saves != 1 {
		t.Fatalf("%d saves at close", saves)
	}
	k.mu.Lock()
	k.dirty = true // as if a change had come in just before close
	k.mu.Unlock()
	k.flush(false)
	k.change(func(p *Prefs) bool { p.SideW = 400; return true })
	if _, saves := prefs.saved(); saves != 1 {
		t.Errorf("%d saves after close", saves)
	}
}

// badPrefs is a memPrefs that keeps a copy of what can't be read, as the desktop's file does.
type badPrefs struct {
	memPrefs
	loadErr, keepErr error
	kept             []string
}

func (b *badPrefs) Load() ([]byte, error) {
	if b.loadErr != nil {
		return nil, b.loadErr
	}
	return b.memPrefs.Load()
}

func (b *badPrefs) KeepBad(old []byte) error {
	if b.keepErr != nil {
		return b.keepErr
	}
	if _, saves := b.saved(); saves != 0 {
		return errors.New("the copy comes after the save")
	}
	b.kept = append(b.kept, string(old))
	return nil
}

// Preferences that don't parse are kept as they were before anything is written over them, once; while the copy
// can't be made nothing is written.
func TestUnreadablePrefsAreKeptBeforeTheFirstSave(t *testing.T) {
	quiet(t)
	const bad = `{"sideW":400,}`
	prefs := &badPrefs{memPrefs: memPrefs{b: []byte(bad)}, keepErr: errors.New("the disk is full")}
	k := openPrefs(prefs)
	set := func(w int) { k.change(func(p *Prefs) bool { p.SideW = w; return true }) }
	set(300)
	k.flush(false)
	if b, saves := prefs.saved(); saves != 0 || string(b) != bad {
		t.Fatalf("without a copy %d saves left %s", saves, b)
	}
	prefs.keepErr = nil
	k.flush(false)
	set(310)
	k.close()
	b, saves := prefs.saved()
	if len(prefs.kept) != 1 || prefs.kept[0] != bad || saves != 2 || !strings.Contains(string(b), `310`) {
		t.Errorf("kept %q, then %d saves and %s", prefs.kept, saves, b)
	}
}

// Preferences that couldn't be read at all are never written over: what they hold isn't known.
func TestPrefsThatCouldntBeReadAreNotSaved(t *testing.T) {
	quiet(t)
	prefs := &badPrefs{memPrefs: memPrefs{b: []byte(`{"sideW":400}`)}, loadErr: errors.New("input/output error")}
	k := openPrefs(prefs)
	k.change(func(p *Prefs) bool { p.SideW = 300; return true })
	if k.flush(false) == nil {
		t.Error("a flush says that it saved")
	}
	k.close()
	if b, saves := prefs.saved(); saves != 0 || len(prefs.kept) != 0 {
		t.Errorf("%d saves left %s, kept %q", saves, b, prefs.kept)
	}
}

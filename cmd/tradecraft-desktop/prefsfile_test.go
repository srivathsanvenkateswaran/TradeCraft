package main

import (
	"image"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/shell"
)

var _ shell.PrefsStore = prefsFile{}

func TestPrefsFile(t *testing.T) {
	dir := t.TempDir()
	f := prefsFile{dir: dir}
	b, err := f.Load()
	if b != nil || err != nil {
		t.Fatalf("no file: %q, %v", b, err)
	}
	for _, s := range []string{`{"window":{"w":1100}}`, `{}`} {
		if err := f.Save([]byte(s)); err != nil {
			t.Fatal(err)
		}
		if b, err := f.Load(); string(b) != s || err != nil {
			t.Fatalf("read %q, %v after saving %q", b, err, s)
		}
	}
	names, _ := os.ReadDir(dir)
	if len(names) != 1 || names[0].Name() != "desktop.json" {
		t.Errorf("the folder has %v", names)
	}
	// A folder that isn't there is an error, and leaves nothing behind.
	gone := prefsFile{dir: filepath.Join(dir, "gone")}
	if err := gone.Save([]byte(`{}`)); err == nil {
		t.Error("no error saving into a folder that doesn't exist")
	}
	if _, err := os.Stat(gone.dir); !os.IsNotExist(err) {
		t.Errorf("the folder exists: %v", err)
	}
}

// desktop.json can be read by the user's other accounts and tools, as state.json can, though os.CreateTemp
// makes its temp file for the owner alone.
func TestPrefsFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows files have no Unix modes")
	}
	dir := t.TempDir()
	if err := (prefsFile{dir: dir}).Save([]byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, prefsName))
	if err != nil {
		t.Fatal(err)
	}
	if m := fi.Mode().Perm(); m != 0o600 {
		t.Errorf("desktop.json has mode %v, want -rw-------", m)
	}
}

// A desktop.json that doesn't parse is in desktop.json.bad-<time> before the first change is saved over it.
func TestAnUnreadablePrefsFileIsKept(t *testing.T) {
	dir := t.TempDir()
	const bad = `{"sideW":400,"windows":[{"tabs":[{"layout":"A"}]}],}`
	if err := os.WriteFile(filepath.Join(dir, prefsName), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	p := shell.OpenSharedPrefs(prefsFile{dir: dir})
	kept := func() []string {
		names, err := filepath.Glob(filepath.Join(dir, prefsName+".bad-*"))
		if err != nil {
			t.Fatal(err)
		}
		return names
	}
	if n := kept(); len(n) != 0 {
		t.Errorf("a launch alone made %v", n)
	}
	p.Change(func(p *shell.Prefs) bool { p.SideW = 300; return true })
	p.Close()
	names := kept()
	if len(names) != 1 {
		t.Fatalf("the copies are %v", names)
	}
	if b, err := os.ReadFile(names[0]); string(b) != bad || err != nil {
		t.Errorf("the copy is %q, %v", b, err)
	}
	if fi, err := os.Stat(names[0]); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the copy's mode is %v, %v: it can hold a proxy password", fi.Mode(), err)
	}
	if b, _ := (prefsFile{dir: dir}).Load(); string(b) != `{"sideW":300}` {
		t.Errorf("desktop.json is %s", b)
	}
}

// Two copies in one second have a name each.
func TestKeepBadTakesAFreeName(t *testing.T) {
	f := prefsFile{dir: t.TempDir()}
	for _, s := range []string{"one", "two"} {
		if err := f.KeepBad([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if names, _ := filepath.Glob(filepath.Join(f.dir, prefsName+".bad-*")); len(names) != 2 {
		t.Errorf("the copies are %v", names)
	}
}

// A desktop.json that can't be read, or that doesn't parse, is said once on screen at launch, with what becomes
// of the changes or of the file. One that is fine, or isn't there yet, is not.
func TestAnUnreadablePrefsFileIsSaidAtLaunch(t *testing.T) {
	const unread, unparsed = "desktop.json can't be read", "desktop.json couldn't be read"
	for name, c := range map[string]struct {
		lay  func(t *testing.T, path string)
		want string
	}{
		"can't be read": {func(t *testing.T, path string) {
			if err := os.Mkdir(path, 0o700); err != nil { // a folder can't be read as a file, on any system
				t.Fatal(err)
			}
		}, unread},
		"doesn't parse": {func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte(`{"sideW":400,}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, unparsed},
		"is fine": {func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte(`{"sideW":400}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ""},
		"isn't there": {func(*testing.T, string) {}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			home := tempHome(t)
			c.lay(t, filepath.Join(home.DataDir, prefsName))
			d, err := launch(home, 0, offlineData{}, func() {})
			if err != nil {
				t.Fatal(err)
			}
			defer d.close()
			w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
			w.Frame()
			w.Frame()
			said := map[string]int{}
			for _, x := range w.Texts() {
				for _, s := range []string{unread, unparsed} {
					if strings.Contains(x.Text, s) {
						said[s]++
					}
				}
			}
			want := map[string]int{}
			if c.want != "" {
				want[c.want] = 1
			}
			if !maps.Equal(said, want) {
				t.Errorf("the window says %v, want %v: %v", said, want, w.Texts())
			}
		})
	}
}

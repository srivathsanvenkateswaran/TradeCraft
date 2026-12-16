package importhome

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/paths"
)

// The CLI writes into the installed home before the desktop has ever run: an alert, a custom indicator, a key.
// None of it is written over by an import.
func TestNothingTheHomeHoldsIsWrittenOver(t *testing.T) {
	for _, own := range [][]string{
		{"data", "alerts.json"},
		{"custom", "mine.js"},
		{"data", "imports", "MINE.csv"},
	} {
		t.Run(strings.Join(own, "/"), func(t *testing.T) {
			root, to := earlier(t), installed(t)
			write(t, "the new home's own", append([]string{to.Root}, own...)...)
			if _, err := Import(root, to, now, fileKeys); !errors.Is(err, ErrHasState) {
				t.Fatalf("Import into a home with its own %s: %v", own, err)
			}
			if b, _ := os.ReadFile(filepath.Join(append([]string{to.Root}, own...)...)); string(b) != "the new home's own" {
				t.Errorf("the home's %s is now %q", own, b)
			}
			for _, f := range []string{"state.json", "desktop.json", FromFile} {
				if _, err := os.Stat(filepath.Join(to.DataDir, f)); err == nil {
					t.Errorf("data/%s was written into a home that was refused", f)
				}
			}
		})
	}
}

func TestAKeyTheHomeHasIsKept(t *testing.T) {
	root, to := earlier(t), installed(t)
	os.Remove(filepath.Join(root, "data", "secrets.json"))
	src := paths.Home{Root: root, DataDir: filepath.Join(root, "data")}
	k, _ := fileKeys(src)
	if err := k.Set("finnhub", map[string]string{"key": "the-earlier-folders-key-1"}); err != nil {
		t.Fatal(err)
	}
	if err := k.Set("tiingo", map[string]string{"key": "the-earlier-folders-key-2"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	if err := to.Ensure(); err != nil {
		t.Fatal(err)
	}
	nk, _ := fileKeys(to)
	if err := nk.Set("finnhub", map[string]string{"key": "the-new-homes-own-key-01"}); err != nil {
		t.Fatal(err)
	}
	nk.Close()
	r, err := Import(root, to, now, fileKeys)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Keys, []string{"tiingo"}) || !slices.Equal(r.KeysKept, []string{"finnhub"}) || len(r.KeysToEnter) != 0 {
		t.Errorf("keys %v, kept %v, to enter %v", r.Keys, r.KeysKept, r.KeysToEnter)
	}
	nk, _ = fileKeys(to)
	if v, _, _ := nk.Get("finnhub", "key"); v != "the-new-homes-own-key-01" {
		t.Errorf("the home's own finnhub key is now %q", v)
	}
	if v, _, _ := nk.Get("tiingo", "key"); v != "the-earlier-folders-key-2" {
		t.Errorf("tiingo's key is %q", v)
	}
}

// An import that stopped before state.json (a crash, a power cut) is taken up again from the same folder, but
// not from another one.
func TestAnUnfinishedImportIsTakenUpAgain(t *testing.T) {
	root, to := earlier(t), installed(t)
	if _, err := Import(root, to, now, fileKeys); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(to.DataDir, "state.json")) // as an import that stopped before its last file leaves it
	other := earlier(t)
	if _, err := Import(other, to, now, fileKeys); !errors.Is(err, ErrHasState) {
		t.Errorf("another folder imported over an unfinished import: %v", err)
	}
	r, err := Import(root, to, now, fileKeys)
	if err != nil {
		t.Fatalf("the same folder again: %v", err)
	}
	if !slices.Contains(r.Files, "data/state.json") {
		t.Errorf("files %v", r.Files)
	}
	if _, err := os.Stat(filepath.Join(to.DataDir, "state.json")); err != nil {
		t.Error(err)
	}
}

// A file that can't be read part way through: what was copied and the keys that were stored are taken away
// again, and a second try, once the file reads, imports everything.
func TestAFailedImportTakesBackWhatItCopied(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file's mode doesn't stop its owner reading it here")
	}
	root, to := earlier(t), installed(t)
	os.Remove(filepath.Join(root, "data", "secrets.json"))
	src := paths.Home{Root: root, DataDir: filepath.Join(root, "data")}
	k, _ := fileKeys(src)
	if err := k.Set("finnhub", map[string]string{"key": "abcdefghijklmnopqrstuvwx"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	bad := filepath.Join(root, "data", "zz-unreadable.json")
	write(t, `{"z":1}`, bad)
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(bad, 0o600)
	_, err := Import(root, to, now, fileKeys)
	if err == nil || !strings.Contains(err.Error(), "zz-unreadable.json") {
		t.Fatalf("the import's error: %v", err)
	}
	var left []string
	filepath.WalkDir(to.Root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != "secrets.json" {
			rel, _ := filepath.Rel(to.Root, p)
			left = append(left, filepath.ToSlash(rel))
		}
		return nil
	})
	if len(left) != 0 {
		t.Errorf("a failed import left %v", left)
	}
	nk, _ := fileKeys(to)
	if p := nk.Providers(); len(p) != 0 {
		t.Errorf("a failed import left the keys of %v", p)
	}
	os.Chmod(bad, 0o600)
	r, err := Import(root, to, now, fileKeys)
	if err != nil {
		t.Fatalf("the second try: %v", err)
	}
	if !slices.Equal(r.Keys, []string{"finnhub"}) || !slices.Contains(r.Files, "data/zz-unreadable.json") {
		t.Errorf("the second try: keys %v, files %v", r.Keys, r.Files)
	}
}

// A secrets.json that can't be read isn't an import whose keys all came along.
func TestAnUnreadableSecretsFileIsReported(t *testing.T) {
	root, to := earlier(t), installed(t)
	write(t, "not the JSON TradeCraft writes", root, "data", "secrets.json")
	r, err := Import(root, to, now, fileKeys)
	if err != nil {
		t.Fatal(err)
	}
	if r.KeysUnread == nil {
		t.Errorf("the report says nothing of the keys: %+v", r)
	}
	if strings.Contains(r.KeysUnread.Error(), "TradeCraft writes\"") || strings.Contains(r.KeysUnread.Error(), "not the JSON") {
		t.Errorf("the reason quotes the file: %v", r.KeysUnread)
	}
}

// data/imports holds what TradeCraft's own imports allow, and no more is copied.
func TestImportsOverTheCapAreRefused(t *testing.T) {
	root, to := earlier(t), installed(t)
	defer func(n int, b int64) { maxImportFiles, maxImportBytes = n, b }(maxImportFiles, maxImportBytes)
	maxImportFiles, maxImportBytes = 1, 1<<20
	write(t, "a", root, "data", "imports", "A.csv") // and MINE.csv: two files
	if _, err := Import(root, to, now, fileKeys); err == nil || !strings.Contains(err.Error(), "imports") {
		t.Fatalf("an imports folder over the cap: %v", err)
	}
	if _, err := os.Stat(filepath.Join(to.DataDir, FromFile)); err == nil {
		t.Error("a refused import left its note")
	}
	maxImportFiles, maxImportBytes = 10, 10
	os.Remove(filepath.Join(root, "data", "imports", "A.csv"))
	write(t, strings.Repeat("x", 11), root, "data", "imports", "BIG.csv")
	if _, err := Import(root, to, now, fileKeys); err == nil {
		t.Fatal("an imports folder over the size cap was copied")
	}
}

// A link in the earlier folder isn't followed: in data/, in data/imports, in place of data/imports, or in custom/.
func TestLinksAreNotFollowed(t *testing.T) {
	for _, imports := range []bool{false, true} {
		root, to := earlier(t), installed(t)
		outside := t.TempDir()
		write(t, `{"secret":"outside"}`, outside, "o.json")
		write(t, "x", outside, "OUT.csv")
		links := [][2]string{
			{filepath.Join(outside, "o.json"), filepath.Join(root, "data", "link.json")},
			{filepath.Join(outside, "o.json"), filepath.Join(root, "custom", "l.js")},
			{filepath.Join(outside, "OUT.csv"), filepath.Join(root, "data", "imports", "LINK.csv")},
		}
		if imports {
			os.RemoveAll(filepath.Join(root, "data", "imports"))
			links = [][2]string{{outside, filepath.Join(root, "data", "imports")}}
		}
		for _, l := range links {
			if err := os.Symlink(l[0], l[1]); err != nil {
				t.Skip("no links here:", err)
			}
		}
		r, err := Import(root, to, now, fileKeys)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range r.Files {
			if strings.Contains(f, "link") || strings.Contains(f, "l.js") || strings.Contains(f, "LINK") || strings.Contains(f, "OUT") {
				t.Errorf("a link was followed: %s", f)
			}
		}
	}
}

// A second try of an unfinished import that fails too takes away what both copied, so the folder can be
// imported into again from anywhere.
func TestAFailedRetryTakesBackTheFirstTriesFiles(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file's mode doesn't stop its owner reading it here")
	}
	root, to := earlier(t), installed(t)
	if _, err := Import(root, to, now, fileKeys); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(to.DataDir, "state.json")) // the first try stopped before its last file
	bad := filepath.Join(root, "data", "zz-unreadable.json")
	write(t, `{"z":1}`, bad)
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(bad, 0o600)
	if _, err := Import(root, to, now, fileKeys); err == nil {
		t.Fatal("the retry didn't fail")
	}
	var left []string
	filepath.WalkDir(to.Root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			left = append(left, d.Name())
		}
		return nil
	})
	if len(left) != 0 {
		t.Errorf("a failed retry left %v", left)
	}
	os.Chmod(bad, 0o600)
	if _, err := Import(earlier(t), to, now, fileKeys); err != nil {
		t.Errorf("another folder into the emptied home: %v", err)
	}
}

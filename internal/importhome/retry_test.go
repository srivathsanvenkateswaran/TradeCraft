package importhome

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/keys"
	"tradecraft/internal/paths"
)

// crashedAfterMarker is a home as a first try leaves it that stopped right after its note: force-quit while the
// keychain asked, or the power went.
func crashedAfterMarker(t *testing.T, root string, to paths.Home) {
	t.Helper()
	if err := to.Ensure(); err != nil {
		t.Fatal(err)
	}
	write(t, root+"\n2026-12-16T09:30:00Z\n", to.DataDir, FromFile)
}

// unreadable adds a file to root's data folder that the import can't read, so that it fails part way.
func unreadable(t *testing.T, root string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file's mode doesn't stop its owner reading it here")
	}
	bad := filepath.Join(root, "data", "zz-unreadable.json")
	write(t, `{"z":1}`, bad)
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(bad, 0o600) })
}

// The CLI adds an alert into the installed home after the first try stopped: a retry of the same folder doesn't
// take that alerts.json for the first try's, and refuses before it copies anything.
func TestARetryLeavesWhatTheCLIWroteAfterACrash(t *testing.T) {
	root, to := earlier(t), installed(t)
	crashedAfterMarker(t, root, to)
	write(t, `[{"id":"cli-made"}]`, to.DataDir, "alerts.json")
	if _, err := Import(root, to, now, fileKeys); !errors.Is(err, ErrHasState) {
		t.Errorf("the retry: %v, want ErrHasState", err)
	}
	if b, _ := os.ReadFile(filepath.Join(to.DataDir, "alerts.json")); string(b) != `[{"id":"cli-made"}]` {
		t.Errorf("the CLI's alerts.json is now %q", b)
	}
	for _, f := range []string{"state.json", "desktop.json", "usage.json"} {
		if _, err := os.Stat(filepath.Join(to.DataDir, f)); err == nil {
			t.Errorf("a refused retry copied data/%s", f)
		}
	}
}

// The same, with a retry that would fail part way: the CLI's file is neither written over nor taken away.
func TestAFailedRetryLeavesWhatTheCLIWrote(t *testing.T) {
	root, to := earlier(t), installed(t)
	unreadable(t, root)
	crashedAfterMarker(t, root, to)
	write(t, `[{"id":"cli-made"}]`, to.DataDir, "alerts.json")
	_, err := Import(root, to, now, fileKeys)
	if !errors.Is(err, ErrHasState) {
		t.Errorf("the retry: %v, want ErrHasState", err)
	}
	if b, rerr := os.ReadFile(filepath.Join(to.DataDir, "alerts.json")); rerr != nil || string(b) != `[{"id":"cli-made"}]` {
		t.Errorf("the CLI's alerts.json: %q, %v", b, rerr)
	}
}

// The earlier folder changed between the tries: what the first try copied no longer matches, so the retry is
// refused and the first try's files stay as they are.
func TestARetryAfterTheSourceChangedIsRefused(t *testing.T) {
	root, to := earlier(t), installed(t)
	if _, err := Import(root, to, now, fileKeys); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(to.DataDir, "state.json")) // the first try stopped before its last file
	write(t, `[{"id":"newer"}]`, root, "data", "alerts.json")
	if _, err := Import(root, to, now, fileKeys); !errors.Is(err, ErrHasState) {
		t.Errorf("the retry: %v, want ErrHasState", err)
	}
	if b, _ := os.ReadFile(filepath.Join(to.DataDir, "alerts.json")); string(b) != `[]` {
		t.Errorf("the first try's alerts.json is now %q", b)
	}
}

// keyIn stores a key in a home's secrets.json.
func keyIn(t *testing.T, h paths.Home, provider, value string) {
	t.Helper()
	k, err := fileKeys(h)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Set(provider, map[string]string{"key": value}); err != nil {
		t.Fatal(err)
	}
	k.Close()
}

// earlierWithKey is earlier with finnhub's key in its secrets.json.
func earlierWithKey(t *testing.T) (string, paths.Home) {
	t.Helper()
	root := earlier(t)
	os.Remove(filepath.Join(root, "data", "secrets.json"))
	src := paths.Home{Root: root, DataDir: filepath.Join(root, "data")}
	keyIn(t, src, "finnhub", "abcdefghijklmnopqrstuvwx")
	return root, src
}

// A first try stored finnhub's key and stopped. Its note says so, and the retry tells that key from one the home
// had: it is the import's, not one kept, and a retry that fails takes it away with the rest.
func TestAKeyACrashedTryStoredIsTheImports(t *testing.T) {
	root, _ := earlierWithKey(t)
	to := installed(t)
	unreadable(t, root)
	if err := to.Ensure(); err != nil {
		t.Fatal(err)
	}
	write(t, root+"\n2026-12-16T09:30:00Z\n"+keyLine+"finnhub\n", to.DataDir, FromFile)
	keyIn(t, to, "finnhub", "abcdefghijklmnopqrstuvwx")
	r, err := Import(root, to, now, fileKeys)
	if err == nil {
		t.Fatal("the retry didn't fail")
	}
	if len(r.KeysKept) != 0 {
		t.Errorf("the crashed try's key is reported as kept: %v", r.KeysKept)
	}
	nk, _ := fileKeys(to)
	if p := nk.Providers(); len(p) != 0 {
		t.Errorf("a failed retry left the keys of %v", p)
	}
	if _, err := os.Stat(filepath.Join(to.DataDir, FromFile)); err == nil {
		t.Error("a failed retry that took everything back left its note")
	}
	// Once the file reads, the retry brings the key, and doesn't call it kept.
	os.Chmod(filepath.Join(root, "data", "zz-unreadable.json"), 0o600)
	write(t, root+"\n2026-12-16T09:30:00Z\n"+keyLine+"finnhub\n", to.DataDir, FromFile)
	keyIn(t, to, "finnhub", "abcdefghijklmnopqrstuvwx")
	r, err = Import(root, to, now, fileKeys)
	if err != nil || !slices.Equal(r.Keys, []string{"finnhub"}) || len(r.KeysKept) != 0 {
		t.Errorf("the retry: %v, keys %v, kept %v", err, r.Keys, r.KeysKept)
	}
	// An import's note names the keys it stored, as a crash would leave it.
	if b, _ := os.ReadFile(filepath.Join(to.DataDir, FromFile)); !strings.HasSuffix(string(b), "\n"+keyLine+"finnhub\n") {
		t.Errorf("the note is %q", b)
	}
}

// A key the note names but that the home holds with another value was given after the crash (the CLI's keys
// set): it is kept, and never taken away.
func TestAKeyChangedAfterTheCrashIsKept(t *testing.T) {
	root, _ := earlierWithKey(t)
	to := installed(t)
	unreadable(t, root)
	if err := to.Ensure(); err != nil {
		t.Fatal(err)
	}
	write(t, root+"\n2026-12-16T09:30:00Z\n"+keyLine+"finnhub\n", to.DataDir, FromFile)
	keyIn(t, to, "finnhub", "the-new-homes-own-key-01")
	r, err := Import(root, to, now, fileKeys)
	if err == nil {
		t.Fatal("the retry didn't fail")
	}
	if !slices.Equal(r.KeysKept, []string{"finnhub"}) {
		t.Errorf("kept %v", r.KeysKept)
	}
	nk, _ := fileKeys(to)
	if v, _, _ := nk.Get("finnhub", "key"); v != "the-new-homes-own-key-01" {
		t.Errorf("the home's own finnhub key is now %q", v)
	}
}

// The CLI's keys set lands between the import's look at the new home's keys and its store: the CLI's key stays,
// is reported as kept, and isn't taken away when the import fails.
func TestAKeySetDuringTheImportIsKept(t *testing.T) {
	root, _ := earlierWithKey(t)
	to := installed(t)
	unreadable(t, root)
	set := false
	open := func(h paths.Home) (*keys.Keys, error) {
		k, err := fileKeys(h)
		if !set {
			set = true
			keyIn(t, h, "finnhub", "the-clis-key-set-meanwhile") // after the new home's keys were read
		}
		return k, err
	}
	r, err := Import(root, to, now, open)
	if err == nil {
		t.Fatal("the import didn't fail")
	}
	if !slices.Equal(r.KeysKept, []string{"finnhub"}) {
		t.Errorf("kept %v", r.KeysKept)
	}
	nk, _ := fileKeys(to)
	if v, _, _ := nk.Get("finnhub", "key"); v != "the-clis-key-set-meanwhile" {
		t.Errorf("the CLI's finnhub key is now %q", v)
	}
}

// A first try that stopped in the middle of a file leaves its temporary file: the retry takes it away.
func TestARetryRemovesTheTemporaryFiles(t *testing.T) {
	root, to := earlier(t), installed(t)
	crashedAfterMarker(t, root, to)
	write(t, "half", to.DataDir, "alerts.json.importing")
	write(t, "half", to.DataDir, "imports", "MINE.csv.importing")
	write(t, "half", to.CustomDir, "gone.js.importing") // a file the earlier folder no longer has
	if _, err := Import(root, to, now, fileKeys); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"data/alerts.json.importing", "data/imports/MINE.csv.importing", "custom/gone.js.importing"} {
		if _, err := os.Stat(filepath.Join(to.Root, f)); err == nil {
			t.Errorf("%s is still there", f)
		}
	}
}

// Start fresh takes the temporary files away too, and nothing else.
func TestRemoveTempLeavesTheHomesFiles(t *testing.T) {
	to := installed(t)
	write(t, "half", to.DataDir, "alerts.json.importing")
	write(t, "half", to.DataDir, "imports", "A.csv.importing")
	write(t, "half", to.CustomDir, "x.js.importing")
	write(t, "[]", to.DataDir, "alerts.json")
	write(t, "export default {}", to.CustomDir, "x.js")
	RemoveTemp(to)
	var left []string
	filepath.WalkDir(to.Root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(to.Root, p)
			left = append(left, filepath.ToSlash(rel))
		}
		return nil
	})
	if !slices.Equal(left, []string{"custom/x.js", "data/alerts.json"}) {
		t.Errorf("left %v", left)
	}
	RemoveTemp(installed(t)) // a home with no folders yet
}

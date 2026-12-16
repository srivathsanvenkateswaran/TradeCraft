package importhome

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/paths"
)

func write(t *testing.T, text string, path ...string) {
	t.Helper()
	p := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// earlier is a checkout's folder as a start script leaves it: its data and custom indicators, and what
// belongs to the folder and the running app only.
func earlier(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, "module tradecraft\n", root, "go.mod")
	write(t, "package web\n", root, "web", "embed.go")
	write(t, `{"layouts":{}}`, root, "data", "state.json")
	write(t, `{"windows":[]}`, root, "data", "desktop.json")
	write(t, `{"finnhub":3}`, root, "data", "usage.json")
	write(t, `[]`, root, "data", "alerts.json")
	write(t, "time,open,high,low,close\n", root, "data", "imports", "MINE.csv")
	write(t, "bars", root, "data", "cache", "bars", "binance", "BTCUSDT", "1m", "2026-11.bin.gz")
	write(t, "", root, "data", instance.LockFile)
	write(t, `{"url":"http://127.0.0.1:3777"}`, root, "data", instance.File)
	write(t, `{"browsers":[]}`, root, "data", "pairing.json")
	write(t, `{"store":{}}`, root, "data", "secrets.json")
	write(t, "export default {}", root, "custom", "mine.js")
	return root
}

// installed is an empty installed home.
func installed(t *testing.T) paths.Home {
	t.Helper()
	root := filepath.Join(t.TempDir(), "TradeCraft")
	return paths.Home{Kind: paths.Installed, Root: root, DataDir: filepath.Join(root, "data"), CustomDir: filepath.Join(root, "custom")}
}

// fileKeys opens a home's keys in secrets.json only, as a machine without a credential store does.
func fileKeys(h paths.Home) (*keys.Keys, error) {
	return keys.Open(keys.Options{DataDir: h.DataDir, ID: instance.DirID(h.DataDir), NoOS: true})
}

// osKeys opens a home's keys with the (mocked) credential store.
func osKeys(h paths.Home) (*keys.Keys, error) {
	return keys.Open(keys.Options{DataDir: h.DataDir, ID: instance.DirID(h.DataDir)})
}

var now = time.Date(2026, 12, 16, 9, 30, 0, 0, time.UTC)

func TestImportFromACheckout(t *testing.T) {
	root, to := earlier(t), installed(t)
	got, err := Source(root)
	if err != nil || got != root {
		t.Fatalf("Source(%s) = %q, %v", root, got, err)
	}
	r, err := Import(root, to, now, fileKeys)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"data/state.json", "data/desktop.json", "data/usage.json", "data/alerts.json", "data/imports/MINE.csv", "custom/mine.js"} {
		want, _ := os.ReadFile(filepath.Join(root, f))
		b, err := os.ReadFile(filepath.Join(to.Root, f))
		if err != nil || string(b) != string(want) {
			t.Errorf("%s: %q, %v", f, b, err)
		}
		if !slices.Contains(r.Files, filepath.ToSlash(f)) {
			t.Errorf("the report doesn't list %s: %v", f, r.Files)
		}
	}
	b, err := os.ReadFile(filepath.Join(to.DataDir, "imported-from.txt"))
	if err != nil || string(b) != root+"\n2026-12-16T09:30:00Z\n" {
		t.Errorf("imported-from.txt: %q, %v", b, err)
	}
	if r.From != root {
		t.Errorf("the report is from %q", r.From)
	}
}

func TestADataFolderIsAccepted(t *testing.T) {
	root := earlier(t)
	if got, err := Source(filepath.Join(root, "data")); err != nil || got != root {
		t.Errorf("Source(data) = %q, %v; want its parent", got, err)
	}
	// A home that isn't a checkout (an installed or portable one) is accepted as well.
	other := t.TempDir()
	write(t, "{}", other, "data", "state.json")
	if got, err := Source(other); err != nil || got != other {
		t.Errorf("Source(a portable home) = %q, %v", got, err)
	}
}

func TestNotATradeCraftFolderIsRefused(t *testing.T) {
	empty := t.TempDir()
	notJSON := t.TempDir()
	write(t, "{}", notJSON, "state.json") // a state.json without data/ above it and no data folder name
	for _, dir := range []string{empty, notJSON, filepath.Join(empty, "missing")} {
		if _, err := Source(dir); !errors.Is(err, ErrNotTradeCraft) {
			t.Errorf("Source(%s): %v", dir, err)
		}
	}
	if !strings.Contains(ErrNotTradeCraft.Error(), "TradeCraft") {
		t.Errorf("the sentence is %q", ErrNotTradeCraft)
	}
}

func TestNeverIntoAHomeWithState(t *testing.T) {
	root, to := earlier(t), installed(t)
	write(t, `{"mine":true}`, to.DataDir, "state.json")
	if _, err := Import(root, to, now, fileKeys); !errors.Is(err, ErrHasState) {
		t.Fatalf("Import into a home with state: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(to.DataDir, "state.json")); string(b) != `{"mine":true}` {
		t.Errorf("the home's state changed: %q", b)
	}
	if _, err := os.Stat(filepath.Join(to.DataDir, "desktop.json")); err == nil {
		t.Error("files were copied into a home with state")
	}
	// Nor into the folder itself.
	if _, err := Import(root, paths.Home{Root: root, DataDir: filepath.Join(root, "data")}, now, fileKeys); err == nil {
		t.Error("a folder was imported into itself")
	}
}

// hashTree is every file and folder under dir with its mode and its contents' hash.
func hashTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		// A folder's time isn't compared: NTFS sets it lazily, after its files are written. What it holds is,
		// file by file, and a file or folder that appears is.
		v := fi.Mode().String()
		if !d.IsDir() {
			v += " " + fi.ModTime().UTC().String()
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			h := sha256.Sum256(b)
			v += " " + hex.EncodeToString(h[:])
		}
		out[p] = v
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheSourceIsUntouched(t *testing.T) {
	keyring.MockInit()
	defer keys.AllowOSInTests()()
	root, to := earlier(t), installed(t)
	src := paths.Home{Root: root, DataDir: filepath.Join(root, "data")}
	k, err := osKeys(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Set("finnhub", map[string]string{"key": "abcdefghijklmnopqrstuvwx"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	before := hashTree(t, root)
	if _, err := Import(root, to, now, osKeys); err != nil {
		t.Fatal(err)
	}
	after := hashTree(t, root)
	for p, v := range before {
		if after[p] != v {
			t.Errorf("%s changed: %s → %s", p, v, after[p])
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			t.Errorf("%s appeared in the source", p)
		}
	}
}

func TestCacheAndLockAreNotCopied(t *testing.T) {
	root, to := earlier(t), installed(t)
	if _, err := Import(root, to, now, fileKeys); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"cache", instance.LockFile, instance.File, "pairing.json"} {
		if _, err := os.Stat(filepath.Join(to.DataDir, f)); err == nil {
			t.Errorf("%s was copied", f)
		}
	}
}

func TestPairingIsNotCopied(t *testing.T) {
	// Browsers pair again with the new folder, whose cookie name differs.
	root, to := earlier(t), installed(t)
	r, err := Import(root, to, now, fileKeys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(to.DataDir, "pairing.json")); err == nil || slices.Contains(r.Files, "data/pairing.json") {
		t.Error("pairing.json was copied")
	}
}

func TestKeysComeAlong(t *testing.T) {
	keyring.MockInit()
	defer keys.AllowOSInTests()()
	root, to := earlier(t), installed(t)
	os.Remove(filepath.Join(root, "data", "secrets.json"))
	src := paths.Home{Root: root, DataDir: filepath.Join(root, "data")}
	k, err := osKeys(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Set("finnhub", map[string]string{"key": "abcdefghijklmnopqrstuvwx"}); err != nil {
		t.Fatal(err)
	}
	if err := k.Set("proxy", map[string]string{"password": "s3cret-proxy-pass"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	r, err := Import(root, to, now, osKeys)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Keys, []string{"finnhub", "proxy"}) || len(r.KeysToEnter) != 0 {
		t.Errorf("the report has keys %v and to enter %v", r.Keys, r.KeysToEnter)
	}
	// Under the new folder's service...
	if v, err := keyring.Get("TradeCraft "+instance.DirID(to.DataDir), "finnhub/key"); err != nil || v != "abcdefghijklmnopqrstuvwx" {
		t.Errorf("the new folder's item: %q, %v", v, err)
	}
	nk, _ := osKeys(to)
	if v, from, ok := nk.Get("proxy", "password"); !ok || v != "s3cret-proxy-pass" || from != keys.FromStore {
		t.Errorf("the new store's proxy password: %q from %q, %v", v, from, ok)
	}
	// ...and still under the old one's.
	if v, err := keyring.Get("TradeCraft "+instance.DirID(src.DataDir), "finnhub/key"); err != nil || v != "abcdefghijklmnopqrstuvwx" {
		t.Errorf("the old folder's item: %q, %v", v, err)
	}
}

// refusing is a credential store that refuses to read the old folder's items, as when the user declines
// the keychain's question.
type refusing struct {
	mu      sync.Mutex
	items   map[string]string
	refused string // the service whose Get fails
}

func (s *refusing) Get(service, user string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if service == s.refused {
		return "", errors.New("the user said no")
	}
	v, ok := s.items[service+"|"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (s *refusing) Set(service, user, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[service+"|"+user] = value
	return nil
}

func (s *refusing) Delete(service, user string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, service+"|"+user)
	return nil
}

func TestAKeyThatCantBeReadIsListed(t *testing.T) {
	root, to := earlier(t), installed(t)
	os.Remove(filepath.Join(root, "data", "secrets.json"))
	src := paths.Home{Root: root, DataDir: filepath.Join(root, "data")}
	s := &refusing{items: map[string]string{}}
	defer keys.StoreInTests(s, 200*time.Millisecond)()
	k, err := osKeys(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Set("tiingo", map[string]string{"key": "abcdefghijklmnopqrstuvwx"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	s.mu.Lock()
	s.refused = "TradeCraft " + instance.DirID(src.DataDir)
	s.mu.Unlock()
	r, err := Import(root, to, now, osKeys)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.KeysToEnter, []string{"tiingo"}) || len(r.Keys) != 0 {
		t.Errorf("the report has keys %v and to enter %v", r.Keys, r.KeysToEnter)
	}
}

func TestSecretsFileStaysOwnerOnly(t *testing.T) {
	root, to := earlier(t), installed(t)
	os.Remove(filepath.Join(root, "data", "secrets.json"))
	src := paths.Home{Root: root, DataDir: filepath.Join(root, "data")}
	k, err := fileKeys(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Set("finnhub", map[string]string{"key": "abcdefghijklmnopqrstuvwx"}); err != nil {
		t.Fatal(err)
	}
	k.Close()
	if err := os.Chmod(filepath.Join(src.DataDir, "secrets.json"), 0o644); err != nil { // a source that was too open
		t.Fatal(err)
	}
	r, err := Import(root, to, now, fileKeys)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Keys, []string{"finnhub"}) {
		t.Errorf("keys %v", r.Keys)
	}
	fi, err := os.Stat(filepath.Join(to.DataDir, "secrets.json"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the new secrets.json is %v", fi.Mode().Perm())
	}
	nk, _ := fileKeys(to)
	if v, _, ok := nk.Get("finnhub", "key"); !ok || v != "abcdefghijklmnopqrstuvwx" {
		t.Errorf("the new store's key: %q, %v", v, ok)
	}
}

package keys

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// A feeds.json with all three providers, as the README had people write it; the values are made up.
const allThree = `{
  "alpaca":  { "keyId": "PKMADEUPKEYID", "secretKey": "made-up-secret", "feed": "sip" },
  "polygon": { "apiKey": "made-up-polygon", "plan": "stocks-basic" },
  "oanda":   { "token": "made-up-oanda", "account": "live" }
}`

func feeds(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "feeds.json"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func wantKeys(t *testing.T, k *Keys, want map[string]string) {
	t.Helper()
	for it, v := range want {
		p, f, _ := strings.Cut(it, "/")
		if got, _, _ := k.Get(p, f); got != v {
			t.Errorf("%s is %q, want %q", it, got, v)
		}
	}
}

func TestEnvNames(t *testing.T) {
	for want, pf := range map[string][2]string{
		"TC_KEY_FINNHUB_KEY":      {"finnhub", "key"},
		"TC_KEY_ALPACA_KEYID":     {"alpaca", "keyId"},
		"TC_KEY_ALPACA_SECRETKEY": {"alpaca", "secretKey"},
		"TC_KEY_OANDA_TOKEN":      {"oanda", "token"},
		"TC_KEY_UPSTOX_TOKEN":     {"upstox", "token"},
	} {
		if got := EnvName(pf[0], pf[1]); got != want {
			t.Errorf("%v: %s, want %s", pf, got, want)
		}
	}
}

func TestTheEnvironmentWins(t *testing.T) {
	mock(t)
	dir := t.TempDir()
	if err := open(t, dir).Set("finnhub", map[string]string{"key": "stored"}); err != nil {
		t.Fatal(err)
	}
	k, err := Open(Options{DataDir: dir, ID: "0123456789ab", Env: func(n string) string {
		return map[string]string{"TC_KEY_FINNHUB_KEY": "from-the-variable"}[n]
	}})
	if err != nil {
		t.Fatal(err)
	}
	if v, from, ok := k.Get("finnhub", "key"); v != "from-the-variable" || from != FromEnv || !ok {
		t.Errorf("Get: %q %q %v", v, from, ok)
	}
}

func TestImportFeeds(t *testing.T) {
	mock(t)
	dir := t.TempDir()
	feeds(t, dir, allThree)
	k := open(t, dir)
	got, err := ImportFeeds(k, dir)
	if err != nil || !slices.Equal(got, []string{"alpaca", "massive", "oanda"}) {
		t.Fatalf("imported %v, %v", got, err)
	}
	all := map[string]string{
		"alpaca/keyId": "PKMADEUPKEYID", "alpaca/secretKey": "made-up-secret", "alpaca/feed": "sip",
		"massive/apiKey": "made-up-polygon", "massive/plan": "stocks-basic",
		"oanda/token": "made-up-oanda", "oanda/account": "live",
	}
	wantKeys(t, k, all)
	if exists(dir, "feeds.json") || !exists(dir, "feeds.json.imported") {
		t.Error("the file wasn't renamed")
	}
	if st, err := os.Stat(filepath.Join(dir, "feeds.json.imported")); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("the old file, which still has the keys, is %v", st.Mode())
	}
	// A second start does nothing.
	if got, err := ImportFeeds(open(t, dir), dir); len(got) != 0 || err != nil {
		t.Errorf("a second import: %v, %v", got, err)
	}
	wantKeys(t, k, all)
	// A feeds.json that somebody writes later stays theirs.
	feeds(t, dir, `{"oanda":{"token":"another"}}`)
	if got, err := ImportFeeds(open(t, dir), dir); len(got) != 0 || err != nil || !exists(dir, "feeds.json") {
		t.Errorf("a later file was imported: %v, %v", got, err)
	}
}

// Massive's key is taken from either name, as charts have read it, and one without a plan stays without one.
func TestImportTakesMassiveByEitherName(t *testing.T) {
	for _, text := range []string{`{"polygon":{"apiKey":"made-up"}}`, `{"massive":{"apiKey":"made-up"}}`,
		`{"polygon":null,"massive":{"apiKey":"made-up"}}`} {
		mock(t)
		dir := t.TempDir()
		feeds(t, dir, text)
		k := open(t, dir)
		if _, err := ImportFeeds(k, dir); err != nil {
			t.Fatal(err)
		}
		wantKeys(t, k, map[string]string{"massive/apiKey": "made-up", "massive/plan": ""})
	}
}

func TestAPartialImportKeepsTheFile(t *testing.T) {
	f := withFake(t)
	dir := t.TempDir()
	feeds(t, dir, allThree)
	f.set = func(user string) error {
		if user == "alpaca/secretKey" {
			return errLocked
		}
		return nil
	}
	if _, err := ImportFeeds(open(t, dir), dir); err == nil || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("the error is %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "feeds.json"))
	if string(b) != allThree || exists(dir, "feeds.json.imported") {
		t.Error("the file isn't as it was")
	}
	// The next start, with the store unlocked, finishes it.
	f.set = nil
	k := open(t, dir)
	if got, err := ImportFeeds(k, dir); len(got) != 3 || err != nil {
		t.Errorf("the second try: %v, %v", got, err)
	}
}

// A key set with `tradecraft keys` already wins over the file, so the import leaves it.
func TestImportLeavesAStoredKey(t *testing.T) {
	mock(t)
	dir := t.TempDir()
	k := open(t, dir)
	k.Set("oanda", map[string]string{"token": "newer"})
	feeds(t, dir, allThree)
	if _, err := ImportFeeds(k, dir); err != nil {
		t.Fatal(err)
	}
	wantKeys(t, k, map[string]string{"oanda/token": "newer", "oanda/account": "", "alpaca/keyId": "PKMADEUPKEYID"})
}

func TestImportOfNothingOrABrokenFile(t *testing.T) {
	mock(t)
	dir := t.TempDir()
	if got, err := ImportFeeds(open(t, dir), dir); got != nil || err != nil {
		t.Errorf("without a file: %v, %v", got, err)
	}
	feeds(t, dir, `{"oanda":{"token":"made-up`)
	if _, err := ImportFeeds(open(t, dir), dir); err == nil || strings.Contains(err.Error(), "made-up") || !exists(dir, "feeds.json") {
		t.Errorf("a broken file: %v", err)
	}
}

// The import may wait minutes for the user to unlock the store. A key that was changed in the file meanwhile is the
// one that counts.
func TestAFileChangedDuringTheImport(t *testing.T) {
	dir := t.TempDir()
	f := &fakeOS{values: map[string]string{}}
	old := system
	system = f
	defer func() { system = old }()
	k, err := Open(Options{DataDir: dir, ID: "changed"})
	if err != nil {
		t.Fatal(err)
	}
	feeds(t, dir, `{"oanda":{"token":"the-old-one","account":"live"}}`)
	var once sync.Once
	f.on(&f.set, func(string) error {
		once.Do(func() {
			feeds(t, dir, `{"oanda":{"token":"the-new-one","account":"live"},"massive":{"apiKey":"added"}}`)
		})
		return nil
	})
	moved, err := ImportFeeds(k, dir)
	if err != nil || len(moved) != 2 {
		t.Errorf("moved %v, %v", moved, err)
	}
	wantKeys(t, k, map[string]string{"oanda/token": "the-new-one", "oanda/account": "live", "massive/apiKey": "added"})
	if exists(dir, "feeds.json") || !exists(dir, "feeds.json.imported") {
		t.Error("the file wasn't renamed")
	}
}

package main

import (
	"os"
	"path/filepath"
	"testing"

	"tradecraft/internal/importhome"
	"tradecraft/internal/paths"
)

func homeOf(kind paths.Kind, root string) paths.Home {
	return paths.Home{Kind: kind, Root: root, DataDir: filepath.Join(root, "data"), CustomDir: filepath.Join(root, "custom")}
}

func TestFirstRunShowsOnlyForAnEmptyInstalledHome(t *testing.T) {
	empty, withState := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(withState, "data"), 0o700)
	os.WriteFile(filepath.Join(withState, "data", "state.json"), []byte("{}"), 0o600)
	for _, c := range []struct {
		name string
		home paths.Home
		want bool
	}{
		{"an empty installed home", homeOf(paths.Installed, empty), true},
		{"an installed home with state", homeOf(paths.Installed, withState), false},
		{"a checkout", homeOf(paths.Checkout, empty), false},
		{"a portable copy", homeOf(paths.Portable, empty), false},
		{"a root", homeOf(paths.Root, empty), false},
		{"QT_DATA_DIR", func() paths.Home { h := homeOf(paths.Installed, empty); h.DataDirFromEnv = true; return h }(), false},
	} {
		if got := wantFirstRun(c.home); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The screen's Import is importhome's, with the providers named as people know them, and the earlier
// folder's state then opens as the app's own.
func TestTheFirstRunImports(t *testing.T) {
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "data"), 0o700)
	os.WriteFile(filepath.Join(src, "data", "state.json"), []byte(`{"layouts":{}}`), 0o600)
	home := homeOf(paths.Installed, filepath.Join(t.TempDir(), "TradeCraft"))
	h := firstRunHooks(home, nil, nil)
	res, err := h.Import(filepath.Join(src, "data"))
	if err != nil || res.From != src {
		t.Fatalf("Import = %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(home.DataDir, "state.json")); err != nil {
		t.Errorf("no state.json in the new home: %v", err)
	}
	if _, err := h.Import(t.TempDir()); err == nil || err.Error() != importhome.ErrNotTradeCraft.Error() {
		t.Errorf("a folder that isn't TradeCraft's: %v", err)
	}
	// An earlier folder whose secrets.json can't be read: the screen is told.
	src2 := t.TempDir()
	os.MkdirAll(filepath.Join(src2, "data"), 0o700)
	os.WriteFile(filepath.Join(src2, "data", "state.json"), []byte(`{"layouts":{}}`), 0o600)
	os.WriteFile(filepath.Join(src2, "data", "secrets.json"), []byte(`not JSON`), 0o600)
	h2 := firstRunHooks(homeOf(paths.Installed, filepath.Join(t.TempDir(), "TradeCraft")), nil, nil)
	if res, err := h2.Import(src2); err != nil || !res.KeysUnread {
		t.Errorf("an unreadable secrets.json: %+v, %v", res, err)
	}
	// A provider whose key the new home has already: the screen names it as people know it.
	src3 := t.TempDir()
	os.MkdirAll(filepath.Join(src3, "data"), 0o700)
	os.WriteFile(filepath.Join(src3, "data", "state.json"), []byte(`{"layouts":{}}`), 0o600)
	os.WriteFile(filepath.Join(src3, "data", "secrets.json"), []byte(`{"keys":{"tiingo":{"key":"the-earlier-folders-key-1"}}}`), 0o600)
	home3 := homeOf(paths.Installed, filepath.Join(t.TempDir(), "TradeCraft"))
	os.MkdirAll(home3.DataDir, 0o700)
	os.WriteFile(filepath.Join(home3.DataDir, "secrets.json"), []byte(`{"keys":{"tiingo":{"key":"the-new-homes-own-key-01"}}}`), 0o600)
	if res, err := firstRunHooks(home3, nil, nil).Import(src3); err != nil || len(res.KeysKept) != 1 || res.KeysKept[0] != "Tiingo" {
		t.Errorf("a key the new home has: %+v, %v", res, err)
	}
	if got := keyNames([]string{"tiingo", "proxy", "nosuch"}); len(got) != 3 || got[0] != "Tiingo" || got[1] != "The proxy's password" || got[2] != "nosuch" {
		t.Errorf("the names are %q", got)
	}
}

// Start fresh takes away the temporary files of an import that stopped in the middle of one.
func TestStartFreshRemovesAnImportsTemporaryFiles(t *testing.T) {
	home := homeOf(paths.Installed, filepath.Join(t.TempDir(), "TradeCraft"))
	os.MkdirAll(home.DataDir, 0o700)
	os.WriteFile(filepath.Join(home.DataDir, "alerts.json.importing"), []byte("half"), 0o600)
	firstRunHooks(home, nil, nil).Fresh()
	if _, err := os.Stat(filepath.Join(home.DataDir, "alerts.json.importing")); err == nil {
		t.Error("the temporary file is still there")
	}
}

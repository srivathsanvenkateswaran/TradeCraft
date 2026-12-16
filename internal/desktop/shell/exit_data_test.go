package shell

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// The exit check of Settings › Data and freshness on screen (stage 4, PR 12): a key is set, tested and removed
// on the host; a page on another machine sees it masked and can't type one; and nothing of the key is in what
// the shell saves.
func TestExitData(t *testing.T) {
	if len(registryConflicts) != 0 {
		t.Errorf("registered twice: %v", registryConflicts)
	}
	const key = "fk-secret-123456"
	dir := t.TempDir()
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	src := someSources()
	prefs := &memPrefs{}
	ts := openShellOn(t, store, prefs, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Sources = src })
	waitForLoad(t, ts.Shell, ts.w, ts.data)

	// On the host: the section is the dialog's last, and Finnhub's key is set, tested and removed.
	ts.openSettingsOn(dataSection)
	ts.settleData(t)
	if labels := ts.chartSettings.tabs.Labels; labels[len(labels)-1] != "Data" {
		t.Fatalf("the sections are %q", labels)
	}
	r := ts.showRow(t, "finnhub")
	typeAt(t, ts, r, "API key", key)
	pressIn(t, ts, r, "Save")
	ts.settleData(t)
	r = ts.showRow(t, "finnhub")
	if !has(ts.w, r, "Works") {
		t.Fatalf("after Save the row says %q", textsIn(ts.w, r))
	}
	pressIn(t, ts, r, "Test")
	ts.settleData(t)
	r = ts.showRow(t, "finnhub")
	pressIn(t, ts, r, "Remove")
	ts.w.Frame()
	r = ts.showRow(t, "finnhub")
	pressIn(t, ts, r, "Remove")
	ts.settleData(t)
	want := []string{"set finnhub key=" + key, "test finnhub", "remove finnhub"}
	var got []string
	for _, c := range src.called("") {
		if c != "rows" {
			got = append(got, c)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the host's section called %q, want %q", got, want)
	}
	if r = ts.showRow(t, "finnhub"); !has(ts.w, r, "Not set") {
		t.Errorf("after the removal the row says %q", textsIn(ts.w, r))
	}

	// A page on another machine, on the same keys: Alpaca's shows masked, and nothing there writes.
	src.mu.Lock()
	src.host, src.noPair = false, true
	src.calls = nil
	src.mu.Unlock()
	ts.SourcesChanged()
	ts.settleData(t)
	r = ts.showRow(t, "alpaca")
	if !has(ts.w, r, "PK••••••••3F2Q") {
		t.Errorf("a paired page doesn't show Alpaca's key masked: %q", textsIn(ts.w, r))
	}
	for id, row := range ts.sources.byID {
		if row.editable() {
			t.Errorf("%s's row can be typed in on a paired page", id)
		}
	}
	if _, ok := ts.w.FindButtonIn("Save", ts.chartSettings.dialog.Rect()); ok {
		t.Error("a paired page has a Save button")
	}

	// Ok, and the shell closes: neither the state's folder nor the preferences have the key.
	press(t, ts.w, "Ok")
	ts.w.Frame()
	ts.Close()
	store.Close()
	if b, _ := prefs.saved(); strings.Contains(string(b), key) {
		t.Error("the preferences have the key")
	}
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(b), key) {
			t.Errorf("%s has the key", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

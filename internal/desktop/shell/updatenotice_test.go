package shell

import (
	"encoding/json"
	"image"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/kit"
)

// updateShell is a desktop shell with the update hook, on prefs, whose OpenURL notes what it opens.
func updateShell(t *testing.T, prefs *memPrefs, set *[]bool) (*testShell, func() []string) {
	t.Helper()
	if prefs == nil {
		prefs = &memPrefs{}
	}
	var mu sync.Mutex
	var opened []string
	ts := openTestShellWith(t, "", prefs, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.Desktop = (&fakeDesktop{}).hooks()
		c.Desktop.CheckUpdates = func(on bool) {
			mu.Lock()
			*set = append(*set, on)
			mu.Unlock()
		}
		c.OpenURL = func(u string) { mu.Lock(); opened = append(opened, u); mu.Unlock() }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(opened) }
}

func TestTheNoticeOpensTheSite(t *testing.T) {
	var set []bool
	ts, opened := updateShell(t, nil, &set)
	var shown atomic.Int32
	ts.ShowUpdate("0.2.0", func() { shown.Add(1) }) // from the process's checker, on another goroutine
	if shown.Load() != 0 {
		t.Error("the notice was noted as shown before a frame showed it")
	}
	ts.w.Frame()
	if !ts.saw("TradeCraft 0.2.0 is available.") {
		t.Fatal("the notice isn't shown")
	}
	if n := shown.Load(); n != 1 {
		t.Errorf("shown was called %d times once the notice showed", n)
	}
	ts.w.Advance(time.Hour)
	if !ts.saw("TradeCraft 0.2.0 is available.") {
		t.Fatal("the notice went by itself")
	}
	press(t, ts.w, "Download")
	ts.w.Frame()
	ts.w.Frame()
	if got := opened(); !slices.Equal(got, []string{"https://srivathsanvenkateswaran.github.io/TradeCraft/"}) {
		t.Errorf("Download opened %v", got)
	}
	if ts.saw("TradeCraft 0.2.0 is available.") {
		t.Error("the notice stayed after Download")
	}
}

func TestTheUpdateSwitch(t *testing.T) {
	// The main menu's "Check for updates", beside Launch at login and Proxy…, on by default.
	var set []bool
	mem := &memPrefs{b: []byte(`{"desktop":{"updates":{"checked":"2026-12-16T09:00:00Z","announced":"0.1.0","later":1}}}`)}
	ts, _ := updateShell(t, mem, &set)
	press(t, ts.w, "Main menu")
	sw := button(t, ts.w, "Check for updates")
	proxy := button(t, ts.w, "Proxy…")
	if sw.Min.Y < proxy.Max.Y {
		t.Errorf("the switch is at %v, above Proxy… at %v", sw, proxy)
	}
	i := slices.IndexFunc(ts.mainMenu.menu.Items, func(it kit.MenuItem) bool { return it.Label == "Check for updates" })
	if i < 0 || !ts.mainMenu.menu.Items[i].On {
		t.Fatalf("the switch is at %d, on %v", i, i >= 0 && ts.mainMenu.menu.Items[i].On)
	}
	press(t, ts.w, "Check for updates")
	ts.w.Frame()
	if !ts.DesktopPrefs().Updates.Off || !slices.Equal(set, []bool{false}) {
		t.Errorf("after the switch: off %v, hook %v", ts.DesktopPrefs().Updates.Off, set)
	}
	if !ts.mainMenu.menu.Items[i].On == false {
		t.Error("the switch still shows on")
	}
	ts.Close()
	b, _ := mem.saved()
	var doc struct {
		Desktop struct {
			Updates map[string]json.RawMessage `json:"updates"`
		} `json:"desktop"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	u := doc.Desktop.Updates
	if string(u["off"]) != "true" || string(u["announced"]) != `"0.1.0"` || string(u["checked"]) != `"2026-12-16T09:00:00Z"` || string(u["later"]) != "1" {
		t.Errorf("desktop.updates is saved as %s", b)
	}
}

func TestThePageHasNoUpdateSwitch(t *testing.T) {
	ts := headerShell(t, "")
	press(t, ts.w, "Main menu")
	if _, ok := ts.w.FindButton("Check for updates"); ok {
		t.Error("the page's main menu has the update switch")
	}
	ts.ShowUpdate("0.2.0", nil) // nothing calls it in a page; if something did, nothing breaks
	ts.w.Frame()
}

func TestUpdatePrefsRoundTrip(t *testing.T) {
	in := `{"desktop":{"theme":"system","updates":{"checked":"2026-12-16T09:00:00Z","announced":"0.2.0","off":true,"x":[1]}}}`
	ts := openTestShell(t, "", &memPrefs{b: []byte(in)}, image.Pt(1280, 800), 1)
	u := ts.DesktopPrefs().Updates
	if !u.Checked.Equal(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)) || u.Announced != "0.2.0" || !u.Off {
		t.Errorf("read %+v", u)
	}
	var p Prefs
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(p)
	if err != nil || !strings.Contains(string(out), `"updates":{"checked":"2026-12-16T09:00:00Z","announced":"0.2.0","off":true,"x":[1]}`) {
		t.Errorf("written as %s (%v)", out, err)
	}
}

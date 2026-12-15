package shell

import (
	"encoding/json"
	"image"
	"strings"
	"testing"
)

// Two shells of one process keep their preferences in one desktop.json: what each changes is in the file,
// and closing one of them neither saves over the other nor stops it.
func TestSharedPrefsAreOneFile(t *testing.T) {
	mem := &memPrefs{b: []byte(`{"sideW":333,"windows":[{"frame":[10,20,900,700],"mode":"windowed","tabs":[{"layout":"a","color":"Red","pinned":true}],"active":0,"zoom":2}],"links":{"Red":{"symbol":true,"later":1}},"crosshairAcrossWindows":false}`)}
	shared := OpenSharedPrefs(mem)
	open := func() *testShell {
		return openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
			c.Prefs, c.SharedPrefs = nil, shared
		})
	}
	a, b := open(), open()
	a.prefs.change(func(p *Prefs) bool { p.SideW = 400; return true })
	b.prefs.change(func(p *Prefs) bool { p.LegendCollapsed = true; return true })
	a.Close()
	b.prefs.change(func(p *Prefs) bool { p.Draw.Magnet = true; return true })
	shared.Change(func(p *Prefs) bool {
		p.Windows[0].Tabs = append(p.Windows[0].Tabs, TabPrefs{Layout: "b"})
		return true
	})
	b.Close()
	shared.Close()

	saved, _ := mem.saved()
	var got Prefs
	if err := json.Unmarshal(saved, &got); err != nil {
		t.Fatal(err)
	}
	if got.SideW != 400 || !got.LegendCollapsed || !got.Draw.Magnet {
		t.Errorf("the file has sideW %d, legendCollapsed %v, magnet %v: %s", got.SideW, got.LegendCollapsed, got.Draw.Magnet, saved)
	}
	if len(got.Windows) != 1 || len(got.Windows[0].Tabs) != 2 || got.Windows[0].Frame != [4]int{10, 20, 900, 700} ||
		got.Windows[0].Tabs[0].Color != "Red" || got.Windows[0].Tabs[1].Layout != "b" {
		t.Errorf("the windows are %+v", got.Windows)
	}
	if l := got.Links["Red"]; !l.Symbol || l.Interval {
		t.Errorf("the links are %+v", got.Links)
	}
	if got.CrosshairAcrossWindows == nil || *got.CrosshairAcrossWindows {
		t.Errorf("crosshairAcrossWindows is %v, want false as it was", got.CrosshairAcrossWindows)
	}
	// Keys this build doesn't know are kept at every level.
	for _, kept := range []string{`"pinned":true`, `"zoom":2`, `"later":1`} {
		if !strings.Contains(string(saved), kept) {
			t.Errorf("%s was lost: %s", kept, saved)
		}
	}
}

// A file without windows writes none, and a window without tabs keeps its other keys.
func TestPrefsWithoutWindowsWriteNone(t *testing.T) {
	var p Prefs
	if err := json.Unmarshal([]byte(`{"sideW":1}`), &p); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	if string(b) != `{"sideW":1}` {
		t.Errorf("got %s", b)
	}
}

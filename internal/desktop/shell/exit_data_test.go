package shell

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/series"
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

// The rest of the exit check, on screen: a delayed chart's data item and its tooltip, the market item, and ADJ
// and extended hours turned on and off, each as it was in a shell opened again on the saved state.
func TestExitDataOnScreen(t *testing.T) {
	at := newYork(t, 2026, 1, 5, 10, 0, 0) // a Monday morning: CME and the US stocks are open
	dir := t.TempDir()
	panes := `{"layout":"3h","active":1,"panes":[{"symbol":"CME:NQ1!","tf":"1h"},{"symbol":"US:DIV","tf":"1D"},{"symbol":"US:AAPL","tf":"5m"}]}`
	if err := os.WriteFile(filepath.Join(dir, state.File), []byte(panes), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	d, raw := divData()
	d.bars["* 5m"] = sessionBars()
	open := func() *testShell {
		t.Helper()
		ts := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
			f.answer, f.older, f.noLive = d.candles, d.before, true
			f.freshBy = map[string]series.Freshness{"CME:NQ1!": cmeDelayed}
			c.Market = d
			c.Now = func() time.Time { return at }
		})
		waitCompares(t, ts)
		return ts
	}
	check := func(ts *testShell, on bool) {
		t.Helper()
		nq, div, aapl := ts.slots[0], ts.slots[1], ts.slots[2]
		word := "10 min delayed"
		if m := nq.badge.marks; len(m) != 1 || m[0].Text != word || m[0].Tip != word+"\n"+pages.FreshTip(cmeDelayed) {
			t.Errorf("on %v: the delayed chart's data item is %+v", on, m)
		}
		for i, sl := range ts.slots {
			if _, ok := sl.chart.LegendExtra(marketMark); !ok || len(sl.market.marks) != 1 || sl.market.marks[0].Text != "Open" {
				t.Errorf("on %v: chart %d's market item is %+v", on, i, sl.market.marks)
			}
			if i > 0 && len(sl.badge.marks) != 0 {
				t.Errorf("on %v: chart %d, which says nothing of its bars, has %+v", on, i, sl.badge.marks)
			}
		}
		if ts.bottom.adj.on != on || ts.bottom.adj.label() != map[bool]string{true: adjName, false: adjOffName}[on] {
			t.Errorf("the dividends' button reads %s, want it on %v", ts.bottom.adj.label(), on)
		}
		ratio := 1.0
		if on {
			ratio = 0.98
		}
		if bars := div.chart.Data().Bars; len(bars) != len(raw) || !samePrice(bars[0].Close, raw[0].Close*ratio) || !samePrice(bars[len(bars)-1].Close, raw[len(raw)-1].Close) {
			t.Errorf("on %v: US:DIV's first close is %v, want %v", on, bars[0].Close, raw[0].Close*ratio)
		}
		if asks := d.loads("US:AAPL", "5m"); len(asks) == 0 || asks[len(asks)-1].Ext != on {
			t.Errorf("on %v: US:AAPL was last asked %+v", on, asks)
		}
		if shaded := len(aapl.chart.SessionShade()) > 0; shaded != on {
			t.Errorf("on %v: US:AAPL's bars outside the session are shaded %v", on, shaded)
		}
	}

	ts := open()
	check(ts, false)
	// The data item's tooltip names the source, the reason and the key that makes it live.
	r := ts.markOf(t, ts.slots[0], freshMark)
	ts.w.Move(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Advance(600 * time.Millisecond)
	if want := pages.FreshTip(cmeDelayed); !shows(ts, want) {
		t.Errorf("no tooltip says %q: %v", want, ts.w.Texts())
	}
	ts.w.Move(600, 700)
	for _, on := range []bool{true, false} {
		ts.adjPick(t, map[bool]string{true: adjOnRow, false: adjOffRow}[on])
		ts.setExtended(on)
		waitCompares(t, ts)
		if got := ts.setting(t, "adjust"); got != strconv.FormatBool(on) {
			t.Fatalf("settings.adjust is %q, want %v", got, on)
		}
		check(ts, on)
		ts.Close()
		ts = open() // the same state, as after a restart
		check(ts, on)
	}
}

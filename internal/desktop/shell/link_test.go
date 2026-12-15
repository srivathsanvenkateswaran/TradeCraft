package shell

import (
	"image"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"tradecraft/internal/state"
)

// linkLayouts has a layout for each of three tabs, each of one chart.
const linkLayouts = `{"layoutId":"A","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"active":0,"opened":9},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"active":0,"opened":5},` +
	`"C":{"name":"Gamma","layout":"s","panes":[{"symbol":"C:ONE","tf":"1h"}],"active":0,"opened":3}}}`

// linkedTabs is three tabs' shells on one state, one link and one desktop.json: a and b tagged Red, c
// untagged. updates counts the state's changes.
type linkedTabs struct {
	a, b, c *testShell
	link    *Link
	prefs   *SharedPrefs
	updates *atomic.Int32
}

func (lt *linkedTabs) frames() {
	for range 2 {
		for _, ts := range []*testShell{lt.a, lt.b, lt.c} {
			if !ts.Hidden() {
				ts.w.Frame()
			}
		}
	}
}

func newLinkedTabs(t *testing.T, on LinkPrefs) *linkedTabs {
	t.Helper()
	lt := &linkedTabs{link: NewLink(), prefs: OpenSharedPrefs(&memPrefs{}), updates: &atomic.Int32{}}
	lt.prefs.Change(func(p *Prefs) bool {
		p.Links = map[string]LinkPrefs{"Red": on}
		return true
	})
	open := func(store *state.Store, id, color string) *testShell {
		setup := func(_ *fakeData, c *Config) {
			c.Prefs, c.SharedPrefs, c.Link, c.LinkColor, c.LayoutID = nil, lt.prefs, lt.link, color, id
		}
		var ts *testShell
		if store == nil {
			ts = openTestShellWith(t, linkLayouts, &memPrefs{}, image.Pt(1280, 800), 1, setup)
		} else {
			ts = openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, setup)
		}
		waitForAll(t, ts)
		return ts
	}
	lt.a = open(nil, "A", "Red")
	lt.b = open(lt.a.store, "B", "Red")
	lt.c = open(lt.a.store, "C", "")
	t.Cleanup(lt.a.store.Subscribe(func(state.Change) { lt.updates.Add(1) }))
	return lt
}

func (lt *linkedTabs) switches(fn func(l *LinkPrefs)) {
	lt.prefs.Change(func(p *Prefs) bool {
		l := p.Links["Red"]
		fn(&l)
		p.Links["Red"] = l
		return true
	})
}

// The symbol of one tab goes to the tab of its colour and not to the untagged one: one update each.
func TestSymbolAcrossTabsOfOneColour(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{Symbol: true})
	lt.a.setSymbol("X:NEW")
	if n := lt.updates.Load(); n != 1 {
		t.Fatalf("the tab's own change was %d updates", n)
	}
	lt.frames()
	if n := lt.updates.Load(); n != 2 {
		t.Errorf("%d updates, want one for the tab and one for the linked one", n)
	}
	if lt.b.shown.Symbol != "X:NEW" || lt.c.shown.Symbol != "C:ONE" {
		t.Errorf("the red tab shows %s, the untagged one %s", lt.b.shown.Symbol, lt.c.shown.Symbol)
	}
	if l, _ := lt.a.layoutOf("B"); *l.Panes[0].Symbol != "X:NEW" {
		t.Errorf("layout B has %s", *l.Panes[0].Symbol)
	}
	// The untagged tab's change goes nowhere, and a tab that gets a tag follows from then on.
	lt.c.setSymbol("C:TWO")
	lt.frames()
	if lt.a.shown.Symbol != "X:NEW" || lt.b.shown.Symbol != "X:NEW" {
		t.Errorf("an untagged tab's symbol reached %s and %s", lt.a.shown.Symbol, lt.b.shown.Symbol)
	}
	lt.c.SetLinkColor("Red")
	lt.b.setSymbol("Y:NEXT")
	lt.frames()
	if lt.a.shown.Symbol != "Y:NEXT" || lt.c.shown.Symbol != "Y:NEXT" {
		t.Errorf("after the third tab was tagged: %s and %s", lt.a.shown.Symbol, lt.c.shown.Symbol)
	}
}

func TestIntervalAcrossTabs(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{Interval: true})
	lt.a.setTf("4h")
	lt.a.setSymbol("X:NEW") // the symbol's switch is off
	lt.frames()
	if lt.b.shown.TF != "4h" || lt.c.shown.TF != "1h" || lt.b.shown.Symbol != "B:ONE" {
		t.Errorf("the red tab shows %s on %s, the untagged one %s", lt.b.shown.Symbol, lt.b.shown.TF, lt.c.shown.TF)
	}
}

// A range tab picked in one tab is picked in the linked ones, and a click on a chart moves the linked tabs'
// charts to that moment, whatever their layouts' own time switch says.
func TestDateRangeAndTimeAcrossTabs(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{DateRange: true, Time: true})
	press(t, lt.a.w, "1M")
	waitForAll(t, lt.a)
	lt.frames()
	waitForAll(t, lt.b)
	if lt.a.shown.TF != "30m" || lt.b.shown.TF != "30m" || lt.c.shown.TF != "1h" {
		t.Errorf("after 1M the tabs are on %s, %s and %s", lt.a.shown.TF, lt.b.shown.TF, lt.c.shown.TF)
	}
	if lt.b.ranges.active == nil || lt.b.ranges.active.Label != "1M" {
		t.Errorf("the linked tab's range is %v", lt.b.ranges.active)
	}

	lt.b.chart.Pan(400)
	lt.c.chart.Pan(400)
	lt.frames()
	before := rightBar(lt.c.chart)
	lt.a.clickAt(0, 0.3)
	at, _, ok := lt.a.chart.CrosshairAt()
	if !ok {
		t.Fatal("the click left no crosshair")
	}
	lt.frames()
	if got, want := rightBar(lt.b.chart), float64(barOf(lt.b.chart, at)); got < want-1 || got > want+1 {
		t.Errorf("the linked tab has bar %.1f at its edge, want %.0f", got, want)
	}
	if got := rightBar(lt.c.chart); got != before {
		t.Errorf("the untagged tab moved from %.1f to %.1f", before, got)
	}
}

func TestAGroupsSwitchOffStopsIt(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{Symbol: true, Interval: true})
	lt.switches(func(l *LinkPrefs) { l.Symbol = false })
	lt.a.setSymbol("X:NEW")
	lt.a.setTf("4h")
	lt.frames()
	if lt.b.shown.Symbol != "B:ONE" || lt.b.shown.TF != "4h" {
		t.Errorf("with the symbol's switch off the linked tab shows %s on %s", lt.b.shown.Symbol, lt.b.shown.TF)
	}
	// Switched off between the change and the other tab's frame: dropped there too.
	lt.a.setTf("1D")
	lt.switches(func(l *LinkPrefs) { l.Interval = false })
	lt.frames()
	if lt.b.shown.TF != "4h" {
		t.Errorf("the interval arrived after its switch went off: %s", lt.b.shown.TF)
	}
}

// What a linked tab is made to do isn't sent on: with three tabs of one colour a change is applied once in
// each of the others.
func TestNothingComesBack(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{Symbol: true})
	lt.c.SetLinkColor("Red")
	lt.a.setSymbol("X:NEW")
	lt.frames()
	lt.frames()
	if n := lt.updates.Load(); n != 3 {
		t.Errorf("%d updates for one change among three linked tabs, want 3", n)
	}
	if lt.a.shown.Symbol != "X:NEW" || lt.b.shown.Symbol != "X:NEW" || lt.c.shown.Symbol != "X:NEW" {
		t.Errorf("the tabs show %s, %s and %s", lt.a.shown.Symbol, lt.b.shown.Symbol, lt.c.shown.Symbol)
	}
}

// A hidden tab takes the last symbol of its group when it is shown, once.
func TestAHiddenTabCatchesUpWhenShown(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{Symbol: true})
	lt.b.SetHidden(true)
	lt.a.setSymbol("X:ONE")
	lt.a.setSymbol("X:TWO")
	lt.frames()
	if n := lt.updates.Load(); n != 2 || lt.b.shown.Symbol != "B:ONE" {
		t.Fatalf("while hidden: %d updates, the tab on %s", n, lt.b.shown.Symbol)
	}
	lt.b.SetHidden(false)
	lt.frames()
	if n := lt.updates.Load(); n != 3 || lt.b.shown.Symbol != "X:TWO" {
		t.Errorf("after showing: %d updates, the tab on %s; want one more, on X:TWO", n, lt.b.shown.Symbol)
	}
}

// With "Sync crosshair across windows" on, the pointer's crosshair on one tab's chart shows at its time on
// the charts of the other shown tabs whose layout has its crosshair switch on, tagged or not. No body is
// built for it, a hidden tab shows nothing, and with the setting off nothing shows.
func TestCrosshairAcrossWindows(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{})
	setCross := func(ts *testShell, on bool) { ts.setSyncFlag("crosshair", on) }
	setCross(lt.c, false)
	lt.frames()
	builds := lt.b.chart.BodyBuilds()
	lt.a.movePointer(0, 0.5, 0.5)
	at, _, ok := lt.a.chart.CrosshairAt()
	if !ok {
		t.Fatal("the pointer left no crosshair")
	}
	lt.frames()
	if got, _, ok := lt.b.chart.SyncedCrosshair(); !ok || got != barOf(lt.b.chart, at) {
		t.Errorf("the other tab shows bar %v (%v), want the crosshair at %d", got, ok, at)
	}
	if _, _, ok := lt.c.chart.SyncedCrosshair(); ok {
		t.Error("a tab whose layout's crosshair switch is off shows it")
	}
	if got := lt.b.chart.BodyBuilds() - builds; got != 0 {
		t.Errorf("the synced crosshair built the other tab's body %d times", got)
	}
	// The pointer leaves: it goes.
	lt.a.w.Move(2, 2)
	lt.a.w.Frame()
	lt.a.w.Frame()
	lt.frames()
	if _, _, ok := lt.b.chart.SyncedCrosshair(); ok {
		t.Error("the crosshair stays after the pointer left")
	}
	// A hidden tab is told nothing.
	lt.b.SetHidden(true)
	lt.a.movePointer(0, 0.4, 0.5)
	lt.b.SetHidden(false)
	lt.b.w.Frame()
	if _, _, ok := lt.b.chart.SyncedCrosshair(); ok {
		t.Error("a tab that was hidden shows the crosshair it missed")
	}
	// The setting off: nothing.
	off := false
	lt.prefs.Change(func(p *Prefs) bool { p.CrosshairAcrossWindows = &off; return true })
	lt.a.movePointer(0, 0.6, 0.5)
	lt.frames()
	if _, _, ok := lt.b.chart.SyncedCrosshair(); ok {
		t.Error("with the setting off the crosshair crosses windows")
	}
}

// The page has no link: nothing is published and nothing is taken.
func TestThePageHasNoLink(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	ts.SetLinkColor("Red")
	ts.setSymbol("X:NEW")
	ts.takeLink()
	ts.movePointer(0, 0.5, 0.5)
	if ts.link.sent || ts.link.cross != nil || ts.crossWindows() {
		t.Error("a shell without a link sent or took something")
	}
}

// The main menu of a desktop tab has "Sync crosshair across windows", a switch that is on at first and is
// kept in desktop.json; the page's menu hasn't.
func TestTheCrosshairSettingIsInTheMainMenu(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{})
	press(t, lt.a.w, "Main menu")
	if !lt.a.crossWindows() {
		t.Fatal("the setting is off at first")
	}
	press(t, lt.a.w, "Sync crosshair across windows")
	lt.a.w.Frame()
	var saved *bool
	lt.prefs.View(func(p *Prefs) { saved = p.CrosshairAcrossWindows })
	if saved == nil || *saved || lt.b.crossWindows() {
		t.Errorf("after the switch the setting is %v", saved)
	}
	ts, _ := bookShell(t, twoLayouts)
	press(t, ts.w, "Main menu")
	if _, ok := ts.w.Find("Sync crosshair across windows"); ok {
		t.Error("a shell without tabs has the setting")
	}
}

// The link is told things from other windows' goroutines while a tab lays itself out.
func TestTheLinkIsSafeOnManyGoroutines(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{Symbol: true})
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range 100 {
				lt.link.publish(linkEvent{Kind: linkSymbol, From: lt.a.Shell, Color: "Red", Symbol: "S:" + strconv.Itoa(g*100+k)})
				lt.link.publish(linkEvent{Kind: linkCross, From: lt.a.Shell, Cross: &linkCrosshair{T: int64(k)}})
				lt.b.SetLinkColor("Red")
				lt.prefs.Change(func(p *Prefs) bool { p.SideW = 200 + k; return true })
			}
		}()
	}
	for range 30 {
		lt.b.w.Frame()
		lt.c.w.Frame()
	}
	wg.Wait()
	lt.b.w.Frame()
	if sym := lt.b.shown.Symbol; len(sym) < 3 || sym[:2] != "S:" {
		t.Errorf("the linked tab shows %s", sym)
	}
}

// A tagged tab that is first shown after its group changed takes the group's last symbol and interval in
// its first frame; an untagged one, and one whose colour's switch is off, takes nothing.
func TestATabShownLaterTakesItsGroupsLast(t *testing.T) {
	lt := newLinkedTabs(t, LinkPrefs{Symbol: true, Interval: true})
	lt.a.setSymbol("X:ONE")
	lt.a.setSymbol("X:TWO")
	lt.a.setTf("4h")
	lt.frames()
	late := func(id, color string) *testShell {
		ts := openShellOn(t, lt.a.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
			c.Prefs, c.SharedPrefs, c.Link, c.LinkColor, c.LayoutID = nil, lt.prefs, lt.link, color, id
		})
		ts.w.Frame()
		return ts
	}
	if d := late("C", "Red"); d.shown.Symbol != "X:TWO" || d.shown.TF != "4h" {
		t.Errorf("the tab shown later is on %s %s, want X:TWO 4h", d.shown.Symbol, d.shown.TF)
	}
	lt.c.setSymbol("C:BACK") // lt.c is untagged: it shares layout C with the late tab and puts it back
	lt.frames()
	if d := late("C", ""); d.shown.Symbol != "C:BACK" {
		t.Errorf("an untagged tab shown later is on %s", d.shown.Symbol)
	}
	lt.switches(func(l *LinkPrefs) { l.Symbol = false })
	if d := late("C", "Red"); d.shown.Symbol != "C:BACK" || d.shown.TF != "4h" {
		t.Errorf("with the symbol's switch off the late tab is on %s %s", d.shown.Symbol, d.shown.TF)
	}
}

// A Go to time before 1970 crosses the link.
func TestALinkedRangeBefore1970(t *testing.T) {
	w := goToWait{ranged: true, from: -86400, to: 86400}
	if got := linkRangeOf(w); got != "-86400:86400" {
		t.Errorf("the range is carried as %q", got)
	}
}

// A tab that is hidden or closed while its crosshair shows in another takes it away there.
func TestAHiddenOrClosedTabsCrosshairGoes(t *testing.T) {
	for _, how := range []string{"hidden", "closed"} {
		lt := newLinkedTabs(t, LinkPrefs{})
		lt.a.movePointer(0, 0.5, 0.5)
		lt.b.w.Frame()
		lt.b.w.Frame()
		if _, _, ok := lt.b.chart.SyncedCrosshair(); !ok {
			t.Fatalf("%s: the other tab shows no crosshair to begin with", how)
		}
		if how == "hidden" {
			lt.a.SetHidden(true)
		} else {
			lt.a.Close()
		}
		lt.b.w.Frame()
		lt.b.w.Frame()
		if _, _, ok := lt.b.chart.SyncedCrosshair(); ok {
			t.Errorf("%s: the crosshair of a tab that is %s stays in the other", how, how)
		}
	}
}

package shell

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// openGridMenu opens the Layout setup menu with a click on its button.
func openGridMenu(t *testing.T, ts *testShell) {
	t.Helper()
	r := ts.headerItemRect("layout")
	if r.Empty() {
		t.Fatal("there is no Layout setup button")
	}
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	if !ts.host.IsOpen(&ts.gridMenu.popup) {
		t.Fatal("the click didn't open the menu")
	}
}

// gridButton is where the menu drew grid id's button, in px of the window.
func gridButton(t *testing.T, ts *testShell, id string) image.Rectangle {
	t.Helper()
	r, ok := ts.w.FindButtonIn(id, ts.gridMenu.popup.Rect())
	if !ok {
		t.Fatalf("no button %s in the menu", id)
	}
	return r
}

// openLayout is the open layout as the state has it.
func (ts *testShell) openLayoutNow() layouts.Open {
	var o layouts.Open
	ts.store.View(func(st *state.State) { o = layouts.OpenOf(st, "") })
	return o
}

// The button is in the header's right group, 38 × 38, before Save, Manage layouts, a separator and Settings (31.1).
func TestTheLayoutButtonIsInTheRightGroup(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Frame()
	r := ts.headerItemRect("layout")
	settings := button(t, ts.w, settingsName)
	if r.Dx() != 38 || r.Dy() != 38 || r.Max.X != ts.headerItemRect("save").Min.X || ts.headerItemRect("layouts").Max.X != settings.Min.X-separatorWidth {
		t.Errorf("Layout setup at %v, Settings at %v", r, settings)
	}
	if got := button(t, ts.w, "Layout setup"); got != r {
		t.Errorf("the button named Layout setup is at %v", got)
	}
}

// The button shows the open grid: a state whose browser layout is "2v", two columns, shows TradingView's
// 2h.
func TestTheLayoutButtonShowsTheOpenGrid(t *testing.T) {
	ts := openTestShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT"},{"symbol":"BINANCE:ETHUSDT"}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if ts.grid.GridID != "2h" || ts.grid.Grid.Picture != "2h" || ts.grid.Grid.Count != 2 {
		t.Errorf("the grid on screen is %q (%s, %d charts)", ts.grid.GridID, ts.grid.Grid.Picture, ts.grid.Grid.Count)
	}
}

// The menu lists TradingView's 55 grids in 13 rows by chart count, in its order (31.2).
func TestTheMenuListsTheGridsInOrder(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Frame()
	openGridMenu(t, ts)
	rows := map[int][]image.Rectangle{}
	var counts []int
	for _, g := range layouts.Grids {
		r := gridButton(t, ts, g.ID)
		if len(rows[g.Count]) == 0 {
			counts = append(counts, g.Count)
		}
		rows[g.Count] = append(rows[g.Count], r)
	}
	if !slices.Equal(counts, gridMenuRows) || len(layouts.Grids) != 55 {
		t.Fatalf("rows %v of %d grids", counts, len(layouts.Grids))
	}
	lastY := -1
	for _, n := range counts {
		rs := rows[n]
		for i := 1; i < len(rs); i++ {
			if rs[i].Min.X <= rs[i-1].Max.X {
				t.Errorf("row %d: button %d at %v isn't after %v", n, i, rs[i], rs[i-1])
			}
		}
		if rs[0].Min.Y <= lastY {
			t.Errorf("row %d at %v isn't under the one before", n, rs[0])
		}
		lastY = rs[0].Min.Y
	}
}

// Rows 41 apart in a card 428 wide; buttons 29 × 27 and 10 apart, the small ones 27 × 25 a pixel lower
// (31.2).
func TestTheMenusRowsAre41Apart(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Frame()
	openGridMenu(t, ts)
	card := ts.gridMenu.popup.Rect()
	if card.Dx() != 428 || card.Dy() != 747 {
		t.Errorf("the card is %v, want 428 × 747", card)
	}
	// Its left is on the button's left where the window has room, as on TradingView; here the button is
	// nearer the window's right edge than TradingView's (the header has fewer buttons at the right), so the
	// card keeps inside the window.
	if setup := ts.headerItemRect("layout"); card.Min.Y != 40 || card.Max.X > 1280 || card.Min.X > setup.Min.X {
		t.Errorf("the card is at %v, want under the button at %v, 2 below the header", card, setup)
	}
	s, two, twoV := gridButton(t, ts, "s"), gridButton(t, ts, "2h"), gridButton(t, ts, "2v")
	if s.Dx() != 29 || s.Dy() != 27 || s.Min != card.Min.Add(image.Pt(30, 14)) {
		t.Errorf("the one-chart button is %v in the card at %v", s, card.Min)
	}
	if two.Min.Y-s.Min.Y != 41 || twoV.Min.X-two.Max.X != 10 {
		t.Errorf("2h at %v, 2v at %v, s at %v", two, twoV, s)
	}
	small, before := gridButton(t, ts, "2-2-l"), gridButton(t, ts, "3-1")
	if small.Dx() != 27 || small.Dy() != 25 || small.Min.Y != before.Min.Y+1 || small.Min.X != before.Max.X+10 {
		t.Errorf("2-2-l at %v after 3-1 at %v", small, before)
	}
}

// The open grid's button is marked.
func TestTheOpenGridIsMarked(t *testing.T) {
	ts := openTestShell(t, `{"layout":"4","panes":[{},{},{},{}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Frame()
	openGridMenu(t, ts)
	for i, g := range layouts.Grids {
		if on := ts.gridMenu.grids[i].On; on != (g.ID == "4") {
			t.Errorf("%s marked %v", g.ID, on)
		}
	}
}

// A pick is one update of the layout: TradingView's id in the layout and the browser's in the mirror, a
// new pane for each chart the grid adds, with the active chart's symbol and interval and the first chart's
// indicators, not its look (decision 4).
func TestPickingAGridWritesOnce(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"BINANCE:ETHUSDT","tf":"4h","type":"line","indicators":[{"uid":"a","id":"rsi"}],"look":{"grid":"none"}}]}`,
		&memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	n := ts.changes(t)
	openGridMenu(t, ts)
	r := gridButton(t, ts, "2h")
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	if *n != 1 {
		t.Errorf("%d updates, want 1", *n)
	}
	if ts.host.IsOpen(&ts.gridMenu.popup) {
		t.Error("the menu stayed open after a pick")
	}
	o := ts.openLayoutNow()
	if o.Grid != "2h" || len(o.Panes) != 2 {
		t.Fatalf("the layout is %q with %d panes", o.Grid, len(o.Panes))
	}
	var mirror string
	ts.store.View(func(st *state.State) {
		if st.Layout != nil {
			mirror = *st.Layout
		}
	})
	if mirror != "2v" {
		t.Errorf("the mirror's layout is %q, want the browser's 2v", mirror)
	}
	p := o.Panes[1]
	if p.Symbol == nil || *p.Symbol != "BINANCE:ETHUSDT" || p.TF == nil || *p.TF != "4h" {
		t.Errorf("the new pane is on %v %v", p.Symbol, p.TF)
	}
	if len(p.Indicators) != 1 || *p.Indicators[0].ID != "rsi" {
		t.Errorf("the new pane's indicators are %v", ids(p.Indicators))
	}
	if p.Type != nil || p.Look != nil {
		t.Errorf("the new pane took the first's chart settings: %v %v", p.Type, p.Look)
	}
}

// Each switch writes the layout's sync in one update; symbol and crosshair reach the browser's settings.
func TestTheSyncSwitchesWrite(t *testing.T) {
	ts := openTestShell(t, `{"layout":"2v","panes":[{},{}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	n := ts.changes(t)
	for i, row := range syncRows {
		was := []bool{false, false, true, false, false}[i]
		ts.setSyncFlag(row.flag, !was)
		if *n != i+1 {
			t.Errorf("%s: %d updates", row.flag, *n)
		}
	}
	o := ts.openLayoutNow()
	if s := o.Sync; !s.Symbol || !s.Interval || s.Crosshair || !s.Time || !s.DateRange {
		t.Errorf("the layout's sync is %+v", s)
	}
	ts.store.View(func(st *state.State) {
		if st.Settings == nil || st.Settings.SyncSymbol == nil || !*st.Settings.SyncSymbol || st.Settings.SyncCrosshair == nil || *st.Settings.SyncCrosshair {
			t.Errorf("the browser's settings are %+v", st.Settings)
		}
	})
	// A click on a switch in the menu writes too.
	openGridMenu(t, ts)
	ts.w.Frame()
	r, ok := ts.w.FindButtonIn("Crosshair", ts.gridMenu.popup.Rect())
	if !ok {
		t.Fatal("no Crosshair switch")
	}
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	if !ts.openLayoutNow().Sync.Crosshair {
		t.Error("a click on Crosshair didn't turn it on")
	}
}

// With one chart the switches change nothing.
func TestTheSyncSwitchesAreDisabledWithOneChart(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	openGridMenu(t, ts)
	ts.w.Frame()
	n := ts.changes(t)
	r, ok := ts.w.FindButtonIn("Symbol", ts.gridMenu.popup.Rect())
	if !ok {
		t.Fatal("no Symbol switch")
	}
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	ts.w.Frame()
	if *n != 0 || ts.gridMenu.sync[0].sw.On {
		t.Errorf("%d updates, the switch on %v", *n, ts.gridMenu.sync[0].sw.On)
	}
}

// A layout that doesn't say has Crosshair on and the rest off (31.3).
func TestCrosshairIsOnInANewLayout(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if s := ts.grid.Sync; !s.Crosshair || s.Symbol || s.Interval || s.Time || s.DateRange {
		t.Errorf("a new layout's sync is %+v", s)
	}
	openGridMenu(t, ts)
	ts.w.Frame()
	for i, sw := range ts.gridMenu.sync {
		if sw.sw.On != (i == 2) {
			t.Errorf("%s is %v", syncRows[i].name, sw.sw.On)
		}
	}
}

// Esc closes the menu.
func TestTheMenuClosesOnEsc(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Frame()
	openGridMenu(t, ts)
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.host.IsOpen(&ts.gridMenu.popup) {
		t.Error("Esc didn't close the menu")
	}
}

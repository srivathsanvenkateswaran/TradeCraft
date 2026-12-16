package shell

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// The names of a row's star, which the kit gives it.
const starAdd, starRemove = "Add to favorites", "Remove from favorites"

// starOf is the middle of the star of the interval menu's row called name: 24 dp, 6 from the row's right.
func starOf(t *testing.T, ts *testShell, name string) (x, y float32) {
	t.Helper()
	r := button(t, ts.w, name)
	return float32(r.Max.X - 18), float32(r.Min.Y+r.Max.Y) / 2
}

// tfItem is the interval menu's item of tf.
func (ts *testShell) tfItem(t *testing.T, tf string) *kit.MenuItem {
	t.Helper()
	i := slices.Index(ts.tfMenu.tfs, tf)
	if i < 0 {
		t.Fatalf("the interval menu has no row for %s", tf)
	}
	return &ts.tfMenu.menu.Items[i]
}

func TestIntervalMenu(t *testing.T) {
	ts := headerShell(t, "")
	press(t, ts.w, "Chart interval")
	if !ts.header.more.Open {
		t.Error("the menu's button isn't drawn as open")
	}
	// tradingview.com's sections and order, with the intervals TradeCraft loads.
	var got []string
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(ts.tfMenu.menu.Rect()) {
			got = append(got, x.Text)
		}
	}
	want := []string{
		"SECONDS", "1 second", "5 seconds", "10 seconds", "15 seconds", "30 seconds", "45 seconds",
		"MINUTES", "1 minute", "3 minutes", "5 minutes", "15 minutes", "30 minutes", "45 minutes",
		"HOURS", "1 hour", "2 hours", "3 hours", "4 hours",
		"DAYS", "1 day", "1 week", "1 month",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the menu says\n%v, want\n%v", got, want)
	}
	// The current interval is the picked row.
	for i, tf := range ts.tfMenu.tfs {
		if it := ts.tfMenu.menu.Items[i]; tf != "" && it.Picked != (tf == "1D") {
			t.Errorf("the row %s is picked: %v", tf, it.Picked)
		}
	}

	press(t, ts.w, "45 minutes")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if tf := ts.stateTf(); tf != "45m" {
		t.Errorf("after a click on 45 minutes the state's tf is %q", tf)
	}
	if _, ok := ts.w.FindButton("45 minutes"); ok || ts.header.more.Open {
		t.Error("the menu is still open after a pick")
	}
	if calls := ts.data.calls(); calls[len(calls)-1].Tf != "45m" {
		t.Errorf("the last load asked for %+v", calls[len(calls)-1])
	}
	button(t, ts.w, "45m") // not starred: its own button

	// Esc closes it, and so does a second click on its button.
	press(t, ts.w, "Chart interval")
	if !ts.tfItem(t, "45m").Picked || ts.tfItem(t, "1D").Picked {
		t.Error("opened again, the menu's picked row isn't 45 minutes")
	}
	button(t, ts.w, "1 hour")
	ts.w.Press(key.NameEscape, 0)
	if _, ok := ts.w.FindButton("1 hour"); ok {
		t.Error("Esc left the menu open")
	}
	press(t, ts.w, "Chart interval")
	press(t, ts.w, "Chart interval")
	if _, ok := ts.w.FindButton("1 hour"); ok {
		t.Error("a click on the menu's button left it open")
	}
}

func TestStarringAnInterval(t *testing.T) {
	ts := headerShell(t, "")
	if favs := ts.savedFavourites(t); favs != nil {
		t.Fatalf("a new state has favourites %v", favs)
	}
	press(t, ts.w, "Chart interval")
	// The seven defaults have their stars filled; a row that isn't starred shows its star under the
	// pointer only.
	for _, tf := range ts.tfMenu.tfs {
		if tf != "" && ts.tfItem(t, tf).On != slices.Contains(defaultFavourites, tf) {
			t.Errorf("the star of %s is on: %v", tf, ts.tfItem(t, tf).On)
		}
	}
	if _, ok := ts.w.FindButton(starAdd); ok {
		t.Error("a star that isn't on shows without the pointer")
	}
	x, y := starOf(t, ts, "45 minutes")
	ts.w.Move(x-60, y)
	if _, ok := ts.w.FindButton(starAdd); !ok {
		t.Error("the row under the pointer doesn't show its star")
	}
	ts.w.Move(x, y)
	ts.w.Advance(600 * time.Millisecond)
	if _, ok := ts.w.Find(starAdd); !ok {
		t.Error("the star has no tooltip")
	}
	ts.w.Click(x, y)
	ts.w.Frame()
	if favs := ts.savedFavourites(t); !slices.Equal(favs, []string{"1m", "5m", "15m", "45m", "1h", "4h", "1D", "1W"}) {
		t.Errorf("after starring 45m the state has %v", favs)
	}
	if tf := ts.stateTf(); tf != "" {
		t.Errorf("starring chose the interval: the state's tf is %q", tf)
	}
	// The menu stays open with the star filled, and the header has the button between 15m and 1h.
	button(t, ts.w, "45 minutes")
	if !ts.tfItem(t, "45m").On {
		t.Error("after starring, the star of 45 minutes isn't on")
	}
	a, b, c := button(t, ts.w, "15m"), button(t, ts.w, "45m"), button(t, ts.w, "1h")
	if b.Min.X != a.Max.X || c.Min.X != b.Max.X {
		t.Errorf("45m is at %v, 15m at %v, 1h at %v", b, a, c)
	}

	// Unstar 1m: its button goes.
	x, y = starOf(t, ts, "1 minute")
	ts.w.Click(x, y)
	ts.w.Frame()
	if favs := ts.savedFavourites(t); !slices.Equal(favs, []string{"5m", "15m", "45m", "1h", "4h", "1D", "1W"}) {
		t.Errorf("after unstarring 1m the state has %v", favs)
	}
	if _, ok := ts.w.FindButton("1m"); ok || ts.tfItem(t, "1m").On {
		t.Error("1m still has a button or a filled star")
	}
	if r := button(t, ts.w, "5m"); r.Min.X != 235 {
		t.Errorf("5m is at %v, want first", r)
	}
	// A star that a browser tab takes away goes from the open menu too.
	ts.setFavourite("5m", false)
	ts.w.Frame()
	if ts.tfItem(t, "5m").On {
		t.Error("5m was unstarred elsewhere and its star is still on")
	}
	// Every one unstarred: the list is saved empty, not left out, so the defaults don't come back.
	for _, tf := range []string{"15m", "45m", "1h", "4h", "1D", "1W"} {
		ts.setFavourite(tf, false)
	}
	ts.w.Frame()
	if favs := ts.savedFavourites(t); favs == nil || len(favs) != 0 || len(ts.favourites()) != 0 {
		t.Errorf("with every interval unstarred the state has %v and the header %v", favs, ts.favourites())
	}
}

// The keyboard in the interval menu: the first arrow lands on the interval on screen, Enter picks, Tab
// stays in the menu and stops at a row's star, where Enter stars or unstars and leaves the menu open.
func TestIntervalMenuKeys(t *testing.T) {
	ts := headerShell(t, "")
	press(t, ts.w, "Chart interval")
	ts.w.Press(key.NameDownArrow, 0) // 1 day, the picked row
	ts.w.Press(key.NameDownArrow, 0) // 1 week
	ts.w.Press(key.NameReturn, 0)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if tf := ts.stateTf(); tf != "1W" || ts.tfMenu.menu.IsOpen(&ts.host) {
		t.Fatalf("Down, Down, Enter from 1 day: the state's tf is %q, the menu open %v", tf, ts.tfMenu.menu.IsOpen(&ts.host))
	}

	press(t, ts.w, "Chart interval")
	ts.w.Press(key.NameUpArrow, 0) // 1 week, the picked row
	ts.w.Press(key.NameUpArrow, 0) // 1 day
	ts.w.Press(key.NameTab, 0)     // its star
	if ts.header.more.Focused() || ts.header.kind.Focused() || ts.header.menu.Focused() {
		t.Error("Tab left the menu for the header")
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if favs := ts.savedFavourites(t); !slices.Equal(favs, []string{"1m", "5m", "15m", "1h", "4h", "1W"}) {
		t.Errorf("Enter on the star of 1 day left the favourites %v", favs)
	}
	if !ts.tfMenu.menu.IsOpen(&ts.host) || ts.stateTf() != "1W" || ts.tfItem(t, "1D").On {
		t.Errorf("after Enter on a star: the menu open %v, the state's tf %q, the star on %v", ts.tfMenu.menu.IsOpen(&ts.host), ts.stateTf(), ts.tfItem(t, "1D").On)
	}
	ts.w.Press(key.NameReturn, 0) // again: starred
	ts.w.Frame()
	if favs := ts.savedFavourites(t); !slices.Contains(favs, "1D") {
		t.Errorf("a second Enter on the star left the favourites %v", favs)
	}
	// Shift+Tab is back on the row, where Enter picks it.
	ts.w.Press(key.NameTab, key.ModShift)
	ts.w.Press(key.NameReturn, 0)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if tf := ts.stateTf(); tf != "1D" || ts.tfMenu.menu.IsOpen(&ts.host) {
		t.Errorf("Enter on the row 1 day: the state's tf is %q, the menu open %v", tf, ts.tfMenu.menu.IsOpen(&ts.host))
	}
}

// The keyboard in the main menu: Enter on the theme's row is its switch and leaves the menu open, Enter on
// Help opens the README.
func TestMainMenuKeys(t *testing.T) {
	ts := headerShell(t, "")
	var opened []string
	ts.cfg.OpenURL = func(u string) { opened = append(opened, u) }
	press(t, ts.w, "Main menu")
	ts.w.Press(key.NameDownArrow, 0) // Help
	ts.w.Press(key.NameDownArrow, 0) // Dark theme
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if ts.th.Tokens.Name != theme.Light.Name || !ts.mainMenu.menu.IsOpen(&ts.host) || ts.mainMenu.menu.Items[ts.mainMenu.dark].On {
		t.Errorf("Enter on Dark theme: the theme is %q, the menu open %v, the switch on %v",
			ts.th.Tokens.Name, ts.mainMenu.menu.IsOpen(&ts.host), ts.mainMenu.menu.Items[ts.mainMenu.dark].On)
	}
	ts.w.Press(key.NameTab, 0) // About TradeCraft (about.go)
	ts.w.Press(key.NameTab, 0) // round to Help: the focus stays in the menu
	if ts.header.menu.Focused() || ts.header.symbol.Focused() {
		t.Error("Tab left the menu for the header")
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !slices.Equal(opened, []string{helpURL}) || ts.mainMenu.menu.IsOpen(&ts.host) {
		t.Errorf("Enter on Help opened %v and left the menu open: %v", opened, ts.mainMenu.menu.IsOpen(&ts.host))
	}
}

// A menu higher than the window scrolls with the wheel. It opens with the interval on screen in view.
func TestIntervalMenuScrolls(t *testing.T) {
	// With the room it needs it is 2 dp under the header, as tradingview.com's in a window that it fits in,
	// as high as its rows, and all of them show. It needs no margin to the window's bottom for that.
	for _, height := range []int{900, 40 + 19*32 + 4*24 + 3*13 + 12} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(800, height), 1)
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		press(t, ts.w, "Chart interval")
		if card := ts.tfMenu.menu.Rect(); card.Min.Y != 40 || card.Dy() != 19*32+4*24+3*13+12 {
			t.Errorf("in a window %d high the menu is at %v", height, card)
		}
		button(t, ts.w, "1 second")
		button(t, ts.w, "1 month")
	}

	// Too high for the window, it has all of the window's height, over the header, as tradingview.com's.
	ts := openTestShell(t, `{"panes":[{"tf":"1D"}]}`, &memPrefs{}, image.Pt(800, 400), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, "Chart interval")
	ts.w.Frame()
	card := ts.tfMenu.menu.Rect()
	if card.Min.Y != 0 || card.Max.Y != 400 {
		t.Fatalf("the menu is at %v in a window 400 high", card)
	}
	// 1 day, the interval on screen, is near the end of a list that doesn't fit: it shows, the start doesn't.
	if r := button(t, ts.w, "1 day"); r.Min.Y < card.Min.Y || r.Max.Y > card.Max.Y {
		t.Errorf("the picked row is at %v in the card %v", r, card)
	}
	if r, ok := ts.w.FindButton("1 second"); ok && r.Overlaps(card) {
		t.Errorf("the first row shows at %v in a menu scrolled to its picked row", r)
	}
	// The wheel brings the start back.
	ts.w.Scroll(float32(card.Min.X+50), 200, 0, -5000)
	ts.w.Frame()
	if r := button(t, ts.w, "1 second"); r.Min.Y < card.Min.Y || r.Max.Y > card.Max.Y {
		t.Errorf("scrolled to the start, 1 second is at %v in the card %v", r, card)
	}
}

package shell

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
)

// starOf is the middle of the star of the interval menu's row called name.
func starOf(t *testing.T, ts *testShell, name string) (x, y float32) {
	t.Helper()
	r := button(t, ts.w, name)
	return float32(r.Max.X - 18), float32(r.Min.Y+r.Max.Y) / 2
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
		if r := ts.tfMenu.popup.Rect(); x.Bounds.In(r) {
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
	for _, r := range ts.tfMenu.rows {
		if r.row.On != (r.tf == "1D") {
			t.Errorf("the row %s is on: %v", r.tf, r.row.On)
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
	hour := button(t, ts.w, "1 hour")
	ts.w.Move(float32(hour.Min.X+20), float32(hour.Min.Y+16))
	ts.w.Frame()
	if !ts.tfMenu.row("1h").row.Hovered() {
		t.Fatal("the row under the pointer isn't hovered")
	}
	ts.w.Press(key.NameEscape, 0)
	if _, ok := ts.w.FindButton("1 hour"); ok {
		t.Error("Esc left the menu open")
	}
	// A row that the menu closed under isn't drawn as hovered when the menu opens again.
	press(t, ts.w, "Chart interval")
	if ts.tfMenu.row("1h").row.Hovered() {
		t.Error("the row is still hovered after the menu was closed and opened again")
	}
	press(t, ts.w, "Chart interval")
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
	// A row that isn't starred shows its star under the pointer only.
	row := ts.tfMenu.row("45m")
	if row.starShown {
		t.Error("45 minutes shows its star without the pointer")
	}
	x, y := starOf(t, ts, "45 minutes")
	ts.w.Move(x-60, y)
	ts.w.Frame()
	if !row.starShown || row.starred {
		t.Errorf("under the pointer: star shown %v, starred %v", row.starShown, row.starred)
	}
	ts.w.Move(x, y)
	ts.w.Advance(600 * time.Millisecond)
	if _, ok := ts.w.Find("Add to favorites"); !ok {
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
	// The menu stays open, and the header has the button between 15m and 1h.
	button(t, ts.w, "45 minutes")
	if !row.starred || !row.starShown {
		t.Errorf("after starring: starred %v, shown %v", row.starred, row.starShown)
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
	if _, ok := ts.w.FindButton("1m"); ok {
		t.Error("1m still has a button")
	}
	if r := button(t, ts.w, "5m"); r.Min.X != 197 {
		t.Errorf("5m is at %v, want first", r)
	}
	// Every one unstarred: the list is saved empty, not left out, so the defaults don't come back.
	for _, tf := range []string{"5m", "15m", "45m", "1h", "4h", "1D", "1W"} {
		ts.setFavourite(tf, false)
	}
	ts.w.Frame()
	if favs := ts.savedFavourites(t); favs == nil || len(favs) != 0 || len(ts.favourites()) != 0 {
		t.Errorf("with every interval unstarred the state has %v and the header %v", favs, ts.favourites())
	}
}

// A menu higher than the window scrolls with the wheel and keeps its rows inside the window.
func TestIntervalMenuScrolls(t *testing.T) {
	// With the room it needs it is 4 dp under the header, as high as its rows, and doesn't scroll.
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(800, 900), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, "Chart interval")
	if card := ts.tfMenu.popup.Rect(); card.Min.Y != 42 || card.Dy() != 19*32+4*24+3*13+12 || ts.tfMenu.most != 0 {
		t.Errorf("in a window 900 high the menu is at %v and scrolls by %d", card, ts.tfMenu.most)
	}

	ts = openTestShell(t, "", &memPrefs{}, image.Pt(800, 400), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, "Chart interval")
	card := ts.tfMenu.popup.Rect()
	if card.Max.Y > 400-8 || card.Min.Y < 8 {
		t.Fatalf("the menu is at %v in a window 400 high", card)
	}
	if _, ok := ts.w.FindButton("1 month"); ok {
		t.Error("the last row shows in a menu that can't hold it")
	}
	first := button(t, ts.w, "1 second")
	ts.w.Scroll(float32(card.Min.X+50), 200, 0, 64)
	ts.w.Frame()
	if r := button(t, ts.w, "10 seconds"); r.Min.Y != first.Min.Y {
		t.Errorf("after the wheel went 64 down, 10 seconds is at %v; 1 second was at %v", r, first)
	}
	ts.w.Scroll(float32(card.Min.X+50), 200, 0, 5000)
	ts.w.Frame()
	if r := button(t, ts.w, "1 month"); r.Max.Y != card.Max.Y-6 {
		t.Errorf("scrolled to the end, 1 month is at %v in the card %v", r, card)
	}
}

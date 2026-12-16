package shell

import (
	"encoding/json"
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// button is where the button called name is, which the test fails without.
func button(t *testing.T, w *kittest.Window, name string) image.Rectangle {
	t.Helper()
	r, ok := w.FindButton(name)
	if !ok {
		t.Fatalf("there is no button %q", name)
	}
	return r
}

// press clicks the middle of the button called name.
func press(t *testing.T, w *kittest.Window, name string) {
	t.Helper()
	r := button(t, w, name)
	w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
}

// headerShell is a shell on stateJSON with its first chart on screen.
func headerShell(t *testing.T, stateJSON string) *testShell {
	t.Helper()
	ts := openTestShell(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts
}

// waitForSources waits for the answer to the question about the data sources that the last load's end
// asked, and lays out the frame that shows it.
func waitForSources(t *testing.T, ts *testShell) {
	t.Helper()
	for ts.header.checks.Pending() != "" {
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the data sources' answer didn't wake the window")
		}
	}
	ts.w.Frame()
}

// onTfs is the intervals whose header button is drawn as the current one.
func (ts *testShell) onTfs() []string {
	var on []string
	for _, b := range ts.header.shownTfs {
		if b.area.On {
			on = append(on, b.tf)
		}
	}
	return on
}

// stateTf is the timeframe of the state's first pane, or "".
func (ts *testShell) stateTf() string {
	tf := ""
	ts.store.View(func(st *state.State) {
		if len(st.Panes) > 0 && st.Panes[0].TF != nil {
			tf = *st.Panes[0].TF
		}
	})
	return tf
}

// savedFavourites is the state's settings.favoriteTfs, or nil when it has none.
func (ts *testShell) savedFavourites(t *testing.T) []string {
	t.Helper()
	var favs []string
	ts.store.View(func(st *state.State) {
		if st.Settings == nil || st.Settings.Extra[favouritesKey] == nil {
			return
		}
		if err := json.Unmarshal(st.Settings.Extra[favouritesKey], &favs); err != nil {
			t.Fatalf("settings.%s is %s", favouritesKey, st.Settings.Extra[favouritesKey])
		}
	})
	return favs
}

func TestHeaderShowsTheState(t *testing.T) {
	ts := headerShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"4h"}]}`)
	button(t, ts.w, "BTCUSDT")
	// The starred intervals in the order of their length, then the button that opens the menu.
	x := 0
	for _, name := range []string{"Main menu", "BTCUSDT", "1m", "5m", "15m", "1h", "4h", "D", "W", "Chart interval"} {
		r := button(t, ts.w, name)
		if r.Min.X < x {
			t.Errorf("%q is at %v, left of the button before it", name, r)
		}
		x = r.Max.X
	}
	if on := ts.onTfs(); !slices.Equal(on, []string{"4h"}) {
		t.Errorf("on 4h the buttons that are on: %v", on)
	}

	// An interval that isn't starred gets a button of its own after the starred ones, as on tradingview.com.
	ts.setTf("7m")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	extra, w, more := button(t, ts.w, "7m"), button(t, ts.w, "W"), button(t, ts.w, "Chart interval")
	if extra.Min.X != w.Max.X || more.Min.X != extra.Max.X {
		t.Errorf("7m is at %v, between W at %v and the menu's button at %v", extra, w, more)
	}
	if on := ts.onTfs(); !slices.Equal(on, []string{"7m"}) {
		t.Errorf("on 7m the buttons that are on: %v", on)
	}
	// It stays when a starred interval is chosen, until another unstarred one takes its place.
	press(t, ts.w, "1h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	button(t, ts.w, "7m")
	if on := ts.onTfs(); !slices.Equal(on, []string{"1h"}) {
		t.Errorf("on 1h the buttons that are on: %v", on)
	}

	// A symbol with another ticker.
	ts.setSymbol("US:AAPL")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	button(t, ts.w, "AAPL")
}

func TestIntervalButtons(t *testing.T) {
	ts := headerShell(t, "")
	press(t, ts.w, "1h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if tf := ts.stateTf(); tf != "1h" {
		t.Errorf("after a click on 1h the state's tf is %q", tf)
	}
	calls := ts.data.calls()
	if last := calls[len(calls)-1]; last.Tf != "1h" || last.Symbol != defaultSymbol {
		t.Errorf("the load after the click asked for %+v", last)
	}
	if on := ts.onTfs(); !slices.Equal(on, []string{"1h"}) {
		t.Errorf("the buttons that are on: %v", on)
	}
	// The interval on screen again loads nothing.
	press(t, ts.w, "1h")
	ts.w.Frame()
	if n := len(ts.data.calls()); n != len(calls) {
		t.Errorf("a click on the current interval made %d more loads", n-len(calls))
	}
}

func TestFavouritesFromTheState(t *testing.T) {
	// As saved, in the order of their length; what isn't an interval is left out.
	ts := headerShell(t, `{"settings":{"favoriteTfs":["1W","3m","nope",5,"45m","3m"]}}`)
	if got := ts.favourites(); !slices.Equal(got, []string{"3m", "45m", "1W"}) {
		t.Errorf("favourites: %v", got)
	}
	button(t, ts.w, "3m")
	button(t, ts.w, "45m")
	if _, ok := ts.w.FindButton("1h"); ok {
		t.Error("1h has a button without being starred")
	}
	// The current one, 1D, isn't starred and has its button after them.
	if d, w := button(t, ts.w, "D"), button(t, ts.w, "W"); d.Min.X != w.Max.X {
		t.Errorf("D is at %v, W at %v", d, w)
	}

	// No key: today's seven. Not a list: the same.
	for _, js := range []string{"", `{"settings":{"theme":"dark"}}`, `{"settings":{"favoriteTfs":"1h"}}`} {
		ts := headerShell(t, js)
		if got := ts.favourites(); !slices.Equal(got, defaultFavourites) {
			t.Errorf("with %s the favourites are %v", js, got)
		}
	}

	// An empty list: one button with the current interval, which opens the menu.
	ts = headerShell(t, `{"settings":{"favoriteTfs":[]}}`)
	if len(ts.favourites()) != 0 {
		t.Errorf("favourites: %v", ts.favourites())
	}
	if _, ok := ts.w.FindButton("Chart interval"); ok {
		t.Error("with nothing starred there is a button with only a chevron")
	}
	// It is 37 dp wide at least, as tradingview.com's: "D" with its 10 dp at each side is less.
	if r := button(t, ts.w, "D"); r.Dx() != 37 || r.Min.X != 235 {
		t.Errorf("the lone interval button is at %v, want 37 wide from 235", r)
	}
	press(t, ts.w, "D")
	button(t, ts.w, "45 minutes")

	// A change made in a browser tab reaches the header.
	ts = headerShell(t, "")
	if err := ts.store.Patch("http", map[string]json.RawMessage{"settings": json.RawMessage(`{"favoriteTfs":["2h"]}`)}); err != nil {
		t.Fatal(err)
	}
	ts.w.Frame()
	button(t, ts.w, "2h")
	if _, ok := ts.w.FindButton("1m"); ok {
		t.Error("1m still has a button")
	}
}

func TestThemeSwitch(t *testing.T) {
	ts := headerShell(t, "")
	press(t, ts.w, "Main menu")
	dark := button(t, ts.w, "Dark theme")
	if !ts.mainMenu.menu.Items[ts.mainMenu.dark].On {
		t.Error("in the dark theme the switch is off")
	}
	press(t, ts.w, "Dark theme")
	var saved string
	ts.store.View(func(st *state.State) {
		if st.Settings != nil && st.Settings.Theme != nil {
			saved = *st.Settings.Theme
		}
	})
	if saved != "light" || ts.th.Tokens.Name != "light" || ts.chart.Theme.Bg != theme.Light.Bg {
		t.Errorf("after the switch: settings.theme %q, the kit's theme %q, the chart's background %v", saved, ts.th.Tokens.Name, ts.chart.Theme.Bg)
	}
	// The menu stays open, as tradingview.com's does, with the switch off.
	if again := button(t, ts.w, "Dark theme"); again != dark || ts.mainMenu.menu.Items[ts.mainMenu.dark].On {
		t.Errorf("after the switch the row is at %v (was %v), on %v", again, dark, ts.mainMenu.menu.Items[ts.mainMenu.dark].On)
	}
	press(t, ts.w, "Dark theme")
	if ts.th.Tokens.Name != "dark" {
		t.Errorf("a second click left the theme %q", ts.th.Tokens.Name)
	}
	// A click on the menu's button closes it.
	press(t, ts.w, "Main menu")
	if _, ok := ts.w.FindButton("Dark theme"); ok {
		t.Error("the menu is still open")
	}
}

func TestHelpOpensTheReadme(t *testing.T) {
	ts := headerShell(t, "")
	var opened []string
	ts.cfg.OpenURL = func(u string) { opened = append(opened, u) }
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Help")
	if !slices.Equal(opened, []string{helpURL}) {
		t.Errorf("Help opened %v", opened)
	}
	if _, ok := ts.w.FindButton("Help"); ok {
		t.Error("the menu is still open after Help")
	}
}

func TestStatusDot(t *testing.T) {
	if got := (&header{}).status(); got.level != sourcesUnknown {
		t.Errorf("before the first load the status is %+v", got)
	}
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.data.setSources(map[string]Source{"binance": {OK: true}, "yahoo": {OK: true}}, nil)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	if got := ts.header.status(); got.level != sourcesOK || got.tip != "All data sources responding" {
		t.Errorf("with every source working the status is %+v", got)
	}
	if col := ts.statusColour(); col != ts.th.Up {
		t.Errorf("the dot is %v, want the up colour", col)
	}
	// The dot is 9 dp, in the middle of the box at the header's right end; its tooltip says the status.
	dot := ts.header.dotRect
	if dot != image.Rect(1280-38, 0, 1280, 38) {
		t.Errorf("the status is at %v", dot)
	}
	ts.w.Move(float32(dot.Min.X+dot.Max.X)/2, 19)
	ts.w.Advance(600 * time.Millisecond)
	if _, ok := ts.w.Find("All data sources responding"); !ok {
		t.Error("no tooltip on the status dot")
	}

	// One failing: amber, and its name. The status is asked again when the next load ends.
	ts.data.setSources(map[string]Source{"yahoo": {Error: "timeout"}, "binance": {OK: true}, "stooq": {}}, nil)
	ts.setTf("1h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	if got := ts.header.status(); got.level != sourcesFailing || got.tip != "Some sources are failing (stooq, yahoo); fallbacks are in use." {
		t.Errorf("with two sources failing the status is %+v", got)
	}
	if col := ts.statusColour(); col != theme.Hex("#f7a600") {
		t.Errorf("the dot is %v, want amber", col)
	}
	// The sources can't be asked: down.
	ts.data.setSources(nil, errors.New("offline"))
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	if got := ts.header.status(); got.level != sourcesDown || got.tip != "The local server is not responding. Is it still running?" {
		t.Errorf("when the sources can't be asked the status is %+v", got)
	}
	if col := ts.statusColour(); col != ts.th.Down {
		t.Errorf("the dot is %v, want the down colour", col)
	}
}

// The question about the data sources is asked after the load's bars are on screen and doesn't hold them
// back: with Data over HTTP it is a second round trip.
func TestSourcesAreAskedAfterTheLoad(t *testing.T) {
	gate := make(chan struct{})
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.data.mu.Lock()
	ts.data.sourcesGate = gate
	ts.data.mu.Unlock()
	ts.setTf("1h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if d := ts.chart.Data(); d == nil || d.Tf != "1h" || len(d.Bars) == 0 {
		t.Fatal("the bars aren't on screen while the data sources are being asked")
	}
	if ts.header.checks.Pending() == "" {
		t.Fatal("the data sources weren't asked when the load ended")
	}
	close(gate)
	waitForSources(t, ts)
	if got := ts.header.status(); got.level != sourcesOK {
		t.Errorf("after the answer the status is %+v", got)
	}
}

func TestTooltipsOnTheHeader(t *testing.T) {
	ts := headerShell(t, "")
	for _, tc := range []struct{ name, tip string }{
		{"BTCUSDT", "Symbol search"}, {"15m", "15 minutes"}, {"D", "1 day"}, {"Chart interval", "Chart interval"},
	} {
		ts.w.Move(700, 400)
		ts.w.Advance(time.Second)
		r := button(t, ts.w, tc.name)
		ts.w.Move(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
		ts.w.Advance(400 * time.Millisecond)
		if _, ok := ts.w.Find(tc.tip); ok {
			t.Errorf("%s: the tooltip is there before its delay", tc.name)
		}
		ts.w.Advance(200 * time.Millisecond)
		tip, ok := ts.w.Find(tc.tip)
		if !ok {
			t.Errorf("%s: no tooltip %q", tc.name, tc.tip)
			continue
		}
		// Under the button, in the middle of it.
		if mid := (tip.Min.X + tip.Max.X) / 2; tip.Min.Y < r.Max.Y || mid < (r.Min.X+r.Max.X)/2-2 || mid > (r.Min.X+r.Max.X)/2+2 {
			t.Errorf("%s: the tooltip's text is at %v, the button at %v", tc.name, tip, r)
		}
	}
	// The main menu's button has none, as on tradingview.com.
	if !ts.header.menu.Tip.IsZero() {
		t.Error("the main menu's button has a tooltip")
	}
}

// Tab isn't the shell's: Gio moves the focus with it, first to the main menu's button, where Enter is a
// click.
func TestTabReachesTheHeader(t *testing.T) {
	ts := headerShell(t, "")
	ts.w.Press(key.NameTab, 0)
	if !ts.header.menu.Focused() {
		t.Fatal("Tab didn't reach the main menu's button")
	}
	ts.w.Press(key.NameReturn, 0)
	button(t, ts.w, "Dark theme")
}

// Tab goes through the header's buttons and passes the data sources' dot by. In a window narrower than
// the header, a button that Tab reaches is scrolled into view.
func TestTabScrollsTheHeader(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(300, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	if ts.header.most == 0 {
		t.Fatal("at 300 the header doesn't scroll")
	}
	// The menu's button, the symbol, Compare, seven intervals, the interval menu's button, the chart type.
	for range 12 {
		ts.w.Press(key.NameTab, 0)
	}
	ts.w.Frame()
	if !ts.header.kind.Focused() {
		t.Fatal("the twelfth Tab didn't reach the chart-type button")
	}
	if r := button(t, ts.w, "Candles"); r.Min.X < 52 || r.Max.X > 300 || ts.header.scroll == 0 {
		t.Errorf("the focused chart-type button is at %v with the header at %d", r, ts.header.scroll)
	}
	// Once in view, the wheel moves the header although the button keeps the focus.
	at := ts.header.scroll
	ts.w.Move(150, 19)
	ts.w.Scroll(150, 19, -30, 0)
	ts.w.Frame()
	if ts.header.scroll != at-30 || !ts.header.kind.Focused() {
		t.Errorf("after the wheel the header is at %d, was %d", ts.header.scroll, at)
	}
	// The next Tab is the Indicators button, which comes into view.
	// (The pointer leaves first: while it is over the header, the arrows are buttons too.)
	ts.w.Move(150, 400)
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if r := button(t, ts.w, "Indicators"); !ts.header.inds.Focused() || r.Min.X < 52 || r.Max.X > 300 {
		t.Errorf("the twelfth Tab: the Indicators button is at %v, focused %v", r, ts.header.inds.Focused())
	}
	// Then the chevron of the templates' menu, Replay, Layout setup (Undo and Redo are disabled, and no stops),
	// and Settings is the header's last stop, at its right end.
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if !ts.tpl.ind.button.Focused() {
		t.Error("the thirteenth Tab didn't reach the templates' chevron")
	}
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if !ts.rp.button.Focused() {
		t.Error("the fourteenth Tab didn't reach Replay")
	}
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if !ts.gridMenu.button.Focused() {
		t.Error("the fifteenth Tab didn't reach Layout setup")
	}
	// Save and Manage layouts.
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if !ts.book.button.save.Focused() {
		t.Error("the sixteenth Tab didn't reach Save")
	}
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if !ts.book.button.more.Focused() {
		t.Error("the seventeenth Tab didn't reach Manage layouts")
	}
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if r := button(t, ts.w, settingsName); !ts.header.settings.Focused() || r.Max.X > 300 {
		t.Errorf("the eighteenth Tab didn't bring the Settings button into view: focused %v, at %v", ts.header.settings.Focused(), r)
	}
	// The dot is no stop: the next are the drawing column's buttons, which a narrow window keeps (30.8),
	// then three of the bottom bar's, which in a window this narrow has the ranges' menu button, the clock and ADJ.
	// Then the menu's button again and the symbol, back at the start.
	for _, it := range ts.bar.items {
		ts.w.Press(key.NameTab, 0)
		if !it.b.Focused() {
			t.Errorf("Tab didn't reach the column's %s", it.key)
		}
		if !it.b.ArrowTip.IsZero() {
			ts.w.Press(key.NameTab, 0)
			if !it.b.ArrowFocused() {
				t.Errorf("Tab didn't reach the strip of the column's %s", it.key)
			}
		}
	}
	ts.w.Press(key.NameTab, 0)
	if !ts.bottom.more.Focused() {
		t.Error("the fourteenth Tab didn't reach the bottom bar's Date Range button")
	}
	ts.w.Press(key.NameTab, 0)
	if !ts.bottom.clock.Focused() {
		t.Error("the fifteenth Tab didn't reach the clock")
	}
	ts.w.Press(key.NameTab, 0)
	if !ts.bottom.adj.area.Focused() {
		t.Error("the sixteenth Tab didn't reach ADJ")
	}
	ts.w.Press(key.NameTab, 0)
	if !ts.header.menu.Focused() {
		t.Error("the seventeenth Tab didn't come back to the main menu's button")
	}
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if r := button(t, ts.w, "BTCUSDT"); !ts.header.symbol.Focused() || r.Min.X < 52 {
		t.Errorf("the focused symbol button is at %v", r)
	}
}

// With the pointer over the header its scroll arrows show, and a button that Tab reaches is moved clear of
// them, not under them.
func TestTabRevealsClearOfTheArrows(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(300, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	ts.w.Move(150, 19)
	ts.w.Frame()
	checked := 0
	// The menu's button, the symbol, Compare, seven intervals, the interval menu's button, the chart type.
	for range 12 {
		ts.w.Press(key.NameTab, 0)
		ts.w.Frame()
		h := &ts.header
		name := ""
		switch {
		case h.symbol.Focused():
			name = h.symbol.Label
		case h.more.Focused():
			name = "Chart interval"
		default:
			for _, b := range h.shownTfs {
				if b.area.Focused() {
					name = b.area.Label
				}
			}
		}
		if name == "" {
			continue
		}
		left, right := 52, 300
		if h.scroll > 0 {
			left += scrollWidth
		}
		if h.scroll < h.most {
			right -= scrollWidth
		}
		if r := button(t, ts.w, name); r.Min.X < left || r.Max.X > right {
			t.Errorf("the focused %q is at %v with the header at %d of %d, under an arrow (clear is %d to %d)", name, r, h.scroll, h.most, left, right)
		}
		checked++
	}
	if checked < 9 {
		t.Errorf("Tab reached %d of the header's buttons", checked)
	}
}

func TestHeaderSizes(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, `{"panes":[{"tf":"1h"}]}`, &memPrefs{}, image.Pt(1280*scale, 800*scale), float32(scale))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		px := func(dp int) int { return dp * scale }
		rect := func(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(px(x0), px(y0), px(x1), px(y1)) }
		if r := button(t, ts.w, "Main menu"); r != rect(0, 0, 52, 38) {
			t.Errorf("%d×: the main menu's button is at %v", scale, r)
		}
		if r := button(t, ts.w, "BTCUSDT"); r != rect(56, 5, 184, 33) {
			t.Errorf("%d×: the symbol button is at %v", scale, r)
		}
		// After the symbol's 4 dp, Compare's 38, and a separator of 9: buttons of their text and 6 dp at each side, with
		// nothing between them, as high as the header.
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: float32(scale), PxPerSp: float32(scale)}}
		x := px(235)
		for _, name := range []string{"1m", "5m", "15m", "1h", "4h", "D", "W"} {
			r := button(t, ts.w, name)
			want := image.Rect(x, 0, x+ts.th.Measure(gtx, name, kit.Roomy).X+px(12), px(38))
			if r != want {
				t.Errorf("%d×: %s is at %v, want %v", scale, name, r, want)
			}
			x = r.Max.X
		}
		if r := button(t, ts.w, "Chart interval"); r != image.Rect(x, 0, x+px(24), px(38)) {
			t.Errorf("%d×: the menu's button is at %v, want 24 dp wide from %d", scale, r, x)
		}
		if r := ts.header.dotRect; r != rect(1280-38, 0, 1280, 38) {
			t.Errorf("%d×: the status is at %v", scale, r)
		}
		// The symbol's text starts 12 dp inside the pill.
		if r, ok := ts.w.Find("BTCUSDT"); !ok || r.Min.X != px(68) {
			t.Errorf("%d×: the symbol's text is at %v", scale, r)
		}

		// The interval menu: 196 dp wide under its button, rows of 32 dp that are 6 dp inside the card.
		press(t, ts.w, "Chart interval")
		card := ts.tfMenu.menu.Rect()
		more := button(t, ts.w, "Chart interval")
		if card.Dx() != px(196) || card.Min.X != more.Min.X {
			t.Errorf("%d×: the interval menu is at %v, its button at %v", scale, card, more)
		}
		if r := button(t, ts.w, "45 minutes"); r.Dy() != px(32) || r.Min.X != card.Min.X+px(6) || r.Max.X != card.Max.X-px(6) {
			t.Errorf("%d×: the row 45 minutes is at %v in the card %v", scale, r, card)
		}
		press(t, ts.w, "Chart interval")

		// The main menu: 260 dp wide to the right of its button, rows of 40 dp, a switch of 38 × 20.
		press(t, ts.w, "Main menu")
		card = ts.mainMenu.menu.Rect()
		// From the window's top, as tradingview.com's.
		if card.Dx() != px(260) || card.Min != image.Pt(px(53), 0) {
			t.Errorf("%d×: the main menu is at %v", scale, card)
		}
		row := button(t, ts.w, "Dark theme")
		if row.Dy() != px(40) || row.Min.X != card.Min.X+px(6) || row.Max.X != card.Max.X-px(6) {
			t.Errorf("%d×: the row Dark theme is at %v in the card %v", scale, row, card)
		}
	}
}

func TestNarrowWindowKeepsTheChart(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(700, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	// At 700 the rail and the side panel show too (PR 5): the chart has what they leave, down to the bottom bar.
	if r, side := ts.regions.chart, ts.regions.sideGap; r.Min != image.Pt(56, 42) || r.Max.Y != 761 || r.Max.X != side.Min.X || side.Empty() {
		t.Errorf("in a window 700 wide the chart is at %v, the side panel's gap at %v", r, side)
	}
	// Everything fits at 1021, with the templates' chevron, Replay after its separator, Undo and Redo, Layout setup, Save
	// and Manage layouts after its separator: nothing is left out and nothing scrolls.
	ts.w.Resize(image.Pt(1021, 800))
	ts.w.Frame()
	if r := ts.header.dotRect; r.Max.X != 1021 {
		t.Errorf("the status is at %v", r)
	}
	if ts.header.most != 0 {
		t.Errorf("at 1021 the header can scroll by %d", ts.header.most)
	}

	// Narrower than its content the header keeps every item and scrolls sideways, as tradingview.com's
	// does: by the wheel, and by an arrow at the edge that shows while the pointer is over the header.
	ts.w.Resize(image.Pt(300, 800))
	ts.w.Frame()
	if r := ts.regions.chart; r != image.Rect(56, 42, 300, 761) {
		t.Errorf("in a window 300 wide the chart is at %v", r)
	}
	if r := button(t, ts.w, "Main menu"); r != image.Rect(0, 0, 52, 38) {
		t.Errorf("the main menu's button is at %v", r)
	}
	most := ts.header.most
	if most <= 0 {
		t.Fatal("at 300 the header doesn't scroll")
	}
	if _, ok := ts.w.FindButton("Scroll right"); ok {
		t.Error("the arrow shows without the pointer over the header")
	}
	symbol := button(t, ts.w, "BTCUSDT")
	ts.w.Move(150, 19)
	ts.w.Frame()
	if r := button(t, ts.w, "Scroll right"); r != image.Rect(300-24, 0, 300, 38) {
		t.Errorf("the right arrow is at %v", r)
	}
	if _, ok := ts.w.FindButton("Scroll left"); ok {
		t.Error("there is a left arrow at the start")
	}
	ts.w.Scroll(150, 19, 40, 0)
	ts.w.Frame()
	if r := button(t, ts.w, "BTCUSDT"); r.Min.X != symbol.Min.X-40 {
		t.Errorf("after the wheel went 40 to the right the symbol is at %v, was %v", r, symbol)
	}
	if r := button(t, ts.w, "Scroll left"); r != image.Rect(52, 0, 76, 38) {
		t.Errorf("the left arrow is at %v", r)
	}
	// The arrows go when the pointer leaves the header.
	ts.w.Move(150, 400)
	ts.w.Frame()
	for _, name := range []string{"Scroll left", "Scroll right"} {
		if _, ok := ts.w.FindButton(name); ok {
			t.Errorf("%q shows without the pointer over the header", name)
		}
	}
	ts.w.Move(150, 19)
	ts.w.Frame()
	// The wheel's other direction is the chart's, not the header's.
	ts.w.Scroll(150, 19, 0, 40)
	ts.w.Frame()
	if ts.header.scroll != 40 {
		t.Errorf("a vertical wheel moved the header to %d", ts.header.scroll)
	}
	// An arrow moves the header by what shows between the arrows, 200 here: the second click is at the end.
	press(t, ts.w, "Scroll right")
	ts.w.Frame()
	if want := min(240, most); ts.header.scroll != want {
		t.Errorf("after the arrow the header is at %d, want %d", ts.header.scroll, want)
	}
	for range 3 { // the second click, or a third or fourth with Replay, Undo and Redo and the layouts, is at the end
		if ts.header.scroll < most {
			press(t, ts.w, "Scroll right")
			ts.w.Frame()
		}
	}
	if ts.header.scroll != most {
		t.Errorf("after the arrows the header is at %d of %d", ts.header.scroll, most)
	}
	if r := ts.header.dotRect; r.Max.X != 300 {
		t.Errorf("scrolled to the end the status is at %v", r)
	}
	if _, ok := ts.w.FindButton("Scroll right"); ok {
		t.Error("there is a right arrow at the end")
	}
	// Wider again, it is back at its start.
	ts.w.Resize(image.Pt(1280, 800))
	ts.w.Frame()
	if ts.header.scroll != 0 || ts.header.most != 0 {
		t.Errorf("at 1280 the header is at %d of %d", ts.header.scroll, ts.header.most)
	}
}

package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"sync/atomic"
	"testing"
	"time"
	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/indicators"

	"gioui.org/io/key"

	"tradecraft/internal/ta"
)

// noIndicators is a chart without indicators: no run starts, and the picker's list is all that asks Data.
const noIndicators = `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[]}]}`

// customX is a custom indicator as the server lists one.
var customX = ta.Def{ID: "custom:x", Name: "Squeeze of my own", Group: "Custom", Overlay: true}

// openPicker is a shell of size dp at scale with the Indicators dialog open, on the indicators defs gives
// (ta.All when nil).
func openPicker(t *testing.T, size image.Point, scale float32, defs func() []ta.Def) *testShell {
	t.Helper()
	ts := openTestShellWith(t, noIndicators, &memPrefs{}, size.Mul(int(scale)), scale, func(f *fakeData, _ *Config) { f.defs = defs })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.awaitDefs(t, 1)
	if size.X < 700 {
		ts.openPicker() // the header of a narrow window scrolls: the button isn't in reach
	} else {
		press(t, ts.w, "Indicators")
	}
	ts.w.Frame() // the field has the keyboard
	if !ts.pickerOpen() {
		t.Fatal("the Indicators button didn't open the dialog")
	}
	return ts
}

// awaitDefs waits until the shell has its list of indicators number version, and lays out a frame with it.
func (ts *testShell) awaitDefs(t *testing.T, version uint64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.studies.defsMu.Lock()
		got := ts.studies.defsVersion
		ts.studies.defsMu.Unlock()
		if got >= version {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the list of indicators is at version %d, want %d", got, version)
		}
		ts.w.Frame()
		time.Sleep(time.Millisecond)
	}
	ts.w.Frame()
}

func (ts *testShell) pickerOpen() bool { return ts.picker.dialog.IsOpen(&ts.host) }

// pickerNames is the indicators of the list's rows, top to bottom, and its headings.
func (ts *testShell) pickerNames() (names, heads []string) {
	for _, r := range ts.picker.rows {
		if r.heading != "" {
			heads = append(heads, r.heading)
		} else {
			names = append(names, r.def.Name)
		}
	}
	return names, heads
}

// clickText clicks the middle of the first label that says text.
func (ts *testShell) clickText(t *testing.T, text string) {
	t.Helper()
	r, ok := ts.w.Find(text)
	if !ok {
		t.Fatalf("nothing says %q", text)
	}
	ts.w.Click(centre(r))
}

// stateIDs is the ids of the indicators the state has for the pane on screen.
func stateIDs(t *testing.T, ts *testShell) []string {
	t.Helper()
	var ids []string
	for _, in := range paneIndicators(t, ts) {
		ids = append(ids, fmt.Sprint(in.(map[string]any)["id"]))
	}
	return ids
}

// Every indicator Data gave is in the dialog once: under Technicals in one of its chips, or under My
// scripts.
func TestPickerListsEveryIndicator(t *testing.T) {
	all := append(ta.All(), customX)
	ts := openPicker(t, image.Pt(1280, 800), 1, func() []ta.Def { return all })
	seen := map[string]int{}
	count := func() {
		names, _ := ts.pickerNames()
		for _, n := range names {
			seen[n]++
		}
	}
	count() // Technicals, Indicators
	for _, chip := range []string{"Profiles", "Patterns"} {
		press(t, ts.w, chip)
		ts.w.Frame()
		count()
	}
	press(t, ts.w, "My scripts")
	ts.w.Frame()
	count()
	if len(seen) != len(all) {
		t.Errorf("the dialog lists %d indicators of %d", len(seen), len(all))
	}
	for _, d := range all {
		if name := indicators.Title(d); seen[name] != 1 {
			t.Errorf("%s is listed %d times", name, seen[name])
		}
	}
	// With a text that all of them have, they are all in one list.
	ts.w.Type("a")
	ts.w.Frame()
	names, _ := ts.pickerNames()
	want := 0
	for _, d := range all {
		if pickerMatch(d, "a") >= 0 {
			want++
		}
	}
	// The example strategies are searched with them (strategies.go).
	for _, name := range backtest.ExampleNames() {
		if strings.Contains(strings.ToLower(name), "a") {
			want++
		}
	}
	if len(names) != want || want < 60 {
		t.Errorf("with \"a\" in the field the list has %d rows, want %d", len(names), want)
	}
}

// tradingview.com's collections, for what TradeCraft has: the built-in indicators by name under Technicals,
// the volume profiles and the candlestick patterns under their chips, the custom ones under My scripts.
func TestPickerCategories(t *testing.T) {
	all := append(ta.All(), customX)
	ts := openPicker(t, image.Pt(1280, 800), 1, func() []ta.Def { return all })
	names, heads := ts.pickerNames()
	if !slices.Equal(heads, []string{"SCRIPT NAME"}) {
		t.Errorf("the headings are %v", heads)
	}
	if !slices.IsSortedFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }) {
		t.Errorf("the indicators aren't in the order of their names: %v", names)
	}
	if len(names) != len(ta.All())-4 || names[0] != "Accumulation/distribution" {
		t.Errorf("Technicals, Indicators has %d rows, the first %q", len(names), names[0])
	}
	for _, not := range []string{"Session volume profile (SVP)", "Candlestick patterns", customX.Name} {
		if slices.Contains(names, not) {
			t.Errorf("%s is under Indicators", not)
		}
	}
	if !slices.Contains(names, "Williams fractal") || !slices.Contains(names, "Markov regime (bull, bear, sideways)") {
		t.Error("Williams Fractals and the Markov regime aren't under Indicators")
	}
	if _, ok := ts.w.Find("SCRIPT NAME"); !ok {
		t.Error("the heading isn't drawn in capitals")
	}

	press(t, ts.w, "Profiles")
	ts.w.Frame()
	names, _ = ts.pickerNames()
	if want := []string{"Session volume profile (SVP)", "Volume profile, fixed range / anchored (FRVP)", "Volume profile, visible range (VPVR)"}; !slices.Equal(names, want) {
		t.Errorf("Profiles has %v", names)
	}
	press(t, ts.w, "Patterns")
	ts.w.Frame()
	names, heads = ts.pickerNames()
	if !slices.Equal(names, []string{"Candlestick patterns"}) || !slices.Equal(heads, []string{"CANDLESTICK PATTERNS"}) {
		t.Errorf("Patterns has %v under %v", names, heads)
	}
	press(t, ts.w, "My scripts")
	ts.w.Frame()
	names, _ = ts.pickerNames()
	if !slices.Equal(names, []string{customX.Name}) {
		t.Errorf("My scripts has %v", names)
	}
	// It has no chips.
	if _, ok := ts.w.FindButton("Profiles"); ok {
		t.Error("My scripts has the chips of the built-in indicators")
	}
	// TradingView's collections that TradeCraft has nothing for aren't there.
	for _, gone := range []string{"Purchased", "Fundamentals", "Editors' picks", "Options"} {
		if _, ok := ts.w.FindButton(gone); ok {
			t.Errorf("there is a button %q", gone)
		}
	}
}

// Without custom indicators My scripts says so, and a kind without indicators has no chip.
func TestPickerWithoutScripts(t *testing.T) {
	few := []ta.Def{{ID: "ema", Name: "Exponential Moving Average (EMA)"}}
	ts := openPicker(t, image.Pt(1280, 800), 1, func() []ta.Def { return few })
	for _, chip := range []string{"Profiles", "Patterns"} {
		if _, ok := ts.w.FindButton(chip); ok {
			t.Errorf("there is a chip %q without indicators of that kind", chip)
		}
	}
	press(t, ts.w, "My scripts")
	ts.w.Frame()
	if _, ok := ts.w.Find(pickerNoScripts); !ok {
		t.Error("My scripts doesn't say that there are none")
	}
	if _, ok := ts.w.Find(pickerScriptsHint); !ok {
		t.Error("My scripts doesn't say where they come from")
	}
}

// How a text fits a name: tradingview.com lists "Moving average ribbon" for "ma" too, by its words' first
// letters.
func TestPickerMatch(t *testing.T) {
	for _, c := range []struct {
		name, id, group, q string
		want               int
	}{
		{"MACD", "macd", "Momentum", "ma", 0},
		{"Moving average ribbon", "ribbon", "Moving averages", "ma", 0},
		{"Hull Moving Average (HMA)", "hma", "Moving averages", "ma", 1},
		{"Chande Momentum Oscillator", "cmo", "Momentum", "mo", 1},
		{"Ultimate Oscillator", "uo", "Momentum", "ma", 2},
		// A group isn't looked in: tradingview.com's search is by name.
		{"Stochastic", "stoch", "Momentum", "mom", -1},
		{"Bollinger Bands", "bb", "Volatility", "vol", -1},
		{"Williams %R", "willr", "Momentum", "willr", 3},
		{"On Balance Volume (OBV)", "obv", "Volume", "o", 0},
		{"Know Sure Thing", "kst", "Momentum", "s", 1},
		{"Aroon", "aroon", "Trend", "zzz", -1},
		{"Aroon", "aroon", "Trend", "r", 2},
	} {
		if got := pickerMatch(ta.Def{Name: c.name, ID: c.id, Group: c.group}, c.q); got != c.want {
			t.Errorf("%q for %q is %d, want %d", c.name, c.q, got, c.want)
		}
	}
}

func TestPickerFilter(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	ts.w.Type("rsi")
	ts.w.Frame()
	names, heads := ts.pickerNames()
	// The strategies with the text are listed after them, under their source's name.
	if len(names) < 4 || !slices.Equal(heads, []string{"TECHNICALS", "STRATEGIES"}) || names[len(names)-1] != "RSI mean reversion (30/55)" {
		t.Fatalf("\"rsi\" lists %v under %v", names, heads)
	}
	names = names[:len(names)-1]
	byName := map[string]ta.Def{}
	for _, d := range ta.All() {
		byName[indicators.Title(d)] = d
	}
	for _, n := range names {
		d := byName[n]
		if !strings.Contains(strings.ToLower(d.Name+"\n"+d.ID), "rsi") && !strings.Contains(pickerInitials(strings.ToLower(d.Name)), "rsi") {
			t.Errorf("%s (%s, %s) is listed for \"rsi\"", d.Name, d.ID, d.Group)
		}
	}
	// The names that start with the text, by their letters or by their words' first letters, come before
	// those that have it later.
	if !slices.Equal(names[:3], []string{"Relative strength index", "RSI candle colours", "Connors RSI"}) {
		t.Errorf("the first rows are %v", names[:3])
	}
	// The chips are gone, and no collection is the one on screen.
	if _, ok := ts.w.FindButton("Profiles"); ok {
		t.Error("the chips are there with a text in the field")
	}
	if ts.picker.side[catTechnicals].On {
		t.Error("Technicals is marked with a text in the field")
	}
	// The cross empties the field.
	press(t, ts.w, "Clear")
	ts.w.Frame()
	if names, _ := ts.pickerNames(); ts.picker.field.Text() != "" || len(names) < 80 {
		t.Errorf("after Clear the field says %q and the list has %d rows", ts.picker.field.Text(), len(names))
	}
	// "vol" lists the names that have it, not every indicator of the groups Volume and Volatility.
	ts.w.Type("vol")
	ts.w.Frame()
	names, _ = ts.pickerNames()
	if !slices.Contains(names, "Net volume") || !slices.Contains(names, "Volatility stop") {
		t.Errorf("\"vol\" lists %v", names)
	}
	for _, n := range names {
		if !strings.Contains(strings.ToLower(n), "vol") && !strings.Contains(pickerInitials(strings.ToLower(n)), "vol") {
			t.Errorf("%s is listed for \"vol\"", n)
		}
	}
	press(t, ts.w, "Clear")
	ts.w.Frame()
	ts.w.Type("zzz")
	ts.w.Frame()
	if names, _ := ts.pickerNames(); len(names) != 0 {
		t.Errorf("\"zzz\" lists %v", names)
	}
	if _, ok := ts.w.Find(pickerNoMatch); !ok {
		t.Error("nothing says that no indicator matches")
	}
}

// A click adds the indicator, marks its row and leaves the dialog open; another click adds another.
func TestPickerAdds(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	ts.w.Type("relative s")
	ts.w.Frame()
	ts.clickText(t, "Relative strength index")
	if got := stateIDs(t, ts); !slices.Equal(got, []string{"rsi"}) {
		t.Fatalf("after a click on the RSI's row the state has %v", got)
	}
	if !ts.pickerOpen() {
		t.Fatal("the click closed the dialog")
	}
	ts.w.Frame()
	if i := ts.picker.list.Selected; i < 0 || ts.picker.rows[i].def.ID != "rsi" {
		t.Errorf("the marked row is %d", i)
	}
	if _, ok := ts.w.Find("Added Relative Strength Index (RSI)"); !ok {
		t.Error("no toast")
	}
	// The field has the keyboard again.
	ts.w.Frame()
	if !ts.typing() {
		t.Error("after the click the field doesn't have the keyboard")
	}
	ts.clickText(t, "Relative strength index")
	if got := stateIDs(t, ts); !slices.Equal(got, []string{"rsi", "rsi"}) {
		t.Errorf("after a second click the state has %v", got)
	}
}

// The arrows mark a row, Enter adds it, and Esc closes the dialog with a text in the field.
func TestPickerKeys(t *testing.T) {
	ts := headerShell(t, noIndicators)
	ts.awaitDefs(t, 1)
	ts.w.Press("/", 0)
	if !ts.pickerOpen() {
		t.Fatal("\"/\" didn't open the dialog")
	}
	ts.w.Frame()
	ts.w.Type("moving average")
	ts.w.Frame()
	names, _ := ts.pickerNames()
	ts.w.Press(key.NameReturn, 0)
	if got := stateIDs(t, ts); len(got) != 0 {
		t.Fatalf("Enter without a marked row added %v", got)
	}
	ts.w.Press(key.NameUpArrow, 0)
	if i := ts.picker.list.Selected; i != 1 {
		t.Errorf("after Up the marked row is %d, want the first under the heading", i)
	}
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Press(key.NameDownArrow, 0)
	if i := ts.picker.list.Selected; i != 3 || ts.picker.field.Text() != "moving average" {
		t.Fatalf("after two Downs the marked row is %d and the field says %q", i, ts.picker.field.Text())
	}
	ts.w.Press(key.NameReturn, 0)
	got := stateIDs(t, ts)
	if len(got) != 1 || indicators.Title(ts.studies.defs[got[0]]) != names[2] {
		t.Errorf("Enter on %q added %v", names[2], got)
	}
	if !ts.pickerOpen() {
		t.Error("Enter closed the dialog")
	}
	ts.w.Press(key.NameEscape, 0)
	if ts.pickerOpen() {
		t.Error("Esc left the dialog open")
	}
	// It opens empty again.
	ts.w.Press("/", 0)
	ts.w.Frame()
	if !ts.pickerOpen() || ts.picker.field.Text() != "" || ts.picker.list.Selected != -1 {
		t.Errorf("opened again: open %v, the field says %q, row %d is marked", ts.pickerOpen(), ts.picker.field.Text(), ts.picker.list.Selected)
	}
}

// An indicator with a time input closes the dialog, and its anchor is picked on the chart next.
func TestPickerAnchored(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	var picked []string
	ts.picker.pickAnchor = func(uid string) { picked = append(picked, uid) }
	ts.w.Type("anchored vwap")
	ts.w.Frame()
	ts.clickText(t, "Anchored VWAP")
	if got := stateIDs(t, ts); !slices.Equal(got, []string{"avwap"}) {
		t.Fatalf("the state has %v", got)
	}
	if ts.pickerOpen() {
		t.Error("the dialog is still open")
	}
	uid := fmt.Sprint(paneIndicators(t, ts)[0].(map[string]any)["uid"])
	if !slices.Equal(picked, []string{uid}) {
		t.Errorf("the anchor is picked for %v, the new indicator is %s", picked, uid)
	}
}

func TestCustomIndicatorsAreListed(t *testing.T) {
	var with atomic.Bool
	with.Store(true)
	defs := func() []ta.Def {
		if with.Load() {
			return append(ta.All(), customX)
		}
		return ta.All()
	}
	ts := openPicker(t, image.Pt(1280, 800), 1, defs)
	press(t, ts.w, "My scripts")
	ts.w.Frame()
	if names, heads := ts.pickerNames(); !slices.Equal(names, []string{customX.Name}) || !slices.Equal(heads, []string{"SCRIPT NAME"}) {
		t.Fatalf("My scripts has %v under %v", names, heads)
	}
	if _, ok := ts.w.Find(customX.Name); !ok {
		t.Error("its row isn't drawn")
	}
	// The file is deleted while the dialog is open.
	with.Store(false)
	ts.IndicatorsChanged()
	ts.awaitDefs(t, 2)
	if names, _ := ts.pickerNames(); len(names) != 0 {
		t.Errorf("after it is gone My scripts has %v", names)
	}
	if _, ok := ts.w.Find(pickerNoScripts); !ok {
		t.Error("My scripts doesn't say that there are none")
	}
	// The list is asked for once for a change, however many frames follow.
	asked := func() int {
		ts.data.mu.Lock()
		defer ts.data.mu.Unlock()
		return ts.data.listed
	}
	was := asked()
	for range 5 {
		ts.w.Frame()
	}
	if got := asked(); got != was {
		t.Errorf("Data.Indicators was asked %d more times by frames alone", got-was)
	}
}

// The header's button: after the chart type's and a separator, the icon and the word, with the key in its
// tooltip.
func TestIndicatorsButton(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, noIndicators, &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		kind, b := button(t, ts.w, "Candles"), button(t, ts.w, "Indicators")
		word, ok := ts.w.Find("Indicators")
		if !ok {
			t.Fatal("the button has no word")
		}
		if b.Min.X != kind.Max.X+9*scale || b.Min.Y != 0 || b.Dy() != 38*scale {
			t.Errorf("%d×: the button is at %v, the chart type's at %v", scale, b, kind)
		}
		if word.Min.X != b.Min.X+(5+28+4)*scale || b.Max.X != word.Max.X+10*scale {
			t.Errorf("%d×: the word is at %v in the button at %v", scale, word, b)
		}
		ts.w.Move(centre(b))
		ts.w.Advance(time.Second)
		if _, ok := ts.w.Find("/"); !ok {
			t.Errorf("%d×: the tooltip doesn't have the key", scale)
		}
		ts.w.Click(centre(b))
		if !ts.pickerOpen() {
			t.Errorf("%d×: a click didn't open the dialog", scale)
		}
		ts.w.Frame()
		if !ts.typing() {
			t.Errorf("%d×: the field doesn't have the keyboard", scale)
		}
	}
}

// The dialog's places, as measured on tradingview.com at 1280 × 800 and 600 × 800.
func TestPickerSizes(t *testing.T) {
	for _, scale := range []int{1, 2} {
		all := append(ta.All(), customX)
		ts := openPicker(t, image.Pt(1280, 800), float32(scale), func() []ta.Def { return all })
		s := func(r image.Rectangle) image.Rectangle {
			return image.Rect(r.Min.X*scale, r.Min.Y*scale, r.Max.X*scale, r.Max.Y*scale)
		}
		rect := func(x, y, w, h int) image.Rectangle { return s(image.Rect(x, y, x+w, y+h)) }
		check := func(what string, got, want image.Rectangle) {
			t.Helper()
			if got != want {
				t.Errorf("%d×: %s is at %v, want %v", scale, what, got, want)
			}
		}
		check("the card", ts.picker.dialog.Rect(), rect(220, 81, 840, 638))
		check("the close button", button(t, ts.w, "Close"), rect(1009, 98, 34, 34))
		check("My scripts", button(t, ts.w, "My scripts"), rect(240, 227, 200, 40))
		// Where TradingView's is, under its Purchased: Strategies has that place (strategies.go).
		check("Strategies", button(t, ts.w, "Strategies"), rect(240, 267, 200, 40))
		check("Technicals", button(t, ts.w, "Technicals"), rect(240, 345, 200, 40))
		profiles := button(t, ts.w, "Profiles")
		if profiles.Min.Y != 205*scale || profiles.Dy() != 28*scale {
			t.Errorf("%d×: the Profiles chip is at %v", scale, profiles)
		}
		title := func(text string) image.Rectangle {
			t.Helper()
			r, ok := ts.w.Find(text)
			if !ok {
				t.Fatalf("%d×: nothing says %q", scale, text)
			}
			return r
		}
		// A text's box is its line: the title's 28, a heading's 15 of 16, a name's 20 in a row of 32.
		// The dialog's title is the tallest of the three texts that say Indicators.
		var head image.Rectangle
		for _, x := range ts.w.Texts() {
			if x.Text == pickerTitle && x.Bounds.Dy() > head.Dy() {
				head = x.Bounds
			}
		}
		if head.Min != image.Pt(240, 101).Mul(scale) || head.Dy() != 28*scale {
			t.Errorf("%d×: the title is at %v", scale, head)
		}
		near := func(what string, got, want image.Point) {
			t.Helper()
			if d := got.Sub(want.Mul(scale)); d.X != 0 || d.Y < -scale || d.Y > scale {
				t.Errorf("%d×: %s is at %v, want %v", scale, what, got, want.Mul(scale))
			}
		}
		near("PERSONAL", title("PERSONAL").Min, image.Pt(252, 204))
		near("SCRIPT NAME", title("SCRIPT NAME").Min, image.Pt(490, 249))
		first := title("Accumulation/distribution")
		near("the first row's name", image.Pt(first.Min.X, (first.Min.Y+first.Max.Y)/2), image.Pt(490, 273+16))
		second := title("Anchored VWAP")
		if second.Min.Y-first.Min.Y != 32*scale {
			t.Errorf("%d×: the rows are %d apart", scale, second.Min.Y-first.Min.Y)
		}
		// With a text: no chips, and the collection's name 16 under the field.
		ts.w.Type("ma")
		ts.w.Frame()
		near("TECHNICALS", title("TECHNICALS").Min, image.Pt(490, 205))
		match := title("Markov regime (bull, bear, sideways)")
		near("the first match", image.Pt(match.Min.X, (match.Min.Y+match.Max.Y)/2), image.Pt(490, 229+16))

		// 600 × 800: the card is 10 from the window's sides, and the column has only its icons.
		small := openPicker(t, image.Pt(600, 800), float32(scale), func() []ta.Def { return all })
		ts = small
		check("the card at 600", ts.picker.dialog.Rect(), rect(10, 81, 580, 638))
		check("My scripts at 600", button(t, ts.w, "My scripts"), rect(30, 209, 48, 40))
		check("Technicals at 600", button(t, ts.w, "Technicals"), rect(30, 318, 48, 40))
		if _, ok := ts.w.Find("PERSONAL"); ok {
			t.Errorf("%d×: the narrow column has its titles", scale)
		}
		near("SCRIPT NAME at 600", title("SCRIPT NAME").Min, image.Pt(130, 249))
		near("the first row's name at 600", image.Pt(title("Accumulation/distribution").Min.X, 0), image.Pt(128, 0))
		if r := button(t, ts.w, "Profiles"); r.Min.Y != 205*scale {
			t.Errorf("%d×: the Profiles chip at 600 is at %v", scale, r)
		}

		// 1280 × 600: 20 from the top and the bottom.
		low := openPicker(t, image.Pt(1280, 600), float32(scale), nil)
		check("the card at 1280 × 600", low.picker.dialog.Rect(), rect(220, 20, 840, 560))
		// 820 × 800: as wide as the window less 10 at each side, with the names.
		mid := openPicker(t, image.Pt(820, 800), float32(scale), nil)
		check("the card at 820", mid.picker.dialog.Rect(), rect(10, 81, 800, 638))
		check("Technicals at 820", button(t, mid.w, "Technicals"), rect(30, 345, 200, 40))
	}
}

// "/" does nothing while the dialog is open: it doesn't open it anew on its first chip.
func TestSlashWithThePickerOpen(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	press(t, ts.w, "Profiles")
	ts.w.Frame()
	ts.w.Type("s")
	ts.w.Frame()
	ts.w.Press("/", 0)
	ts.w.Frame()
	if !ts.pickerOpen() || ts.picker.field.Text() != "s" {
		t.Errorf("after \"/\": open %v, the field says %q", ts.pickerOpen(), ts.picker.field.Text())
	}
	press(t, ts.w, "Clear")
	ts.w.Frame()
	if ts.picker.kind != kindProfiles {
		t.Error("\"/\" put the dialog back on Indicators")
	}
}

// Without Task 42's hook an indicator with a time input is added all the same, and the dialog closes.
func TestPickerAnchoredWithoutAHook(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	ts.w.Type("anchored vwap")
	ts.w.Frame()
	ts.clickText(t, "Anchored VWAP")
	ts.w.Frame()
	if got := stateIDs(t, ts); !slices.Equal(got, []string{"avwap"}) || ts.pickerOpen() {
		t.Errorf("the state has %v, the dialog is open: %v", got, ts.pickerOpen())
	}
}

// The marked row is an indicator, not a place in the list: when a custom indicator is saved while the
// dialog is open and takes its place, the mark goes with the indicator, and Enter adds that one. When the
// marked indicator is gone, nothing is marked.
func TestPickerKeepsTheMarkedIndicator(t *testing.T) {
	var step atomic.Int32
	mine := ta.Def{ID: "custom:x", Name: "Aroon of my own", Group: "Custom"}
	defs := func() []ta.Def {
		switch step.Load() {
		case 0:
			return ta.All()
		case 1:
			return append(ta.All(), mine)
		}
		return slices.DeleteFunc(ta.All(), func(d ta.Def) bool { return d.ID == "aroon" })
	}
	ts := openPicker(t, image.Pt(1280, 800), 1, defs)
	ts.w.Type("aroon")
	ts.w.Frame()
	ts.w.Press(key.NameDownArrow, 0)
	marked := func() string {
		if i := ts.picker.list.Selected; i >= 0 && i < len(ts.picker.rows) {
			return ts.picker.rows[i].def.ID
		}
		return ""
	}
	if marked() != "aroon" {
		t.Fatalf("Down marked %q", marked())
	}
	step.Store(1)
	ts.IndicatorsChanged()
	ts.awaitDefs(t, 2)
	if names, _ := ts.pickerNames(); !slices.Equal(names, []string{"Aroon of my own", "Aroon"}) {
		t.Fatalf("with the custom one the list is %v", names)
	}
	if marked() != "aroon" {
		t.Errorf("after a custom indicator came the marked row is %q", marked())
	}
	ts.w.Press(key.NameReturn, 0)
	if got := stateIDs(t, ts); !slices.Equal(got, []string{"aroon"}) {
		t.Errorf("Enter added %v", got)
	}
	step.Store(2)
	ts.IndicatorsChanged()
	ts.awaitDefs(t, 3)
	if i := ts.picker.list.Selected; i != -1 {
		t.Errorf("with the marked indicator gone row %d is marked", i)
	}
	ts.w.Press(key.NameReturn, 0)
	if got := stateIDs(t, ts); len(got) != 1 {
		t.Errorf("Enter without a mark added: %v", got)
	}
}

// gatedData is fakeData whose list of indicators waits for gate and fails while fail is set.
type gatedData struct {
	*fakeData
	gate  chan struct{}
	fail  atomic.Bool
	calls atomic.Int32 // how many times Indicators was asked
}

func (g *gatedData) Indicators(ctx context.Context) ([]ta.Def, error) {
	g.calls.Add(1)
	select {
	case <-g.gate:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if g.fail.Load() {
		return nil, errors.New("no answer")
	}
	return g.fakeData.Indicators(ctx)
}

// Without a list of indicators the dialog doesn't say that there are no scripts: it says nothing while
// the list is on its way, that it couldn't be read when it didn't come, and shows it when a later ask
// brings it.
func TestPickerWithoutAList(t *testing.T) {
	quiet(t)
	g := &gatedData{gate: make(chan struct{})}
	g.fail.Store(true)
	ts := openTestShellWith(t, noIndicators, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		g.fakeData = f
		cfg.Data = g
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, "Indicators")
	ts.w.Frame()
	const couldnt = "The list of indicators couldn't be read."
	says := func(text string) bool {
		_, ok := ts.w.Find(text)
		return ok
	}
	if !ts.pickerOpen() || says(pickerNoScripts) || says(pickerScriptsHint) || says(couldnt) {
		t.Errorf("waiting for the list: open %v, no scripts %v, couldn't %v", ts.pickerOpen(), says(pickerNoScripts), says(couldnt))
	}
	// Nor that nothing matches, or that there are no scripts under My scripts.
	ts.w.Type("rsi")
	ts.w.Frame()
	if says(pickerNoMatch) {
		t.Error("waiting for the list, it says that nothing matches")
	}
	press(t, ts.w, "My scripts")
	ts.w.Frame()
	if says(pickerNoScripts) {
		t.Error("waiting for the list, My scripts says that there are none")
	}
	press(t, ts.w, "Technicals")
	ts.w.Frame()

	close(g.gate) // the answer is an error
	deadline := time.Now().Add(5 * time.Second)
	for !says(couldnt) {
		if time.Now().After(deadline) {
			t.Fatal("after the list failed to come the dialog doesn't say so")
		}
		time.Sleep(time.Millisecond)
		ts.w.Frame()
	}
	if says(pickerNoScripts) {
		t.Error("after a failure it says that there are no scripts")
	}
	// Frames alone don't ask again.
	asked := func() int {
		ts.data.mu.Lock()
		defer ts.data.mu.Unlock()
		return ts.data.listed
	}
	g.fail.Store(false)
	for range 5 {
		ts.w.Frame()
	}
	if asked() != 0 || !says(couldnt) {
		t.Errorf("frames alone asked %d times", asked())
	}
	// The next change asks again, and its list shows.
	ts.IndicatorsChanged()
	ts.awaitDefs(t, 1)
	if names, _ := ts.pickerNames(); len(names) < 80 || says(couldnt) {
		t.Errorf("after the list came there are %d rows, and it still says it couldn't: %v", len(names), says(couldnt))
	}
}

// A change of the list while the dialog is open on a chart with indicators is one question to Data: the
// run's and the dialog's are the same.
func TestTheListIsAskedForOnce(t *testing.T) {
	gate := make(chan struct{})
	var gated atomic.Bool
	held := func() []ta.Def {
		if gated.Load() {
			<-gate
		}
		return ta.All()
	}
	ts := openTestShellWith(t, emaAndRSI, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.defs = held })
	waitForStudies(t, ts)
	ts.awaitDefs(t, 1)
	press(t, ts.w, "Indicators")
	ts.w.Frame()
	asked := func() int {
		ts.data.mu.Lock()
		defer ts.data.mu.Unlock()
		return ts.data.listed
	}
	waiting := make(chan struct{}, 8)
	defsWaiting = func() { waiting <- struct{}{} }
	t.Cleanup(func() { defsWaiting = nil })
	gated.Store(true)
	was := asked()
	ts.IndicatorsChanged() // asks on a goroutine of its own, and the run it starts asks too
	ts.w.Frame()
	select {
	case <-waiting: // the two asks overlap: one waits for the other's answer
	case <-time.After(5 * time.Second):
		t.Fatal("no ask waited for the one in flight")
	}
	close(gate)
	ts.awaitDefs(t, 2)
	waitForStudies(t, ts)
	if got := asked() - was; got != 1 {
		t.Errorf("one change asked Data.Indicators %d times", got)
	}
}

// scriptedData is fakeData whose list of indicators is answered by the test: each ask is sent on asks with
// a channel for its answer, and ends with its context.
type scriptedData struct {
	*fakeData
	asks chan chan error
}

func (g *scriptedData) Indicators(ctx context.Context) ([]ta.Def, error) {
	reply := make(chan error, 1)
	select {
	case g.asks <- reply:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case err := <-reply:
		if err != nil {
			return nil, err
		}
		return g.fakeData.Indicators(ctx)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// An earlier question for the same change that failed doesn't answer a waiter whose asker ended with its
// context: the waiter asks itself, since the failure wasn't the one it waited for.
func TestAWaiterAsksWhenItsAskerEndedAfterAnOldFailure(t *testing.T) {
	quiet(t)
	g := &scriptedData{asks: make(chan chan error, 8)}
	ts := openTestShellWith(t, noIndicators, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		g.fakeData = f
		cfg.Data = g
	})
	next := func(what string) chan error {
		t.Helper()
		select {
		case r := <-g.asks:
			return r
		case <-time.After(5 * time.Second):
			t.Fatalf("no ask for %s", what)
			return nil
		}
	}
	next("the start") <- errors.New("no answer") // the list can't be read: the change is marked as failed
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.studies.defsMu.Lock()
		failed := ts.studies.defsFailedFor
		ts.studies.defsMu.Unlock()
		if failed != 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first question's failure wasn't recorded")
		}
		time.Sleep(time.Millisecond)
	}
	waiting := make(chan struct{}, 8)
	defsWaiting = func() { waiting <- struct{}{} }
	t.Cleanup(func() { defsWaiting = nil })
	ctx, cancel := context.WithCancel(context.Background())
	asker := make(chan struct{})
	go func() { ts.indicatorDefs(ctx, false); close(asker) }()
	next("the asker") // held: it has no answer yet
	waiter := make(chan struct{})
	go func() { ts.indicatorDefs(context.Background(), false); close(waiter) }()
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("the second ask didn't wait for the first")
	}
	cancel() // the asker ends without an answer
	<-asker
	next("the waiter") <- nil
	select {
	case <-waiter:
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter didn't get the list it asked for")
	}
}

// TradingView's Volume is the overlay on the price pane: with it off (removed on its legend row), the
// dialog's Volume turns it on again instead of adding a pane, and says so. With it on, Volume adds the
// indicator in its own pane, as the browser does.
func TestPickerVolumeTurnsTheOverlayOn(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	ts.setVolume(false, false)
	ts.w.Frame()
	ts.w.Type("volume")
	ts.w.Frame()
	ts.clickText(t, "Volume")
	if got := stateIDs(t, ts); len(got) != 0 {
		t.Errorf("with the volume off the dialog's Volume added %v", got)
	}
	if v := ts.shown.Volume; !v || !ts.chart.ShowVolume {
		t.Errorf("after the dialog's Volume the volume is shown %v, on the chart %v", v, ts.chart.ShowVolume)
	}
	if _, ok := ts.w.Find("Added Volume"); !ok {
		t.Error("no toast")
	}
	ts.w.Frame()
	ts.clickText(t, "Volume")
	if got := stateIDs(t, ts); !slices.Equal(got, []string{"volume"}) {
		t.Errorf("with the volume on the dialog's Volume added %v", got)
	}
}

// When Data can't say what the indicators are, those that waited for the question that failed take the
// list there is instead of asking again one after the other.
func TestAFailedListIsAskedForOnce(t *testing.T) {
	quiet(t)
	g := &gatedData{gate: make(chan struct{})}
	g.fail.Store(true)
	ts := openTestShellWith(t, noIndicators, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		g.fakeData = f
		cfg.Data = g
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data) // initStudies' ask waits at the gate
	waiting := make(chan struct{}, 8)
	defsWaiting = func() { waiting <- struct{}{} }
	t.Cleanup(func() { defsWaiting = nil })
	done := make(chan struct{})
	go func() { ts.indicatorDefs(context.Background(), false); close(done) }()
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("the second ask didn't wait for the first")
	}
	close(g.gate)
	<-done
	if n := g.calls.Load(); n != 1 {
		t.Errorf("Data.Indicators was asked %d times, want once", n)
	}
}

// A text that fits the library's own name of an indicator still finds it, whatever the dialog lists it as:
// the abbreviations and the names from before TradingView's.
func TestPickerFindsTheOldNames(t *testing.T) {
	for text, want := range map[string]string{
		"rma": "Smoothed moving average", "%r": "Williams percent range", "ma cross": "Moving average crossover",
		"zig zag": "Zigzag", "elder ray": "Bull bear power", "rsi": "Relative strength index", "macd": "Moving average convergence divergence",
	} {
		ts := openPicker(t, image.Pt(1280, 800), 1, nil)
		ts.w.Type(text)
		ts.w.Frame()
		if names, _ := ts.pickerNames(); !slices.Contains(names, want) {
			t.Errorf("%q lists %q, want %q among them", text, names, want)
		}
	}
}

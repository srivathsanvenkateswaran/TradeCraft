package shell

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// ⌘⌥H toggles Hide all drawings, and again shows them (spec 3, measurements 12 and 24.3).
func TestHideAllKey(t *testing.T) {
	ts := barShell(t, nil)
	ts.w.Press("H", key.ModCommand|key.ModAlt)
	ts.w.Frame()
	if !ts.barItem(t, "hide").b.On || !ts.chart.Toggles().HideAll {
		t.Fatal("⌘⌥H didn't hide the drawings")
	}
	// AppKit sends no release of H while ⌘ is down; letting ⌥ go ends the press.
	ts.w.Send(key.Event{Name: key.NameAlt, Modifiers: key.ModCommand, State: key.Release})
	ts.w.Press("H", key.ModCommand|key.ModAlt)
	ts.w.Frame()
	if ts.barItem(t, "hide").b.On || ts.chart.Toggles().HideAll {
		t.Error("a second ⌘⌥H didn't show them again")
	}
	// Off the Mac it is Ctrl+Alt+H, and the tooltip says so.
	ts = openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS = "windows" })
	ts.w.Frame()
	ts.w.Press("H", key.ModCtrl|key.ModAlt)
	ts.w.Frame()
	if !ts.barItem(t, "hide").b.On {
		t.Error("Ctrl+Alt+H didn't hide the drawings on Windows")
	}
	if got := ts.barItem(t, "hide").b.Tip.Keys.Label("windows"); got != "Ctrl + Alt + H" {
		t.Errorf("the Hide tooltip's keys read %q", got)
	}
}

// ⌥T, ⌥F and ⌥⇧R arm Trendline, Fib retracement and Rectangle once they are built; ⌥R without ⇧ still
// resets the view and arms nothing.
func TestArmKeys(t *testing.T) {
	for _, id := range []string{"fib", "rect"} {
		if !drawings.Built(id) {
			t.Cleanup(drawings.Override(id, drawings.Behaviour{}))
		}
	}
	ts := barShell(t, nil)
	for _, c := range []struct {
		k    key.Name
		mods key.Modifiers
		want string
	}{{"T", key.ModAlt, "trend"}, {"F", key.ModAlt, "fib"}, {"R", key.ModAlt | key.ModShift, "rect"}} {
		ts.chart.ArmTool("")
		ts.w.Press(c.k, c.mods)
		ts.w.Frame()
		if ts.chart.Tool() != c.want {
			t.Errorf("%v %s armed %q, want %q", c.mods, c.k, ts.chart.Tool(), c.want)
		}
	}
	ts.chart.ArmTool("")
	ts.chart.Pan(300)
	off := ts.chart.RightOffset()
	ts.w.Press("R", key.ModAlt)
	ts.w.Frame()
	if ts.chart.Tool() != "" || ts.chart.RightOffset() == off {
		t.Errorf("⌥R armed %q and left the offset at %v", ts.chart.Tool(), ts.chart.RightOffset())
	}
	if !PageHasAltShift("R") || PageHasAltShift("T") || !PageHasAlt("F") {
		t.Error("the page doesn't take ⌥⇧R and ⌥F, or takes ⌥⇧T")
	}
}

// A tool's keys are printed per system: glyphs on a Mac, words joined by "+" elsewhere; a flyout row on a
// Mac has a space between the keys.
func TestToolKeysArePrintedPerSystem(t *testing.T) {
	ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS = "windows" })
	ts.w.Frame()
	ts.openStrip(t, "group:trend")
	if got := ts.bar.menu.menu.Items[1].Keys.Label("windows"); got != "Alt + T" {
		t.Errorf("Trendline's keys read %q on Windows", got)
	}
	if got := ts.barItem(t, "group:trend").b.Tip.Keys.Label("windows"); got != "Shift" {
		t.Errorf("Trendline's button's key reads %q on Windows", got)
	}
	mac := barShell(t, nil)
	mac.openStrip(t, "group:trend")
	if got := mac.bar.menu.menu.Items[1].Keys.Label("darwin"); got != "⌥T" {
		t.Errorf("Trendline's keys read %q on a Mac", got)
	}
	if _, ok := mac.w.Find(rowKeys()); !ok {
		t.Errorf("the flyout's row doesn't read %q", rowKeys())
	}
}

// While a text field has the keyboard, the column's keys are the field's.
func TestNoToolKeyWhileTyping(t *testing.T) {
	ts := barShell(t, nil)
	ts.w.Press("A", 0) // opens symbol search, whose field has the keyboard
	ts.w.Frame()
	ts.w.Press("T", key.ModAlt)
	ts.w.Press("H", key.ModCommand|key.ModAlt)
	ts.w.Frame()
	if ts.chart.Tool() != "" || ts.chart.Toggles().HideAll {
		t.Errorf("while typing ⌥T armed %q and ⌘⌥H hid %v", ts.chart.Tool(), ts.chart.Toggles().HideAll)
	}
}

// A held key's repeated presses arm once: a tool disarmed while ⌥T is still down isn't armed again.
func TestHeldArmKeyArmsOnce(t *testing.T) {
	ts := barShell(t, nil)
	ts.w.Send(key.Event{Name: "T", Modifiers: key.ModAlt, State: key.Press})
	ts.w.Frame()
	if ts.chart.Tool() != "trend" {
		t.Fatalf("⌥T armed %q", ts.chart.Tool())
	}
	ts.clickBar(t, "cursor")
	ts.w.Send(key.Event{Name: "T", Modifiers: key.ModAlt, State: key.Press})
	ts.w.Frame()
	if ts.chart.Tool() != "" {
		t.Errorf("the repeated press armed %q again", ts.chart.Tool())
	}
	ts.w.Send(key.Event{Name: "T", Modifiers: key.ModAlt, State: key.Release})
	ts.w.Press("T", key.ModAlt)
	ts.w.Frame()
	if ts.chart.Tool() != "trend" {
		t.Error("a new press after the release didn't arm")
	}
}

// The arm keys are the catalogue's: each built tool's that has one and isn't placed at once.
func TestAnArmKeyComesFromTheCatalogue(t *testing.T) {
	ks := armKeys()
	if len(ks) != 3 || ks[0].Tool != "trend" || ks[0].Keys.Mods != key.ModAlt || ks[0].Keys.Key != "T" ||
		ks[1].Tool != "fib" || ks[1].Keys.Mods != key.ModAlt || ks[1].Keys.Key != "F" ||
		ks[2].Tool != "rect" || ks[2].Keys.Mods != key.ModAlt|key.ModShift || ks[2].Keys.Key != "R" {
		t.Errorf("the arm keys are %+v", ks)
	}
	t.Cleanup(drawings.Override("fib", drawings.Behaviour{}))
	t.Cleanup(drawings.Override("hline", drawings.Behaviour{}))
	got := map[string]string{}
	for _, k := range armKeys() {
		got[k.Tool] = k.Keys.Key
	}
	if got["fib"] != "F" || got["hline"] != "" {
		t.Errorf("with Fib retracement and Horizontal line built: %v", got)
	}
	if !PageHasAlt("T") {
		t.Error("a page doesn't take ⌥T")
	}
}

// The keys that put a line at the pointer at once (measurements 25.1): ⌥H, ⌥V, ⌥C and ⌥J.

const btc = "BINANCE:BTCUSDT"

// chartPt is inChart as a point.
func (ts *testShell) chartPt(x, y float32) f32.Point {
	px, py := ts.inChart(x, y)
	return f32.Pt(px, py)
}

// instant moves the pointer to p in the window and presses ⌥ with letter there.
func (ts *testShell) instant(letter string, p f32.Point) {
	ts.w.Move(p.X, p.Y)
	ts.w.Press(key.Name(letter), key.ModAlt)
	ts.w.Frame()
}

// newest is the last of the shown symbol's saved drawings, which must be one more than before.
func (ts *testShell) newest(t *testing.T, before int) state.Drawing {
	t.Helper()
	ds := ts.savedDrawings(btc)
	if len(ds) != before+1 {
		t.Fatalf("the state has %v, %d before", drawingIDs(ds), before)
	}
	return ds[len(ds)-1]
}

// clicked is the drawing a click at p with the tool id armed places, and takes it back with ⌘Z.
func (ts *testShell) clicked(t *testing.T, id string, p f32.Point) state.Drawing {
	t.Helper()
	before := len(ts.savedDrawings(btc))
	ts.armTool(id)
	ts.w.Click(p.X, p.Y)
	ts.w.Frame()
	d := ts.newest(t, before)
	ts.undoKey()
	return d
}

func samePoint(a, b state.Drawing) bool {
	return len(a.Points) == 1 && len(b.Points) == 1 && *a.Points[0].Time == *b.Points[0].Time && *a.Points[0].Price == *b.Points[0].Price
}

// ⌥H puts a Horizontal line at the pointer, at the price and on the bar a click there gives, selected, and
// arms nothing.
func TestAltHDropsAHorizontalLine(t *testing.T) {
	ts, writes := drawShell(t)
	p := ts.chartPt(0.55, 0.45)
	ts.instant("H", p)
	got := ts.newest(t, 2)
	if *writes != 1 || *got.Type != "hline" || got.Color == nil || *got.Color != "#2962ff" {
		t.Fatalf("%d writes, and the state has %s", *writes, oneJSON(t, got))
	}
	if sel, _ := ts.chart.Selected(); sel != *got.ID {
		t.Errorf("the selection is %q, not the new %q", sel, *got.ID)
	}
	if ts.chart.Tool() != "" {
		t.Errorf("the tool %q is armed", ts.chart.Tool())
	}
	if want := ts.clicked(t, "hline", p); !samePoint(got, want) {
		t.Errorf("⌥H placed %s; a click there places %s", oneJSON(t, got), oneJSON(t, want))
	}
}

// ⌥V, ⌥C and ⌥J put a Vertical line, a Crossline and a Horizontal ray at the pointer.
func TestTheFourInstantKeys(t *testing.T) {
	ts, _ := drawShell(t)
	p := ts.chartPt(0.4, 0.5)
	n := 2
	for _, k := range []struct{ letter, typ string }{{"H", "hline"}, {"V", "vline"}, {"C", "crossline"}, {"J", "hray"}} {
		ts.instant(k.letter, p)
		got := ts.newest(t, n)
		n++
		if *got.Type != k.typ {
			t.Errorf("⌥%s placed a %s", k.letter, *got.Type)
		}
		if ts.chart.Tool() != "" {
			t.Errorf("⌥%s armed %q", k.letter, ts.chart.Tool())
		}
	}
}

// The magnet moves the point of an instant key as it moves a click's.
func TestAnInstantKeyUsesTheMagnet(t *testing.T) {
	ts, _ := drawShell(t)
	// The column's Magnet, which the shell gives the chart in every frame (drawmodes.go).
	ts.prefs.change(func(p *Prefs) bool { p.Draw.Magnet, p.Draw.MagnetMode = true, "strong"; return true })
	ts.w.Frame()
	p := ts.chartPt(0.5, 0.05)
	ts.instant("H", p)
	got := ts.newest(t, 2)
	var high, low bool
	for _, b := range openBars {
		if float64(b.Time) == *got.Points[0].Time {
			high = *got.Points[0].Price == b.High
			low = *got.Points[0].Price == b.Low || *got.Points[0].Price == b.Open || *got.Points[0].Price == b.Close
		}
	}
	if !high && !low {
		t.Errorf("the point %v is none of its bar's prices", *got.Points[0].Price)
	}
	if want := ts.clicked(t, "hline", p); !samePoint(got, want) {
		t.Errorf("⌥H placed %s; a click there places %s", oneJSON(t, got), oneJSON(t, want))
	}
}

// With the pointer on the header, on the price axis or outside the window, an instant key places nothing,
// and writes nothing.
func TestAnInstantKeyNeedsThePointerOnThePricePane(t *testing.T) {
	ts, writes := drawShell(t)
	r := ts.regions.chart
	for _, at := range []struct {
		name string
		p    f32.Point
	}{
		{"the header", f32.Pt(640, float32(ts.regions.header.Max.Y)/2)},
		{"the price axis", f32.Pt(float32(r.Max.X)-20, float32(r.Min.Y+r.Max.Y)/2)},
		{"the time axis", f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Max.Y)-10)},
		{"outside the window", f32.Pt(-20, -20)},
	} {
		for _, letter := range []string{"H", "V", "C", "J"} {
			ts.instant(letter, at.p)
		}
		if n := len(ts.savedDrawings(btc)); *writes != 0 || n != 2 {
			t.Errorf("on %s: %d writes, %d drawings", at.name, *writes, n)
		}
	}
	// Nor on an indicator's pane: the RSI's, at the chart's bottom.
	ind := openStudies(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}]}],"active":0}`, nil)
	ind.instant("H", ind.chartPt(0.5, 0.97))
	if ds := ind.savedDrawings(btc); len(ds) != 0 {
		t.Errorf("on the RSI's pane: %v", drawingIDs(ds))
	}
	ind.instant("H", ind.chartPt(0.5, 0.3))
	if ds := ind.savedDrawings(btc); len(ds) != 1 {
		t.Errorf("on the price pane over the RSI's: %v", drawingIDs(ds))
	}
}

// Under a dialog an instant key does nothing.
func TestAnInstantKeyUnderADialogDoesNothing(t *testing.T) {
	ts, writes := drawShell(t)
	ts.w.Move(ts.inChart(0.5, 0.5))
	ts.openGoTo()
	ts.w.Frame()
	ts.w.Press("H", key.ModAlt)
	ts.w.Frame()
	if *writes != 0 || len(ts.savedDrawings(btc)) != 2 {
		t.Errorf("%d writes", *writes)
	}
}

// A line put with a key is one undo entry, "create horizontal line", which ⌘Z takes back.
func TestAnInstantKeyIsOneUndo(t *testing.T) {
	ts, writes := drawShell(t)
	before := ts.savedJSON(btc)
	ts.instant("H", ts.chartPt(0.5, 0.5))
	e, ok := ts.undos.CanUndo()
	if !ok || e.Label != "create horizontal line" {
		t.Fatalf("the undo entry is %+v, %v", e, ok)
	}
	ts.undoKey()
	if got := ts.savedJSON(btc); got != before || *writes != 2 {
		t.Errorf("after ⌘Z, %d writes and %s", *writes, got)
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("there is more to undo")
	}
}

// A held key repeats its press, and places one line, as ⌥L toggles once (measurements 12.1).
func TestAHeldInstantKeyPlacesOne(t *testing.T) {
	ts, writes := drawShell(t)
	ts.w.Move(ts.inChart(0.5, 0.5))
	for range 6 {
		ts.w.Send(key.Event{Name: "H", Modifiers: key.ModAlt, State: key.Press})
		ts.w.Frame()
	}
	ts.w.Send(key.Event{Name: "H", Modifiers: key.ModAlt, State: key.Release})
	ts.w.Frame()
	if n := len(ts.savedDrawings(btc)); *writes != 1 || n != 3 {
		t.Errorf("%d writes, %d drawings", *writes, n)
	}
	// Pressed again, it places another.
	ts.instant("H", ts.chartPt(0.5, 0.6))
	if n := len(ts.savedDrawings(btc)); n != 4 {
		t.Errorf("%d drawings after a second press", n)
	}
}

// A press that is down on the chart is the drag's or the placement's: an instant key then does nothing, and
// the drag ends as it would have. Before, the new line took the place of the dragged drawing, which the
// release then wrote over it under its id.
func TestAnInstantKeyDuringADragDoesNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   func(ts *testShell) f32.Point
	}{
		{"the body", func(ts *testShell) f32.Point { x, y := ts.onDrawing(t, "A"); return f32.Pt(x, y) }},
		{"a handle", func(ts *testShell) f32.Point {
			r, _ := ts.chart.DrawingBox("A") // A rises from its first point, at the box's bottom left
			o := ts.regions.chart.Min
			return f32.Pt(float32(o.X+r.Min.X), float32(o.Y+r.Max.Y))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts, writes := drawShell(t)
			p := tc.at(ts)
			ts.w.Move(p.X, p.Y)
			ts.w.Pointer(pointer.Press, p.X, p.Y, pointer.ButtonPrimary)
			ts.w.Pointer(pointer.Move, p.X+40, p.Y+30, pointer.ButtonPrimary)
			for _, letter := range []string{"H", "V", "C", "J"} {
				ts.w.Press(key.Name(letter), key.ModAlt)
			}
			ts.w.Pointer(pointer.Release, p.X+40, p.Y+30, 0)
			ts.w.Frame()
			ds := ts.savedDrawings(btc)
			if ids := drawingIDs(ds); len(ids) != 2 || ids[0] != "A" || ids[1] != "B" || *ds[0].Type != "trend" {
				t.Fatalf("the state has %v", ids)
			}
			if *writes != 1 {
				t.Errorf("%d writes, want the drag's one", *writes)
			}
			if sel, _ := ts.chart.Selected(); sel != "A" {
				t.Errorf("the selection is %q", sel)
			}
		})
	}
}

// A key while a Trendline is half placed puts its line down and leaves the Trendline to be finished; a key
// while the press of the first point is still down does nothing.
func TestAnInstantKeyWhilePlacing(t *testing.T) {
	ts, _ := drawShell(t)
	ts.armTool("trend")
	a, b := ts.chartPt(0.3, 0.6), ts.chartPt(0.6, 0.3)
	ts.w.Click(a.X, a.Y)
	ts.instant("H", ts.chartPt(0.45, 0.5))
	if ds := ts.savedDrawings(btc); len(ds) != 3 || *ds[2].Type != "hline" {
		t.Fatalf("after ⌥H the state has %v", drawingIDs(ds))
	}
	if ts.chart.Tool() != "trend" {
		t.Errorf("the tool is %q", ts.chart.Tool())
	}
	ts.w.Click(b.X, b.Y)
	ts.w.Frame()
	ds := ts.savedDrawings(btc)
	if len(ds) != 4 || *ds[3].Type != "trend" {
		t.Fatalf("after the second click the state has %v", drawingIDs(ds))
	}

	ts.armTool("trend")
	ts.w.Move(a.X, a.Y)
	ts.w.Pointer(pointer.Press, a.X, a.Y, pointer.ButtonPrimary)
	ts.w.Pointer(pointer.Move, a.X+30, a.Y, pointer.ButtonPrimary)
	ts.w.Press("H", key.ModAlt)
	ts.w.Pointer(pointer.Release, a.X+30, a.Y, 0)
	ts.w.Frame()
	if n := len(ts.savedDrawings(btc)); n != 4 {
		t.Errorf("⌥H with the first point's press down: %d drawings", n)
	}
}

// held runs steps with the mouse's button down at p, from a press there to a release 40 right and 30 down,
// with one move between, and is the number of drawings of the shown symbol after the release. Each step is
// a frame of its own.
func (ts *testShell) held(p f32.Point, steps ...func()) int {
	ts.w.Move(p.X, p.Y)
	ts.w.Pointer(pointer.Press, p.X, p.Y, pointer.ButtonPrimary)
	ts.w.Pointer(pointer.Move, p.X+40, p.Y+30, pointer.ButtonPrimary)
	for _, step := range steps {
		step()
	}
	ts.w.Pointer(pointer.Release, p.X+40, p.Y+30, 0)
	ts.w.Frame()
	return len(ts.savedDrawings(btc))
}

// The keys do nothing while the mouse's button is down, whatever ended or never began what the press
// started: Esc during a drag or during a point's press, a dialog opened and closed during a drag, a drag that
// began on the price axis, and a press, a move and the key in one frame.
func (ts *testShell) altKeys() {
	for _, letter := range []string{"H", "V", "C", "J"} {
		ts.w.Press(key.Name(letter), key.ModAlt)
	}
	ts.w.Frame()
}

func TestAnInstantKeyWhileTheButtonIsHeld(t *testing.T) {
	esc := func(ts *testShell) func() { return func() { ts.w.Press(key.NameEscape, 0) } }
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, ts *testShell) int
	}{
		{"Esc during a drag", func(t *testing.T, ts *testShell) int {
			x, y := ts.onDrawing(t, "A")
			return ts.held(f32.Pt(x, y), esc(ts), ts.altKeys)
		}},
		{"Esc during a point's press", func(t *testing.T, ts *testShell) int {
			ts.armTool("trend")
			return ts.held(ts.chartPt(0.3, 0.6), esc(ts), ts.altKeys)
		}},
		{"a dialog during a drag", func(t *testing.T, ts *testShell) int {
			x, y := ts.onDrawing(t, "A")
			return ts.held(f32.Pt(x, y), func() {
				ts.openGoTo()
				ts.w.Frame()
				ts.w.Press(key.NameEscape, 0)
				ts.w.Frame()
				ts.w.Pointer(pointer.Move, x+50, y+30, pointer.ButtonPrimary)
				ts.w.Pointer(pointer.Move, x+40, y+30, pointer.ButtonPrimary)
			}, ts.altKeys)
		}},
		{"a drag from the price axis", func(t *testing.T, ts *testShell) int {
			r := ts.regions.chart
			p := f32.Pt(float32(r.Max.X)-30, float32(r.Min.Y+r.Max.Y)/2)
			return ts.held(p, func() {
				ts.w.Pointer(pointer.Move, p.X-300, p.Y, pointer.ButtonPrimary)
			}, ts.altKeys)
		}},
		{"press, move and key in one frame", func(t *testing.T, ts *testShell) int {
			p := ts.chartPt(0.5, 0.5)
			ts.w.Move(p.X, p.Y)
			ts.w.Send(
				ts.w.PointerEvent(pointer.Press, p.X, p.Y, pointer.ButtonPrimary),
				ts.w.PointerEvent(pointer.Move, p.X+40, p.Y+30, pointer.ButtonPrimary),
				key.Event{Name: "H", Modifiers: key.ModAlt, State: key.Press},
				key.Event{Name: "H", Modifiers: key.ModAlt, State: key.Release},
			)
			ts.w.Pointer(pointer.Release, p.X+40, p.Y+30, 0)
			ts.w.Frame()
			return len(ts.savedDrawings(btc))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts, _ := drawShell(t)
			if n := tc.run(t, ts); n != 2 {
				t.Errorf("%d drawings: %v", n, drawingIDs(ts.savedDrawings(btc)))
			}
			// Once the button is up, the key works.
			ts.instant("H", ts.chartPt(0.5, 0.5))
			if n := len(ts.savedDrawings(btc)); n != 3 {
				t.Errorf("after the release: %d drawings", n)
			}
		})
	}
}

// The line tools' edits carry TradingView's undo labels (30.6): a body drag of a Horizontal line is "move
// drawing(s)", a drag of a Vertical line's square handle "change point".
func TestTheLevelsUndoLabels(t *testing.T) {
	ts, _ := drawShell(t)
	ts.instant("H", ts.chartPt(0.5, 0.4))
	x, y := ts.onDrawing(t, *ts.newest(t, 2).ID)
	x -= 200 // on the line, away from its handle at 90%
	ts.w.Drag(x, y, x, y+40, 4)
	ts.w.Frame()
	if e, _ := ts.undos.CanUndo(); e.Label != "move drawing(s)" {
		t.Errorf("a Horizontal line's body drag: %q", e.Label)
	}
	ts.instant("V", ts.chartPt(0.4, 0.5))
	v := ts.newest(t, 3)
	r, ok := ts.chart.DrawingBox(*v.ID)
	if !ok {
		t.Fatal("the Vertical line isn't drawn")
	}
	o := ts.regions.chart.Min
	// Its square handle, at 90% of the pane's height on the line.
	hx, hy := float32(o.X)+float32(r.Min.X+r.Max.X)/2, float32(o.Y+r.Min.Y)+0.9*float32(r.Dy())
	ts.w.Drag(hx, hy, hx+60, hy, 4)
	ts.w.Frame()
	if e, _ := ts.undos.CanUndo(); e.Label != "change point" {
		t.Errorf("a Vertical line's handle drag: %q", e.Label)
	}
	if got := ts.savedDrawings(btc)[3]; *got.Points[0].Time == *v.Points[0].Time || *got.Points[0].Price != *v.Points[0].Price {
		t.Errorf("the handle's drag moved the point from %v to %v", oneJSON(t, v), oneJSON(t, got))
	}
}

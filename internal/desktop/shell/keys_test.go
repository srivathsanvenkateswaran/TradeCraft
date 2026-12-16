package shell

import (
	"fmt"
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// keyShell is a shell with its first chart on screen whose letter and digit handlers record what they get.
type keyShell struct {
	*testShell
	letters, digits []string
}

func newKeyShell(t *testing.T) *keyShell {
	t.Helper()
	ts := openTestShell(t, "{"+btcEMAAndRSI+"}", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	// The EMA and the RSI land after the bars, and their labels can widen the price axis, which moves the
	// bars: a test that notes where they are has to wait for them.
	waitForStudies(t, ts)
	ks := &keyShell{testShell: ts}
	ts.onLetter(func(l string) { ks.letters = append(ks.letters, l) })
	ts.onDigit(func(d string) { ks.digits = append(ks.digits, d) })
	ts.w.Frame() // the shell reads letters and digits from this frame on
	return ks
}

// logKey is the log key of the state's pane on screen, or nil when it has none.
func (ks *keyShell) logKey() *bool {
	var on *bool
	ks.store.View(func(st *state.State) {
		if p := activePane(st); p >= 0 && st.Panes[p].Log != nil {
			v := *st.Panes[p].Log
			on = &v
		}
	})
	return on
}

// where is the bar under x 100 of the chart, and the bars' spacing.
func (ks *keyShell) where() (float64, float64) { return ks.chart.IndexAt(100), ks.chart.Spacing() }

// pan drags the chart 300 px to the right.
func (ks *keyShell) pan(t *testing.T) {
	t.Helper()
	before, _ := ks.where()
	ks.w.Drag(600, 400, 900, 400, 6)
	if after, _ := ks.where(); after == before {
		t.Fatal("the drag didn't pan the chart")
	}
}

// send sends one key event.
func (ks *keyShell) send(name key.Name, mods key.Modifiers, st key.State) {
	ks.w.Send(key.Event{Name: name, Modifiers: mods, State: st})
}

// withField lays a text field out in the strip under the shell, at (10, 4) of it, and reports from then on
// whether the shell's FocusSet says that a field is typed in at the start of a frame.
func (ks *keyShell) withField() (f *kit.TextField, typing func() bool) {
	f = &kit.TextField{Width: 120}
	var at bool
	ks.below = func(gtx layout.Context) {
		at = ks.focus.Typing(gtx)
		gtx.Constraints.Min = image.Point{}
		defer op.Offset(image.Pt(10, 4)).Push(gtx.Ops).Pop()
		f.Layout(gtx, ks.th, &ks.focus)
	}
	ks.w.Frame()
	return f, func() bool { ks.w.Frame(); return at }
}

func isOn(b *bool) bool  { return b != nil && *b }
func isOff(b *bool) bool { return b != nil && !*b }

// logText is a log key as it is written: true, false, or absent.
func logText(b *bool) string {
	if b == nil {
		return "absent"
	}
	return fmt.Sprint(*b)
}

func TestShortcutsReachTheChart(t *testing.T) {
	ks := newKeyShell(t)
	ks.w.Press("L", key.ModAlt)
	if ks.chart.Mode() != scale.Log || !isOn(ks.logKey()) {
		t.Fatalf("after ⌥L the chart is %v and the state's log %v", ks.chart.Mode(), logText(ks.logKey()))
	}
	ks.w.Press("L", key.ModAlt)
	if ks.chart.Mode() != scale.Normal || !isOff(ks.logKey()) {
		t.Fatalf("after ⌥L again the chart is %v and the state's log %v", ks.chart.Mode(), logText(ks.logKey()))
	}
	ks.w.Press("P", key.ModAlt)
	if ks.chart.Mode() != scale.Percent {
		t.Fatalf("after ⌥P the chart is %v", ks.chart.Mode())
	}
	// Percent and log replace each other, in the chart and in the state.
	ks.w.Press("L", key.ModAlt)
	if ks.chart.Mode() != scale.Log || !isOn(ks.logKey()) {
		t.Fatalf("⌥L from percent: the chart is %v and the state's log %v", ks.chart.Mode(), logText(ks.logKey()))
	}
	ks.w.Press("P", key.ModAlt)
	if ks.chart.Mode() != scale.Percent || !isOff(ks.logKey()) {
		t.Fatalf("⌥P from log: the chart is %v and the state's log %v", ks.chart.Mode(), logText(ks.logKey()))
	}
	ks.w.Press("P", key.ModAlt)
	if ks.chart.Mode() != scale.Normal {
		t.Fatalf("after ⌥P again the chart is %v", ks.chart.Mode())
	}
	ks.w.Press("I", key.ModAlt)
	if !ks.chart.Inverted() {
		t.Fatal("⌥I didn't invert the scale")
	}
	ks.w.Press("I", key.ModAlt)
	if ks.chart.Inverted() {
		t.Fatal("⌥I again left the scale inverted")
	}

	// ⌥R goes back to the first view.
	x0, sp0 := ks.where()
	ks.pan(t)
	ks.w.Press("R", key.ModAlt)
	if x, sp := ks.where(); math.Abs(x-x0) > 1e-9 || math.Abs(sp-sp0) > 1e-9 || !ks.chart.AutoScale() {
		t.Errorf("after ⌥R bar %v at x 100 and spacing %v, auto %v; the first view had %v and %v",
			x, sp, ks.chart.AutoScale(), x0, sp0)
	}
	// Percent and inverted are the chart's until they have keys in the state (Task 48).
	// The first change wrote the default pane, with the log key.
	pane := written(t, ks.testShell)["panes"].([]any)[0].(map[string]any)
	if pane["log"] != false || pane["scale"] != nil || pane["inverted"] != nil {
		t.Errorf("the pane is %v", pane)
	}
}

func TestNoShortcutWhileTyping(t *testing.T) {
	ks := newKeyShell(t)
	ks.pan(t)
	x, sp := ks.where()
	_, typing := ks.withField()
	ks.w.Click(20, 800-belowStrip+15)
	if !typing() {
		t.Fatal("the field didn't get the keyboard")
	}
	ks.w.Press("L", key.ModAlt)
	ks.w.Press("R", key.ModAlt)
	ks.w.Press("E", 0)
	ks.w.Press("4", 0)
	if ks.chart.Mode() != scale.Normal || ks.logKey() != nil {
		t.Errorf("⌥L while typing: the chart is %v and the state's log %v", ks.chart.Mode(), logText(ks.logKey()))
	}
	if x2, sp2 := ks.where(); x2 != x || sp2 != sp {
		t.Errorf("⌥R while typing moved the chart from %v, %v to %v, %v", x, sp, x2, sp2)
	}
	if len(ks.letters) > 0 || len(ks.digits) > 0 || ks.host.Any() {
		t.Errorf("while typing the letters %q and digits %q were taken; a popup is open: %v", ks.letters, ks.digits, ks.host.Any())
	}
	if !typing() {
		t.Error("the field lost the keyboard")
	}
}

// The first letter opens a popup with a field that asks for the keyboard. Gio gives it the keyboard in the
// next frame, so the shell keeps reading the letters that came in the same frame and the handler inserts them.
func TestTypingIsAskedOncePerFrame(t *testing.T) {
	ks := newKeyShell(t)
	f := &kit.TextField{Width: 200}
	opened := false
	p := &kit.Popup{Place: kit.Centered, Content: func(gtx layout.Context) layout.Dimensions {
		if opened {
			opened = false
			text := f.Text()
			f.Focus(gtx)
			f.SetText(text)
		}
		return f.Layout(gtx, ks.th, &ks.focus)
	}}
	var got []string
	ks.onLetter(func(l string) {
		got = append(got, l)
		if !ks.host.IsOpen(p) {
			ks.host.Open(p)
			f.SetText("")
			opened = true
		}
		f.Insert(l)
	})
	ks.w.Frame()
	ks.w.Send(
		key.Event{Name: "E", State: key.Press}, key.Event{Name: "T", State: key.Press}, key.Event{Name: "H", State: key.Press},
	)
	if !slices.Equal(got, []string{"E", "T", "H"}) || f.Text() != "ETH" {
		t.Fatalf("the handler got %q and the field has %q", got, f.Text())
	}
	for _, r := range "USDT" {
		ks.w.Type(string(r))
		ks.w.Press(key.Name(r), 0)
	}
	if f.Text() != "ETHUSDT" || len(got) != 3 {
		t.Errorf("after typing the field has %q and the handler got %q", f.Text(), got)
	}
}

func TestNoShortcutUnderADialogOrMenu(t *testing.T) {
	ks := newKeyShell(t)
	box := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(200, 100)} }
	for _, p := range []*kit.Popup{
		{Place: kit.Centered, Modal: true, Content: box},
		{At: image.Rect(100, 100, 140, 120), Place: kit.Below, Content: box},
	} {
		ks.host.Open(p)
		ks.w.Frame()
		ks.w.Press("L", key.ModAlt)
		ks.w.Press("I", key.ModAlt)
		ks.w.Press("E", 0)
		ks.w.Press("4", 0)
		if ks.chart.Mode() != scale.Normal || ks.chart.Inverted() || len(ks.letters) > 0 || len(ks.digits) > 0 {
			t.Errorf("under a popup (modal %v) the chart is %v, inverted %v, letters %q, digits %q",
				p.Modal, ks.chart.Mode(), ks.chart.Inverted(), ks.letters, ks.digits)
		}
		if !ks.host.IsOpen(p) {
			t.Fatalf("the popup (modal %v) closed", p.Modal)
		}
		ks.host.Close(p)
		ks.w.Frame()
	}
	ks.w.Press("L", key.ModAlt)
	if ks.chart.Mode() != scale.Log {
		t.Errorf("after the popups closed ⌥L left the chart %v", ks.chart.Mode())
	}
}

func TestAHeldKeyCountsOnce(t *testing.T) {
	ks := newKeyShell(t)
	// AppKit and browsers repeat a held key's press, with no release between.
	for i := range 3 {
		ks.send("L", key.ModAlt, key.Press)
		if ks.chart.Mode() != scale.Log {
			t.Fatalf("after press %d of a held ⌥L the chart is %v", i+1, ks.chart.Mode())
		}
	}
	ks.send("L", key.ModAlt, key.Release)
	ks.send("L", key.ModAlt, key.Press)
	if ks.chart.Mode() != scale.Normal {
		t.Errorf("a second ⌥L after the release left the chart %v", ks.chart.Mode())
	}
}

// macOS sends the letter's release without ⌥ when ⌥ went up first. The release of ⌥ ends the press, whether
// the shell reads letters or not.
func TestAltReleasedFirst(t *testing.T) {
	for _, letters := range []bool{false, true} {
		ts := openTestShell(t, "{"+btcEMAAndRSI+"}", &memPrefs{}, image.Pt(1280, 800), 1)
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		waitForStudies(t, ts) // the EMA and the RSI land before the keys, as in newKeyShell
		ks := &keyShell{testShell: ts}
		if letters {
			ks.onLetter(func(l string) { ks.letters = append(ks.letters, l) })
			ks.w.Frame()
		}
		ks.send("L", key.ModAlt, key.Press)
		ks.send(key.NameAlt, 0, key.Release)
		ks.send("L", 0, key.Release)
		ks.send("L", key.ModAlt, key.Press)
		if ks.chart.Mode() != scale.Normal {
			t.Errorf("reading letters %v: ⌥L, ⌥ up, L up, ⌥L left the chart %v", letters, ks.chart.Mode())
		}
		if len(ks.letters) > 0 {
			t.Errorf("the release of L went to the letters: %q", ks.letters)
		}
	}
}

func TestBlurEndsAHeldKey(t *testing.T) {
	ks := newKeyShell(t)
	ks.send("L", key.ModAlt, key.Press)
	// The window lost the focus with ⌥L down: its release goes to another window.
	ks.Blur()
	ks.send("L", key.ModAlt, key.Press)
	if ks.chart.Mode() != scale.Normal {
		t.Errorf("⌥L, blur, ⌥L left the chart %v", ks.chart.Mode())
	}
}

func TestLettersAndDigitsGoToTheirHandlers(t *testing.T) {
	ks := newKeyShell(t)
	ks.w.Press("E", 0)
	ks.w.Press("E", key.ModShift)
	ks.w.Press("4", 0)
	ks.w.Press("Z", 0)
	ks.w.Press("0", 0)
	if !slices.Equal(ks.letters, []string{"E", "E", "Z"}) || !slices.Equal(ks.digits, []string{"4", "0"}) {
		t.Fatalf("letters %q, digits %q", ks.letters, ks.digits)
	}
	ks.letters, ks.digits = nil, nil
	for _, k := range []struct {
		name key.Name
		mods key.Modifiers
	}{
		{key.NameF5, 0}, {key.NameLeftArrow, 0}, {key.NameSpace, 0}, {key.NameReturn, 0},
		{"E", key.ModAlt}, {"E", key.ModCtrl}, {"4", key.ModAlt}, {"A", key.ModShortcut},
	} {
		ks.w.Press(k.name, k.mods)
	}
	if len(ks.letters) > 0 || len(ks.digits) > 0 {
		t.Errorf("other keys went to the handlers: letters %q, digits %q", ks.letters, ks.digits)
	}
}

// Letters and digits typed faster than a frame go to the handler that got the frame's first one: "1D" stays
// in the change-interval box, "1INCH" and "ES1!" in symbol search.
func TestTypingFastStaysInOneHandler(t *testing.T) {
	for _, tc := range []struct {
		keys            []key.Event
		letters, digits []string
	}{
		{[]key.Event{{Name: "1"}, {Name: "D"}}, nil, []string{"1", "D"}},
		{[]key.Event{{Name: "1"}, {Name: "I"}, {Name: "N"}, {Name: "C"}, {Name: "H"}}, nil, []string{"1", "I", "N", "C", "H"}},
		{[]key.Event{{Name: "E"}, {Name: "S"}, {Name: "1"}, {Name: "1", Modifiers: key.ModShift}}, []string{"E", "S", "1", "1"}, nil},
		{[]key.Event{{Name: "B"}, {Name: "4"}, {Name: "L", Modifiers: key.ModAlt}, {Name: "4"}}, []string{"B", "4", "4"}, nil},
	} {
		ks := newKeyShell(t)
		evs := make([]event.Event, len(tc.keys)) // one Send: no frame between them
		for i, e := range tc.keys {
			evs[i] = e
		}
		ks.w.Send(evs...)
		if !slices.Equal(ks.letters, tc.letters) || !slices.Equal(ks.digits, tc.digits) {
			t.Errorf("%v: letters %q, digits %q; want %q and %q", tc.keys, ks.letters, ks.digits, tc.letters, tc.digits)
		}
		// The next frame starts afresh.
		ks.letters, ks.digits = nil, nil
		ks.w.Press("7", 0)
		ks.w.Press("Q", 0)
		if !slices.Equal(ks.letters, []string{"Q"}) || !slices.Equal(ks.digits, []string{"7"}) {
			t.Errorf("after %v, one key a frame: letters %q, digits %q", tc.keys, ks.letters, ks.digits)
		}
	}
}

// In a browser Gio reports the Back button as a key and, when something takes it, sends the browser forward
// again. The keys a browser keeps for itself aren't taken either, nor Tab, with which Gio moves the focus. A
// key nothing takes asks for no frame.
func TestBackIsNotTaken(t *testing.T) {
	ks := newKeyShell(t)
	ks.cfg.Web = true
	ks.keys.filters = nil // made again for the page
	ks.w.Frame()
	for _, e := range []key.Event{
		{Name: key.NameBack},
		{Name: "T", Modifiers: key.ModShortcut, State: key.Press},
		{Name: "W", Modifiers: key.ModShortcut, State: key.Press},
		{Name: "L", Modifiers: key.ModShortcut, State: key.Press},
		{Name: "N", Modifiers: key.ModShortcut, State: key.Press},
		{Name: "T", Modifiers: key.ModCtrl, State: key.Press},
		{Name: "W", Modifiers: key.ModCtrl, State: key.Press},
		{Name: "L", Modifiers: key.ModCtrl, State: key.Press},
		{Name: "N", Modifiers: key.ModCtrl, State: key.Press},
	} {
		n := ks.w.Frames()
		ks.w.Send(e)
		if ks.w.Frames() != n {
			t.Errorf("%v %v was taken: %d frames", e.Modifiers, e.Name, ks.w.Frames()-n)
		}
	}
	for _, b := range bindings {
		if !b.Web {
			t.Errorf("%v is kept from the browser page, which 1b's shortcuts don't need", b.Keys.Label("darwin"))
		}
	}
}

func TestPressOnTheChartLeavesTheField(t *testing.T) {
	ks := newKeyShell(t)
	_, typing := ks.withField()
	ks.w.Click(20, 800-belowStrip+15)
	if !typing() {
		t.Fatal("the field didn't get the keyboard")
	}
	ks.w.Click(640, 400)
	if typing() {
		t.Fatal("after a click on the chart the field still has the keyboard")
	}
	ks.w.Press("L", key.ModAlt)
	if ks.chart.Mode() != scale.Log {
		t.Errorf("⌥L after the click on the chart left it %v", ks.chart.Mode())
	}
}

// Every key the shell reads hides a tooltip, as the kit's widgets hide it for theirs, except ⌥ alone, which
// it reads only for its release. Tab isn't the shell's
// (TestBackIsNotTaken): Gio moves the focus with it, and a kit widget that gets the focus hides the tooltip
// (the kit's TestTabHidesTheTooltip, which comes with the kit branch's latest commits).
func TestKeysHideTheTooltip(t *testing.T) {
	ks := newKeyShell(t)
	b := &kit.Button{Kind: kit.Bar, Label: "Indicators", Tip: kit.Tip{Name: "Indicators, metrics"}}
	ks.below = func(gtx layout.Context) {
		gtx.Constraints.Min = image.Point{}
		defer op.Offset(image.Pt(300, 2)).Push(gtx.Ops).Pop()
		b.Layout(gtx, ks.th)
	}
	ks.w.Frame()
	shown := func() bool { _, ok := ks.w.Find("Indicators, metrics"); return ok }
	for _, tc := range []struct {
		name  string
		press func()
	}{
		{"⌥L", func() { ks.w.Press("L", key.ModAlt) }},
		{"a letter", func() { ks.w.Press("E", 0) }},
		{"a digit", func() { ks.w.Press("4", 0) }},
	} {
		ks.w.Move(640, 400)
		ks.w.Advance(time.Second)
		ks.w.Move(310, 800-belowStrip+15)
		ks.w.Advance(time.Second)
		if !shown() {
			t.Fatalf("no tooltip before %s", tc.name)
		}
		tc.press()
		if shown() {
			t.Errorf("the tooltip is there after %s", tc.name)
		}
	}
	ks.w.Move(640, 400)
	ks.w.Advance(time.Second)
	ks.w.Move(310, 800-belowStrip+15)
	ks.w.Advance(time.Second)
	ks.send(key.NameAlt, key.ModAlt, key.Press)
	ks.w.Advance(time.Second)
	if !shown() {
		t.Error("⌥ alone hid the tooltip")
	}
	ks.send(key.NameAlt, 0, key.Release)
	if !shown() {
		t.Error("the release of ⌥ hid the tooltip")
	}
}

// A page takes ⌥ with these letters from the browser and no others.
func TestThePagesAltKeys(t *testing.T) {
	got := ""
	for r := 'A'; r <= 'Z'; r++ {
		if PageHasAlt(string(r)) {
			got += string(r)
		}
	}
	if want := "ACDFGHIJLPRTV"; got != want { // A is Add alert's and D the data window's, which their files add (addPageAlt)
		t.Errorf("a page has %q with Alt, want %q", got, want)
	}
	for _, name := range []string{"", "/", "l", "1"} {
		if PageHasAlt(name) {
			t.Errorf("a page has %q with Alt", name)
		}
	}
}

// ← and → move the chart by a bar each time, also while they are held. In a text field they move the caret, and
// with ⌥ they are not the chart's.
func TestTheArrowsMoveTheChart(t *testing.T) {
	ks := newKeyShell(t)
	offset, spacing := ks.chart.RightOffset(), ks.chart.Spacing()
	for _, tc := range []struct {
		name key.Name
		mods key.Modifiers
		want float64
	}{
		{key.NameLeftArrow, 0, offset - 1}, {key.NameLeftArrow, 0, offset - 2}, {key.NameRightArrow, 0, offset - 1},
		{key.NameRightArrow, 0, offset}, {key.NameRightArrow, 0, offset + 1}, {key.NameLeftArrow, key.ModAlt, offset + 1},
	} {
		ks.send(tc.name, tc.mods, key.Press) // without a release, as a held key repeats
		if got := ks.chart.RightOffset(); math.Abs(got-tc.want) > 1e-9 || ks.chart.Spacing() != spacing {
			t.Fatalf("%v with %v: the last bar is %v bars from the edge, want %v", tc.name, tc.mods, got, tc.want)
		}
	}
	_, typing := ks.withField()
	ks.w.Click(20, 800-belowStrip+15)
	if !typing() {
		t.Fatal("the field didn't get the keyboard")
	}
	was := ks.chart.RightOffset()
	ks.send(key.NameLeftArrow, 0, key.Press)
	if ks.chart.RightOffset() != was {
		t.Error("an arrow in a text field moved the chart")
	}
}

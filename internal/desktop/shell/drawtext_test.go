package shell

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// The text box on the chart (Task D54), with a test tool in the place of Text: one click, a label with the
// text at the point, from its top left corner, and "Add text" there at half the text's opacity while it is
// selected without a text.

// testTextTool is the test tool's behaviour.
var testTextTool = drawings.Behaviour{
	Text: true,
	// As the app's Text, it writes its text colour: a Text without one is the browser's.
	Finish: func(d *drawings.Drawing, _ drawings.Space, _ bool) {
		d.Raw.Style = &state.Style{TextColor: new("#2962ff")}
	},
	Build: func(d *drawings.Drawing, sp drawings.Space, lk drawings.Look, out *drawings.Scene) {
		p := d.Points[0]
		st := d.Style()
		text, col := d.Text(), st.Text
		if text == "" {
			if !lk.Selected && !d.Typing {
				return
			}
			text, col.A = "Add text", col.A/2
		}
		out.Labels = append(out.Labels, drawings.Label{
			At: drawings.Pt{X: sp.X(p.Time), Y: sp.Y(p.Price)}, Lines: strings.Split(text, "\n"), Color: col,
			Size: st.FontSize, LineGap: 1.2 * st.FontSize, Body: true, Editable: true,
		})
	},
}

// textJSON is a saved drawing of the test tool, X, at bar 460 and the price 110, with text.
func textJSON(text string) string {
	return fmt.Sprintf(`{"id":"X","type":"text","points":[{"time":%d,"price":110}],"text":%q,"color":"#2962ff","style":{"textColor":"#2962ff"}}`,
		openBarTime(460), text)
}

// textShell is drawShell with the test tool in Text's place and, unless text is "", the drawing X with it.
func textShell(t *testing.T, text string) (*testShell, *int) {
	t.Helper()
	t.Cleanup(drawings.Override("text", testTextTool))
	var more []string
	if text != "" {
		more = append(more, textJSON(text))
	}
	return drawShell(t, more...)
}

// onText is the middle of where drawing id's text is on screen, in the window's px.
func (ts *testShell) onText(t *testing.T, id string) (float32, float32) {
	t.Helper()
	r, ok := ts.chart.TextRect(id)
	if !ok {
		t.Fatalf("drawing %s has no text on screen", id)
	}
	r = r.Add(ts.regions.chart.Min)
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

// openX selects X with a click on its text and opens its box with another.
func (ts *testShell) openX(t *testing.T) {
	t.Helper()
	x, y := ts.onText(t, "X")
	ts.w.Click(x, y)
	if sel, _ := ts.chart.Selected(); sel != "X" || ts.text.open {
		t.Fatalf("the first click selected %q, and the box is open: %v", sel, ts.text.open)
	}
	ts.w.Click(x, y)
	ts.w.Frame()
	if !ts.text.open || ts.text.id != "X" || !ts.inField() {
		t.Fatalf("the second click didn't open X's box with the keyboard")
	}
}

// inField is whether a text field has the keyboard, after a frame.
func (ts *testShell) inField() bool {
	ts.w.Frame()
	return ts.InField()
}

// savedText is drawing id's text in the state of sym, and whether it has the key.
func (ts *testShell) savedText(sym, id string) (string, bool) {
	ds := ts.savedDrawings(sym)
	if i := indexOf(ds, id); i >= 0 && ds[i].Text != nil {
		return *ds[i].Text, true
	}
	return "", false
}

// The box opens where the chart says the text goes, focused, in the text's colour and size, and the press
// that placed the drawing writes nothing.
func TestTheBoxOpensWhereTheChartSays(t *testing.T) {
	ts, writes := textShell(t, "")
	ts.armTool("text")
	x, y := ts.inChart(0.4, 0.5)
	ts.w.Click(x, y)
	ts.w.Frame()
	b := &ts.text
	if !b.open || !b.pending || !ts.inField() {
		t.Fatalf("the box isn't open on a new drawing with the keyboard: open %v, pending %v", b.open, b.pending)
	}
	r, ok := ts.chart.TextRect(b.id)
	if !ok || r != b.rect {
		t.Errorf("the box is at %v, the chart says %v (%v)", b.rect, r, ok)
	}
	// The label is from the point's top left corner: the bar's middle, at the click's height.
	at := r.Min.Add(ts.regions.chart.Min)
	if dx, dy := float32(at.X)-x, float32(at.Y)-y; dx < -4 || dx > 4 || dy < -1 || dy > 1 {
		t.Errorf("the text starts at %v, the click was at %v, %v", at, x, y)
	}
	if blue := (&drawings.Drawing{}).Style().Text; b.field.Color != blue || b.field.TextSize != 14 {
		t.Errorf("the box's text is %v, %v sp", b.field.Color, b.field.TextSize)
	}
	if sel, _ := ts.chart.Selected(); sel != b.id || ts.chart.Tool() != "" || *writes != 0 {
		t.Errorf("selected %q, the tool %q, %d writes", sel, ts.chart.Tool(), *writes)
	}
}

// While the box is open, no key is a shortcut: T, ⌥T, ⌫ and 1 edit the text.
func TestTypingInTheBoxFiresNoShortcut(t *testing.T) {
	ts, writes := textShell(t, "hi")
	ts.openX(t)
	ts.w.Type("T")
	ts.w.Press("T", key.ModAlt)
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Type("1")
	ts.w.Frame()
	if got := ts.text.field.Text(); got != "hi1" {
		t.Errorf("the box has %q", got)
	}
	if ts.chart.Tool() != "" || ts.searchOpen() || ts.boxOpen() {
		t.Errorf("the tool %q, symbol search %v, the interval box %v", ts.chart.Tool(), ts.searchOpen(), ts.boxOpen())
	}
	if _, ok := ts.savedText("BINANCE:BTCUSDT", "X"); !ok || *writes != 0 {
		t.Errorf("X was removed or written: %d writes", *writes)
	}
}

// A click elsewhere ends the box and writes what was typed, once, as one undo entry.
func TestAClickElsewhereKeepsTheText(t *testing.T) {
	ts, writes := textShell(t, "hi")
	ts.openX(t)
	ts.w.Press(key.NameEnd, 0)
	ts.w.Type(" there")
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	if text, _ := ts.savedText("BINANCE:BTCUSDT", "X"); text != "hi there" || *writes != 1 || ts.text.open {
		t.Errorf("X has %q after %d writes; the box is open: %v", text, *writes, ts.text.open)
	}
	if e, ok := ts.undos.CanUndo(); !ok || e.Label != "change text text" {
		t.Errorf("the undo entry is %q", e.Label)
	}
	if sel, _ := ts.chart.Selected(); sel != "" || ts.inField() {
		t.Errorf("selected %q, or a field has the keyboard", sel)
	}
}

// Esc ends the box with its text written, and the drawing stays selected (measurements 30.5).
func TestEscLeavesTheBox(t *testing.T) {
	ts, writes := textShell(t, "hi")
	ts.openX(t)
	ts.w.Press(key.NameEnd, 0)
	ts.w.Type("!")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if text, _ := ts.savedText("BINANCE:BTCUSDT", "X"); text != "hi!" || *writes != 1 || ts.text.open {
		t.Errorf("X has %q after %d writes; the box is open: %v", text, *writes, ts.text.open)
	}
	if sel, _ := ts.chart.Selected(); sel != "X" || ts.inField() {
		t.Errorf("selected %q, or a field has the keyboard", sel)
	}
	// The keys are the window's again: a second Esc deselects.
	ts.w.Press(key.NameEscape, 0)
	if sel, _ := ts.chart.Selected(); sel != "" {
		t.Errorf("the second Esc left %q selected", sel)
	}
}

// Esc in the empty box of a new drawing ends the box and leaves the drawing on the chart, selected with its
// placeholder, unwritten; a click elsewhere then takes it away, still unwritten (30.5).
func TestEscOnAnEmptyNewBox(t *testing.T) {
	ts, writes := textShell(t, "")
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	id := ts.text.id
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.text.open || ts.text.left == nil || *writes != 0 {
		t.Fatalf("the box is open %v, the drawing left %v, %d writes", ts.text.open, ts.text.left != nil, *writes)
	}
	if sel, _ := ts.chart.Selected(); sel != id {
		t.Errorf("selected %q, want the new drawing", sel)
	}
	if _, ok := ts.chart.TextRect(id); !ok {
		t.Error("the new drawing's placeholder isn't on the chart")
	}
	// A click on it opens its box again, still new.
	ts.w.Click(ts.onText(t, id))
	ts.w.Frame()
	if !ts.text.open || !ts.text.pending || ts.text.id != id {
		t.Fatalf("a click on the placeholder didn't open the new drawing's box")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	if _, ok := ts.chart.TextRect(id); ok || ts.text.left != nil || *writes != 0 || len(ts.savedDrawings("BINANCE:BTCUSDT")) != 2 {
		t.Errorf("the deselected drawing is still there, or was written: %d writes", *writes)
	}
}

// A box closed with its text as it was writes nothing and adds no undo entry.
func TestAnUnchangedTextWritesNothing(t *testing.T) {
	ts, writes := textShell(t, "hi")
	ts.openX(t)
	ts.w.Type("!")
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	if *writes != 0 || ts.text.open {
		t.Errorf("%d writes; the box is open: %v", *writes, ts.text.open)
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("an undo entry")
	}
}

// A change of symbol ends the box, and the text is written to the drawing on its own symbol.
func TestTheBoxEndsWhenTheSymbolChanges(t *testing.T) {
	ts, _ := textShell(t, "hi")
	ts.openX(t)
	ts.w.Press(key.NameEnd, 0)
	ts.w.Type(" all")
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if text, _ := ts.savedText("BINANCE:BTCUSDT", "X"); text != "hi all" || ts.text.open {
		t.Errorf("X has %q; the box is open: %v", text, ts.text.open)
	}
	if ds := ts.savedDrawings("BINANCE:ETHUSDT"); len(ds) != 1 {
		t.Errorf("ETHUSDT has %v", drawingIDs(ds))
	}
	if ts.inField() {
		t.Error("a field has the keyboard")
	}
	// Undo takes the text back on BTCUSDT.
	if e, ok := ts.undos.CanUndo(); !ok || e.Label != "change text text" || e.Symbol != "BINANCE:BTCUSDT" {
		t.Errorf("the undo entry is %+v", e)
	}
}

// While the box is open the caret's blink asks for frames; once it is closed nothing does but the clock, once
// a minute on bars that aren't live.
func TestTheCaretIsTheOnlyTimedFrame(t *testing.T) {
	t.Cleanup(drawings.Override("text", testTextTool))
	js := `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"drawings":{"BINANCE:BTCUSDT":[` +
		fmt.Sprintf(`{"id":"X","type":"text","points":[{"time":%d,"price":110}],"text":"hi"}`, closedBars[460].Time) + `]}}`
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.bars = closedBars })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	rx, ry := ts.underTheColumn(t)
	ts.w.Move(rx, ry)
	ts.openX(t)
	if at, ok := ts.w.Wakeup(); !ok || at.Sub(ts.w.Now()) > time.Second {
		t.Errorf("with the box open the next frame is at %v (%v), now %v", at, ok, ts.w.Now())
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Press(key.NameEscape, 0)
	ts.w.Move(rx, ry+10)
	ts.w.Frame()
	frames := ts.w.Frames()
	ts.w.Advance(10 * time.Second)
	if n := ts.w.Frames() - frames; n > 1 {
		t.Errorf("%d frames in 10 s with the box closed", n)
	}
}

// The window losing the keyboard ends the box, with its text kept.
func TestTheBoxEndsWhenTheWindowLosesTheKeyboard(t *testing.T) {
	ts, writes := textShell(t, "hi")
	ts.openX(t)
	ts.w.Type("?")
	ts.Blur()
	ts.w.Frame()
	if text, _ := ts.savedText("BINANCE:BTCUSDT", "X"); ts.text.open || *writes != 1 || !strings.Contains(text, "?") {
		t.Errorf("X has %q after %d writes; the box is open: %v", text, *writes, ts.text.open)
	}
}

// The box over a drawing that goes out of view ends, with its text kept.
func TestTheBoxEndsWhenItsTextGoesOutOfView(t *testing.T) {
	ts, writes := textShell(t, "hi")
	ts.openX(t)
	ts.w.Type("+")
	for range 40 {
		ts.chart.Pan(-ts.chart.Spacing() * 20)
		ts.w.Frame()
		if !ts.text.open {
			break
		}
	}
	if ts.text.open || *writes != 1 {
		t.Errorf("the box is open %v after the drawing went out of view; %d writes", ts.text.open, *writes)
	}
}

// The drawn label follows the typing at once: the frame that takes a letter asks for the next one, which
// draws the drawing with it, rather than waiting for the caret's blink.
func TestTheLabelFollowsTheTypingAtOnce(t *testing.T) {
	ts, _ := textShell(t, "hi")
	ts.openX(t)
	before, _ := ts.chart.TextRect("X")
	ts.w.Type("WWW") // and the frames it asks for at once, with no time passing
	after, _ := ts.chart.TextRect("X")
	if after.Dx() <= before.Dx() {
		t.Errorf("the text is %v wide after three letters, %v before", after.Dx(), before.Dx())
	}
}

// The box doesn't wrap a long line, as the drawn text doesn't, and what goes past the plot is cut off there,
// not drawn over the price axis.
func TestTheBoxKeepsALongLineOnOneLine(t *testing.T) {
	ts, _ := textShell(t, "hi")
	ts.openX(t)
	one := ts.text.size.Y
	ts.w.Type(strings.Repeat("a long line ", 40))
	ts.w.Frame()
	if ts.text.size.Y != one {
		t.Errorf("a long line made the box %d high, one line is %d", ts.text.size.Y, one)
	}
	if ts.text.clip.Max.X > ts.regions.chart.Min.X+ts.chart.PlotRect().Max.X {
		t.Errorf("the box is cut at %v, past the plot %v", ts.text.clip, ts.chart.PlotRect())
	}
}

// A new drawing left empty with Esc can be dragged: it moves, stays selected and still isn't written.
func TestAnEmptyTextLeftWithEscCanBeDragged(t *testing.T) {
	ts, writes := textShell(t, "")
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	id := ts.text.id
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	r, _ := ts.chart.TextRect(id)
	x, y := ts.onText(t, id)
	ts.w.Drag(x, y, x+60, y+40, 6)
	ts.w.Frame()
	moved, ok := ts.chart.TextRect(id)
	if !ok || ts.text.left == nil || moved.Min.X <= r.Min.X || moved.Min.Y <= r.Min.Y {
		t.Fatalf("after a drag the Text is at %v (%v), was at %v", moved, ok, r)
	}
	if sel, _ := ts.chart.Selected(); sel != id || *writes != 0 {
		t.Errorf("selected %q, %d writes", sel, *writes)
	}
	at := ts.text.left.Points[0]
	// Typed in, it is written where it was dragged to.
	ts.w.Click(ts.onText(t, id))
	ts.w.Frame()
	ts.w.Type("moved")
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	ds := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 3 || *ds[2].Points[0].Time != *at.Time || *ds[2].Points[0].Price != *at.Price {
		t.Errorf("wrote %v; the dragged Text was at %v, %v", drawingIDs(ds), *at.Time, *at.Price)
	}
}

// Text typed in the open box is kept when the shell closes and when its tab is hidden, which lays out no frame
// that would end the box; a new Text as well as a saved one.
func TestTypedTextIsKeptWhenTheShellGoes(t *testing.T) {
	for _, how := range []string{"close", "hide"} {
		for _, made := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, new %v", how, made), func(t *testing.T) {
				ts, _ := textShell(t, "old")
				id := "X"
				if made {
					ts.armTool("text")
					ts.w.Click(ts.inChart(0.4, 0.5))
					ts.w.Frame()
					id = ts.text.id
				} else {
					ts.openX(t)
				}
				ts.text.field.SetText("typed")
				if how == "close" {
					ts.Close()
				} else {
					ts.SetHidden(true)
				}
				if got, _ := ts.savedText(btc, id); got != "typed" {
					t.Errorf("the saved text is %q", got)
				}
				if ts.text.open {
					t.Error("the box is still open")
				}
			})
		}
	}
}

// textLayouts is layouts A and B of the same symbol and interval, with the drawing X in A: in the list of its
// charts, or in the global one.
func textLayouts(inA bool, more string) string {
	in, global := "", textJSON("old")
	if inA {
		in, global = global, in
	}
	const pane = `"layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]`
	return `{` + more + `"layoutId":"A","drawings":{"BINANCE:BTCUSDT":[` + global + `]},"layouts":{` +
		`"A":{"name":"Alpha",` + pane + `,"drawings":{"BINANCE:BTCUSDT":[` + in + `]},"opened":9},` +
		`"B":{"name":"Beta",` + pane + `,"opened":5}}}`
}

// openNew places a new Text and leaves its box open.
func (ts *testShell) openNew(t *testing.T) {
	t.Helper()
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	if !ts.text.open || !ts.text.pending {
		t.Fatal("no box opened for a new Text")
	}
}

const inLayoutMode = `"settings":{"drawingsSync":"layout"},`

// Text typed on layout A's chart never goes to another layout. The window that leaves A itself writes the text to
// A, in the update that leaves, and a copy has it too.
func TestTypedTextStaysWithItsLayout(t *testing.T) {
	for name, leave := range map[string]func(*testShell){
		"open":    func(ts *testShell) { ts.openLayout("B") },
		"new":     func(ts *testShell) { ts.newLayout("C") },
		"copy":    func(ts *testShell) { ts.copyLayout() },
		"save as": func(ts *testShell) { ts.saveLayoutAs("C") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Cleanup(drawings.Override("text", testTextTool))
			ts, n := bookShell(t, textLayouts(false, inLayoutMode))
			ts.openNew(t)
			ts.text.field.SetText("typed")
			n.Store(0)
			leave(ts)
			if n.Load() != 1 {
				t.Errorf("%d updates", n.Load())
			}
			ts.w.Frame()
			ts.w.Frame()
			if a := ts.layoutJSON(t, "A"); !strings.Contains(a, `"typed"`) {
				t.Errorf("A is %s", a)
			}
			if b := ts.layoutJSON(t, "B"); strings.Contains(b, `"typed"`) {
				t.Errorf("B is %s", b)
			}
			if has := strings.Contains(ts.layoutJSON(t, ts.layoutID), `"typed"`); has != (name == "copy" || name == "save as") {
				t.Errorf("the layout that opened has the text: %v", has)
			}
			if ts.text.open || ts.undos.Len() != 0 {
				t.Errorf("the box is open %v, with %d undo entries", ts.text.open, ts.undos.Len())
			}
		})
	}
}

// With its layout deleted in another window, the text of a drawing that was the layout's has nowhere to go: it is
// dropped, and the window says so. A global drawing's text is saved.
func TestTypedTextOfADeletedLayout(t *testing.T) {
	for _, tc := range []struct {
		name      string
		inA, made bool
		mode      string
		lost      bool
	}{
		{"new, in layout", false, true, inLayoutMode, true},
		{"old, in layout", true, false, "", true},
		{"new, global", false, true, "", false},
		{"old, global", false, false, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(drawings.Override("text", testTextTool))
			ts, _ := bookShell(t, textLayouts(tc.inA, tc.mode))
			if tc.made {
				ts.openNew(t)
			} else {
				ts.openX(t)
			}
			ts.text.field.SetText("typed")
			ts.store.Update("other", func(st *state.State) { st.Layouts.Delete("A") })
			ts.w.Frame()
			ts.w.Frame()
			if b := ts.layoutJSON(t, "B"); ts.layoutID != "B" || strings.Contains(b, `"typed"`) {
				t.Errorf("the window is on %q; B is %s", ts.layoutID, b)
			}
			if saved := strings.Contains(string(ts.store.Raw()), `"typed"`); saved == tc.lost {
				t.Errorf("the text is in the state: %v", saved)
			}
			if said := ts.saw("deleted in another window"); said != tc.lost {
				t.Errorf("the window says the text wasn't saved: %v", said)
			}
			if ts.text.open {
				t.Error("the box is still open")
			}
		})
	}
}

package chart

import (
	"image"
	"math"
	"strings"
	"testing"

	"gioui.org/io/input"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// editableLabel is a label of a drawing's text in a box, as a Note has it.
func editableLabel(out *drawings.Scene) {
	out.Labels = append(out.Labels, drawings.Label{
		At: drawings.Pt{X: 300, Y: 200}, Lines: []string{"Earnings", "next week"}, V: drawings.AlignMiddle,
		Color: red, Size: 14, Box: true, BoxFill: withAlpha(red, 255), Radius: 4, PadX: 8, PadY: 6, LineGap: 16.8, Body: true, Editable: true,
	})
}

// While a drawing's text is typed in the box over the chart (Typing), the chart draws the box of its text's
// label but not its lines, which the box shows: the text isn't seen twice. The label keeps its place.
func TestTheDrawingIsntDrawnTwice(t *testing.T) {
	c := sceneChart(t, 2, editableLabel)
	if n := len(shapesOf(c, shapeText)); n != 2 {
		t.Fatalf("%d lines of text before the box opens", n)
	}
	before := c.draw.scenes[0].Labels[0].Rect
	d := c.draw.saved[0]
	d.Typing = true
	c.Override(d)
	var r input.Router
	layoutAt(c, &r, 1600, 1000, 2)
	if n, boxes := len(shapesOf(c, shapeText)), len(shapesOf(c, shapeBox)); n != 0 || boxes != 1 {
		t.Errorf("while typing: %d lines of text and %d boxes, want none and the box", n, boxes)
	}
	if after := c.draw.scenes[0].Labels[0].Rect; after != before {
		t.Errorf("the label moved from %v to %v", before, after)
	}
}

// TextRect is the room of the lines of a drawing's Editable label, in device pixels: its Rect without the
// padding.
func TestTextRectIsTheLabelsLines(t *testing.T) {
	c := sceneChart(t, 2, editableLabel)
	l := c.draw.scenes[0].Labels[0]
	got, ok := c.TextRect("a")
	if !ok {
		t.Fatal("no text")
	}
	want := image.Rect(int(math.Round((l.Rect[0].X+8)*2)), int(math.Round((l.Rect[0].Y+6)*2)),
		int(math.Round((l.Rect[2].X-8)*2)), int(math.Round((l.Rect[2].Y-6)*2)))
	if got != want {
		t.Errorf("TextRect is %v, want %v", got, want)
	}
	if _, ok := c.TextRect("none"); ok {
		t.Error("a drawing the chart hasn't has a text")
	}
}

// One press with Text armed asks for its box: a DrawText with Pending and the place of its text, which the
// chart drew, the drawing selected, and the tool done; nothing is created, as nothing is written until the
// box closes with a text.
func TestPlacingATextAsksForItsBox(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	if !c.ArmTool("text") {
		t.Fatal("Text didn't arm")
	}
	m.pressAt(1950, 100)
	evs := c.DrawingEvents()
	// The DrawText comes from the build after the press, which draws where the text goes.
	if !sameActs(acts(evs), []DrawAct{DrawSelected, ToolDone, DrawText}) {
		t.Fatalf("the events are %v", acts(evs))
	}
	e := evs[2]
	if e.ID != "new1" || !e.Pending || e.Drawing.Type == nil || *e.Drawing.Type != "text" || e.Drawing.Text != nil {
		t.Errorf("the DrawText is %+v", e)
	}
	// The text's place is 2.5 dp right of the bar and its line's middle 10 dp below the point.
	x, y := m.at(1950, 100)
	r := c.last.ratio
	if mid := float64(e.Rect.Min.Y+e.Rect.Max.Y) / 2; math.Abs(mid-(float64(y)+10*r)) > r || math.Abs(float64(e.Rect.Min.X)-(float64(x)+2.5*r)) > r {
		t.Errorf("the text is at %v; the press was at %v, %v", e.Rect, x, y)
	}
	if c.Tool() != "" {
		t.Errorf("the tool is %q", c.Tool())
	}
	if id, _ := c.Selected(); id != "new1" {
		t.Errorf("selected %q", id)
	}
}

// With a Text selected a click on it opens its box (measurements 25.4), and a drag of it moves it instead.
func TestAClickOnASelectedTextOpensItsBox(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{textAt(t, "x", barTime(c, 1950), 100, "Retest")}, 1)
	m.frame()
	r, ok := c.TextRect("x")
	if !ok {
		t.Fatal("the text isn't drawn")
	}
	x, y := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2
	m.click(x, y)
	if a := acts(c.DrawingEvents()); !sameActs(a, []DrawAct{DrawSelected}) {
		t.Fatalf("the first click: %v", a)
	}
	m.click(x, y)
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawText}) || evs[0].ID != "x" || evs[0].Pending || evs[0].Rect != r {
		t.Fatalf("the second click: %+v", evs)
	}
	m.press(x, y)
	m.drag(x+40, y+20)
	m.release(x+40, y+20)
	if a := acts(c.DrawingEvents()); !sameActs(a, []DrawAct{DrawChanged}) {
		t.Errorf("a drag of the selected Text: %v", a)
	}
}

// textAt is a Text made by the app at time tm and price p.
func textAt(t *testing.T, id string, tm, p float64, text string) drawings.Drawing {
	t.Helper()
	d, ok := drawings.Decode(state.Drawing{
		ID: new(id), Type: new("text"), Color: new("#2962ff"), Text: new(text), Style: &state.Style{TextColor: new("#2962ff")},
		Points: []state.Point{{Time: new(tm), Price: new(p)}},
	})
	if !ok {
		t.Fatal("the text doesn't decode")
	}
	return d
}

// A text of 5,000 characters and forty lines is drawn from its point and goes on past the pane, where the
// layer's clip cuts it: its label reaches past the plot's right and bottom edges.
func TestALongTextIsDrawnClipped(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	text := strings.Repeat(strings.Repeat("line\t😀 שלום مرحبا ", 8)+"\n", 39) + "end"
	c.SetDrawings([]drawings.Drawing{textAt(t, "x", barTime(c, 1950), 100, text)}, 1)
	c.draw.recording = true
	m.frame()
	l := c.draw.scenes[0].Labels
	if len(l) != 1 || len(l[0].Lines) != 40 {
		t.Fatalf("the labels are %d", len(l))
	}
	plot := c.last.plot
	if right, bottom := l[0].Rect[2].X*c.last.ratio, l[0].Rect[2].Y*c.last.ratio; right <= float64(plot.Max.X) || bottom <= float64(plot.Max.Y) {
		t.Errorf("the label ends at %v, %v, inside the plot %v", right, bottom, plot)
	}
	if n := len(shapesOf(c, shapeText)); n != 40 {
		t.Errorf("%d lines drawn", n)
	}
}

// A Note's first press sets the spot it is about and the second where its label sits; then it asks for its
// box, with the theme's colours written (overview, decision 24).
func TestPlacingANoteOpensItsBoxAfterTheSecondClick(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("note")
	m.pressAt(1950, 100)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Fatalf("the first press: %v", acts(evs))
	}
	m.pressAt(1970, 104)
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawSelected, ToolDone, DrawText}) {
		t.Fatalf("the events are %v", acts(evs))
	}
	e := evs[2]
	if !e.Pending || e.Drawing.Type == nil || *e.Drawing.Type != "note" || len(e.Drawing.Points) != 2 || e.Rect.Empty() {
		t.Errorf("the DrawText is %+v", e)
	}
	want := "#000000" // the test chart's theme is the light one
	if c.dark() {
		want = "#dbdbdb"
	}
	if e.Drawing.Color == nil || *e.Drawing.Color != want {
		t.Errorf("the note's colour is %v, want %s", e.Drawing.Color, want)
	}
}

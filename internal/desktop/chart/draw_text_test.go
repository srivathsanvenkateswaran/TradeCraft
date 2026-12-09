package chart

import (
	"image"
	"math"
	"testing"

	"gioui.org/io/input"

	"tradecraft/internal/desktop/drawings"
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

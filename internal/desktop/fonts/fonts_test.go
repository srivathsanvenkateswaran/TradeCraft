package fonts

import (
	"image"
	"testing"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

// The weights must be real faces: bold text is wider than regular text in Inter, and the
// shaper picks each weight without falling back to a synthesised or system face.
func TestWeightsRender(t *testing.T) {
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(Collection()))
	width := func(w font.Weight) int {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(1e6, 1e6)}, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}
		return widget.Label{MaxLines: 1}.Layout(gtx, sh, font.Font{Typeface: Typeface, Weight: w}, 11, "2026 Jul 64,000.00", op.CallOp{}).Size.X
	}
	r, s, b := width(font.Normal), width(font.SemiBold), width(font.Bold)
	if !(r < s && s < b) {
		t.Fatalf("widths regular %d, semibold %d, bold %d: want each heavier weight wider", r, s, b)
	}
}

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

// The weights must be real faces: text is wider in each heavier weight of Inter, and the shaper
// picks each one without falling back to its neighbour or to a synthesised or system face.
func TestWeightsRender(t *testing.T) {
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(Collection()))
	width := func(w font.Weight) int {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(1e6, 1e6)}, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}
		return widget.Label{MaxLines: 1}.Layout(gtx, sh, font.Font{Typeface: Typeface, Weight: w}, 11, "2026 Jul 64,000.00", op.CallOp{}).Size.X
	}
	r, m, s, b := width(font.Normal), width(font.Medium), width(font.SemiBold), width(font.Bold)
	if !(r < m && m < s && s < b) {
		t.Fatalf("widths regular %d, medium %d, semibold %d, bold %d: want each heavier weight wider", r, m, s, b)
	}
}

func TestCollectionHasFourWeights(t *testing.T) {
	got := map[font.Weight]bool{}
	for _, f := range Collection() {
		if f.Font.Typeface != Typeface {
			t.Errorf("face %v has typeface %q, want %q", f.Font.Weight, f.Font.Typeface, Typeface)
		}
		got[f.Font.Weight] = true
	}
	for _, w := range []font.Weight{font.Normal, font.Medium, font.SemiBold, font.Bold} {
		if !got[w] {
			t.Errorf("collection has no %v face", w)
		}
	}
	if len(Collection()) != 4 {
		t.Errorf("collection has %d faces, want 4", len(Collection()))
	}
}

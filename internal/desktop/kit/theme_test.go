package kit

import (
	"image"
	"math"
	"testing"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

var shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))

// testContext is a context with scale device pixels per dp and sp, and room for size of them.
func testContext(size image.Point, scale float32) layout.Context {
	return layout.Context{
		Ops: new(op.Ops), Constraints: layout.Constraints{Max: size}, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale},
	}
}

var styles = []struct {
	name string
	st   TextStyle
	size float64 // sp
}{{"Body", Body, 13}, {"Small", Small, 12}, {"Tiny", Tiny, 11}, {"Title", Title, 15}, {"Emphasis", Emphasis, 13}, {"Roomy", Roomy, 14}, {"wide", wide, 16}}

func TestLabelCutsLongText(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	const s = "BINANCE:BTCUSDT perpetual"
	for _, width := range []int{60, 20, 3, 0} {
		gtx := testContext(image.Pt(width, 100), 1)
		full := th.Measure(gtx, s, Body)
		d := th.Label(gtx, s, Body, th.Text)
		if d.Size.X > width || full.X <= width || d.Size.Y != full.Y {
			t.Errorf("in %d px the label is %v, the full text %v", width, d.Size, full)
		}
		// It is cut inside a word, not before it: the … starts where the next letter doesn't fit.
		if width == 60 && d.Size.X < 60-12 {
			t.Errorf("only %d of 60 px are used", d.Size.X)
		}
	}
}

// A label takes the width of its text and a line of 1.4 times its size, as in app.css, with the text in
// the middle of that.
func TestLabelSizes(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []float32{1, 1.5, 2} {
		for _, s := range styles {
			gtx := testContext(image.Pt(1000, 1000), scale)
			for _, txt := range []string{"Indicators", "Äg", ""} {
				d := th.Label(gtx, txt, s.st, th.Text)
				if m := th.Measure(gtx, txt, s.st); d.Size != m {
					t.Errorf("%s %q at %gx is %v, but measures %v", s.name, txt, scale, d.Size, m)
				}
				if want := int(math.Round(1.4 * s.size * float64(scale))); d.Size.Y != want {
					t.Errorf("%s %q at %gx is %d px high, want %d", s.name, txt, scale, d.Size.Y, want)
				}
				if (d.Size.X == 0) != (txt == "") {
					t.Errorf("%s %q at %gx is %d px wide", s.name, txt, scale, d.Size.X)
				}
			}
			// Inter's ascent and descent are 0.969 and 0.241 em.
			d := th.Label(gtx, "Indicators", s.st, th.Text)
			want := 1.4*s.size*float64(scale) - (1.4+0.969-0.241)/2*s.size*float64(scale)
			if math.Abs(float64(d.Baseline)-want) > 0.8 {
				t.Errorf("%s at %gx: the baseline is %d px above the bottom, want %.1f", s.name, scale, d.Baseline, want)
			}
		}
	}
}

func TestSmallTextUsesSmallWeight(t *testing.T) {
	const s = "64,000.00 Volume"
	gtx := testContext(image.Pt(1000, 100), 2)
	normal, medium := NewTheme(theme.Light, shaper), NewTheme(theme.Light, shaper)
	if normal.SmallWeight != font.Normal {
		t.Errorf("the small weight is %v by default", normal.SmallWeight)
	}
	medium.SmallWeight = font.Medium
	for _, st := range styles {
		a, b := normal.Measure(gtx, s, st.st), medium.Measure(gtx, s, st.st)
		if wider := b.X > a.X; wider != (st.size < 13) {
			t.Errorf("%s is %d px wide, and %d with a heavier small weight", st.name, a.X, b.X)
		}
	}
	if b, s2 := normal.Measure(gtx, s, Body), normal.Measure(gtx, s, Emphasis); s2.X <= b.X {
		t.Errorf("Strong is %d px wide and Body %d", s2.X, b.X)
	}
}

// A test finds a label by its whole text, at the place and with the size that Label returns.
func TestLabelIsFoundWhereItIs(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	const long = "A name that is longer than its column"
	var sizes [2]image.Point
	w := kittest.New(t, image.Pt(400, 200), 2, func(gtx layout.Context) {
		gtx.Constraints = layout.Constraints{Max: image.Pt(100, 200)}
		for i, s := range []string{"Volume", long} {
			at := op.Offset(image.Pt(30, 20+60*i)).Push(gtx.Ops)
			sizes[i] = th.Label(gtx, s, Body, th.Text).Size
			at.Pop()
		}
	})
	if got := w.Texts(); len(got) != 2 {
		t.Errorf("the texts are %v, want two", got)
	}
	for i, s := range []string{"Volume", long} {
		min := image.Pt(30, 20+60*i)
		if got, ok := w.Find(s); !ok || got != (image.Rectangle{Min: min, Max: min.Add(sizes[i])}) {
			t.Errorf("%q is at %v, %v, want a size of %v at %v", s, got, ok, sizes[i], min)
		}
	}
}

// Centred breaks text between words into lines lineHeight apart, each as wide as its words, in a box as
// wide as the longest, which is found under the whole text.
func TestCentredText(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	const s = "The data source didn't answer for this symbol"
	gtx := testContext(image.Pt(1000, 1000), 1)
	one := th.Centred(gtx, s, 16, font.Normal, 24, th.Text).Size
	if one.Y != 24 || one.X < 200 {
		t.Fatalf("with room it is %v, want one line 24 high", one)
	}
	gtx = testContext(image.Pt(one.X*2/3, 1000), 1)
	two := th.Centred(gtx, s, 16, font.Normal, 24, th.Text).Size
	if two.Y != 48 || two.X > one.X*2/3 || two.X < one.X/3 {
		t.Errorf("in %d px it is %v, want two lines 48 high", one.X*2/3, two)
	}
	if e := th.Centred(testContext(image.Pt(1000, 1000), 1), "", 16, font.Normal, 24, th.Text).Size; e.X != 0 {
		t.Errorf("no text is %v", e)
	}
	var at image.Point
	w := kittest.New(t, image.Pt(400, 200), 1, func(gtx layout.Context) {
		gtx.Constraints = layout.Constraints{Max: image.Pt(200, 200)}
		defer op.Offset(image.Pt(30, 20)).Push(gtx.Ops).Pop()
		at = th.Centred(gtx, s, 18, font.SemiBold, 24, th.Text).Size
	})
	if got, ok := w.Find(s); !ok || got != image.Rect(30, 20, 30+at.X, 20+at.Y) {
		t.Errorf("the text is found at %v, %v, want %v at (30,20)", got, ok, at)
	}
}

// Figures gives every digit the same room, so numbers with as many digits are as wide as each other,
// whatever the digits are, and it draws what MeasureFigures measures.
func TestFiguresHaveOneWidth(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []float32{1, 2} {
		gtx := testContext(image.Pt(400, 100), scale)
		want := th.MeasureFigures(gtx, "00,000.00", Roomy)
		for _, s := range []string{"11,111.11", "99,999.99", "47,884.32", "10,741.07"} {
			if got := th.MeasureFigures(gtx, s, Roomy); got != want {
				t.Errorf("at %v×: %s is %d wide, 00,000.00 is %d", scale, s, got, want)
			}
			if d := th.Figures(gtx, s, Roomy, th.Text, 3, th.Up); d.Size.X != want {
				t.Errorf("at %v×: %s is drawn %d wide, measured %d", scale, s, d.Size.X, want)
			}
		}
		// Inter's own digits aren't of one width, which is what this is for.
		if a, b := th.Measure(gtx, "11,111.11", Roomy).X, th.Measure(gtx, "00,000.00", Roomy).X; a == b {
			t.Errorf("at %v×: the font's digits are of one width (%d): Figures has nothing to do", scale, a)
		}
		// One digit more is one box more, and what isn't a digit keeps its own width.
		box := th.MeasureFigures(gtx, "00", Roomy) - th.MeasureFigures(gtx, "0", Roomy)
		if got := th.MeasureFigures(gtx, "100,000.00", Roomy) - want; got != box && got != box+1 && got != box-1 {
			t.Errorf("at %v×: a digit more makes the number %d wider, a digit's box is %d", scale, got, box)
		}
		if minus, dash := th.MeasureFigures(gtx, "−1", Roomy), th.MeasureFigures(gtx, "—", Roomy); minus <= box || dash <= 0 {
			t.Errorf("at %v×: −1 is %d wide and — %d", scale, minus, dash)
		}
	}
}

func TestFiguresAreFoundByTheirText(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	w := kittest.New(t, image.Pt(300, 40), 1, func(gtx layout.Context) {
		th.Figures(gtx, "−1.02%", Roomy, th.Down, -1, th.Down)
	})
	r, ok := w.Find("−1.02%")
	gtx := testContext(image.Pt(300, 40), 1)
	if !ok || r.Dx() != th.MeasureFigures(gtx, "−1.02%", Roomy) || r.Dy() != th.Measure(gtx, "", Roomy).Y {
		t.Errorf("−1.02%% is at %v (%v)", r, ok)
	}
}

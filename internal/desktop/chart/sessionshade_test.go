package chart

import (
	"image"
	"image/color"
	"testing"
)

// The bars outside the regular session have a quiet tint behind them from the top of the plot to its bottom,
// one stretch for bars side by side, and the bars inside it have none.
func TestOutOfSessionBarsAreShaded(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	f := &c.last
	a, b := visibleBar(c, 0.3), visibleBar(c, 0.6)
	out := make([]SessionPart, len(c.data.Bars))
	out[a], out[a+1], out[a+2] = PostMarket, PostMarket, PreMarket
	out[b] = PreMarket
	builds := c.BodyBuilds()
	c.SetSessionShade(out)
	m.frame()
	if c.BodyBuilds() == builds {
		t.Fatal("the shade didn't draw the body again")
	}
	half := f.view.Spacing / 2
	// The post-market's two bars are one stretch, the pre-market's bar after them another, of its own colour.
	want := []image.Rectangle{
		image.Rect(f.px(f.view.X(float64(a))-half), 0, f.px(f.view.X(float64(a+1))+half), f.plot.Dy()),
		image.Rect(f.px(f.view.X(float64(a+2))-half), 0, f.px(f.view.X(float64(a+2))+half), f.plot.Dy()),
		image.Rect(f.px(f.view.X(float64(b))-half), 0, f.px(f.view.X(float64(b))+half), f.plot.Dy()),
	}
	got := c.shade.drawn
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("shaded %v, want %v: bars %d and %d as one stretch, bar %d and bar %d, the plot's whole height", got, want, a, a+1, a+2, b)
	}
	if kinds := c.shade.kinds; len(kinds) != 3 || kinds[0] != PostMarket || kinds[1] != PreMarket || kinds[2] != PreMarket {
		t.Errorf("the stretches are %v, want the post-market's, then two of the pre-market's", kinds)
	}
	if got[1].Max.X > f.px(f.view.X(float64(a+3))-half) {
		t.Errorf("the shade reaches bar %d, which is in the session", a+3)
	}
	// tradingview.com's colours (measurements 48): the pre-market #ff9800 and the post-market #2962ff, each
	// at 8%, which over white are #fff7eb and #eef3ff and over black #140c00 and #030814.
	for _, th := range []Theme{Dark, Light} {
		if th.SessionPre != (color.NRGBA{0xff, 0x98, 0x00, 0x14}) || th.SessionPost != (color.NRGBA{0x29, 0x62, 0xff, 0x14}) {
			t.Errorf("the %s theme's shades are %v and %v, want #ff9800 and #2962ff at 8%%", th.Tokens.Name, th.SessionPre, th.SessionPost)
		}
	}

	// The same marks again cost nothing.
	builds = c.BodyBuilds()
	c.SetSessionShade(append([]SessionPart(nil), out...))
	m.frame()
	if c.BodyBuilds() != builds {
		t.Error("the same shade drew the body again")
	}
	// A chart type whose bars aren't the symbol's own, one each, has no sessions to shade.
	c.SetType(Renko)
	m.frame()
	if len(c.shade.drawn) != 0 {
		t.Errorf("Renko shaded %v", c.shade.drawn)
	}
	c.SetType(Candles)
	// None: nothing is shaded.
	c.SetSessionShade(nil)
	m.frame()
	if len(c.shade.drawn) != 0 {
		t.Errorf("without marks %v is shaded", c.shade.drawn)
	}
}

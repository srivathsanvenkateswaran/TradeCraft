package chart

import (
	"image"
	"testing"
)

// The bars outside the regular session have a quiet tint behind them from the top of the plot to its bottom,
// one stretch for bars side by side, and the bars inside it have none.
func TestOutOfSessionBarsAreShaded(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	f := &c.last
	a, b := visibleBar(c, 0.3), visibleBar(c, 0.6)
	out := make([]bool, len(c.data.Bars))
	out[a], out[a+1], out[a+2] = true, true, true
	out[b] = true
	builds := c.BodyBuilds()
	c.SetSessionShade(out)
	m.frame()
	if c.BodyBuilds() == builds {
		t.Fatal("the shade didn't draw the body again")
	}
	half := f.view.Spacing / 2
	want := []image.Rectangle{
		image.Rect(f.px(f.view.X(float64(a))-half), 0, f.px(f.view.X(float64(a+2))+half), f.plot.Dy()),
		image.Rect(f.px(f.view.X(float64(b))-half), 0, f.px(f.view.X(float64(b))+half), f.plot.Dy()),
	}
	got := c.shade.drawn
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("shaded %v, want %v: bars %d to %d as one stretch and bar %d, the plot's whole height", got, want, a, a+2, b)
	}
	if got[0].Max.X > f.px(f.view.X(float64(a+3))-half) {
		t.Errorf("the shade reaches bar %d, which is in the session", a+3)
	}
	for _, th := range []Theme{Dark, Light} {
		if th.SessionShade == th.Bg || th.SessionShade.A == 0 {
			t.Errorf("the %s theme's shade %v can't be told from its background", th.Tokens.Name, th.SessionShade)
		}
		if th.SessionShade != th.Tokens.Hover {
			t.Errorf("the %s theme's shade is %v, want the tokens' Hover %v", th.Tokens.Name, th.SessionShade, th.Tokens.Hover)
		}
	}

	// The same marks again cost nothing.
	builds = c.BodyBuilds()
	c.SetSessionShade(append([]bool(nil), out...))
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

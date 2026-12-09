package drawings

import (
	"math"
	"testing"

	"tradecraft/internal/series"
)

// magnetSpace is 20 hour bars 10 dp apart, the last at x 500, and a price scale of one price a dp with 300
// at the top. Each bar opens at 100, goes up to 150 and down to 80 and closes at 120: on screen at y 200, 150,
// 220 and 180.
func magnetSpace() Linear {
	bars := make([]series.Candle, 20)
	for i := range bars {
		bars[i] = series.Candle{Time: int64(i) * 3600, Open: 100, High: 150, Low: 80, Close: 120, Volume: 1}
	}
	return Linear{Bars: bars, StepS: 3600, Spacing: 10, Right: 500, Top: 300, PerDp: 1, W: 800, H: 600, Min: 0.01}
}

// barX is bar i's middle.
func barX(sp Linear, i float64) float64 { return sp.Right - sp.Spacing*(float64(len(sp.Bars)-1)-i) }

func snap(t *testing.T, sp Space, at Pt, m Magnet, mods Mods) Point {
	t.Helper()
	p, ok := Snap(sp, at, m, mods)
	if !ok {
		t.Fatalf("Snap at %v isn't ok", at)
	}
	return p
}

func TestSnapTakesTheBarsTime(t *testing.T) {
	sp := magnetSpace()
	mid := (barX(sp, 10) + barX(sp, 11)) / 2
	if p := snap(t, sp, Pt{mid - 2, 300}, Magnet{}, Mods{}); p.Time != 10*3600 || p.Price != 0 {
		t.Errorf("2 dp left of the middle between bars 10 and 11: %v", p)
	}
	if p := snap(t, sp, Pt{mid + 2, 300}, Magnet{}, Mods{}); p.Time != 11*3600 {
		t.Errorf("2 dp right of it: %v", p)
	}
	// 2.4 bars right of the last bar: two steps past it.
	if p := snap(t, sp, Pt{barX(sp, 19) + 24, 250}, Magnet{}, Mods{}); p.Time != 21*3600 || p.Price != 50 {
		t.Errorf("right of the last bar: %v", p)
	}
}

func TestWeakMagnet(t *testing.T) {
	sp := magnetSpace()
	weak := Magnet{On: true, Mode: MagnetWeak}
	x := barX(sp, 5)
	if p := snap(t, sp, Pt{x, 150 - 49}, weak, Mods{}); p.Price != 150 {
		t.Errorf("49 dp above the high: %v", p.Price)
	}
	if p := snap(t, sp, Pt{x, 150 - 50}, weak, Mods{}); p.Price != 200 {
		t.Errorf("50 dp above the high: %v, want the pointer's 200", p.Price)
	}
	// Below the low (y 220) alike.
	if p := snap(t, sp, Pt{x, 220 + 49}, weak, Mods{}); p.Price != 80 {
		t.Errorf("49 dp below the low: %v", p.Price)
	}
	if p := snap(t, sp, Pt{x, 220 + 50}, weak, Mods{}); p.Price != 30 {
		t.Errorf("50 dp below the low: %v, want the pointer's 30", p.Price)
	}
	// Between the open (y 200) and the low (y 220): the nearer of the two.
	if p := snap(t, sp, Pt{x, 209}, weak, Mods{}); p.Price != 100 {
		t.Errorf("between the open and the low: %v", p.Price)
	}
	if p := snap(t, sp, Pt{x, 213}, weak, Mods{}); p.Price != 80 {
		t.Errorf("nearer the low: %v", p.Price)
	}
}

func TestStrongMagnet(t *testing.T) {
	sp := magnetSpace()
	strong := Magnet{On: true, Mode: MagnetStrong}
	if p := snap(t, sp, Pt{barX(sp, 5), 150 - 300}, strong, Mods{}); p.Price != 150 {
		t.Errorf("300 dp above the high: %v", p.Price)
	}
	if p := snap(t, sp, Pt{barX(sp, 5), 590}, strong, Mods{}); p.Price != 80 {
		t.Errorf("far below the low: %v", p.Price)
	}
	// On with no mode stored is strong.
	if p := snap(t, sp, Pt{barX(sp, 5), 150 - 300}, Magnet{On: true}, Mods{}); p.Price != 150 {
		t.Errorf("on without a mode: %v", p.Price)
	}
}

func TestFlip(t *testing.T) {
	sp := magnetSpace()
	x := barX(sp, 5)
	for _, mode := range []MagnetMode{MagnetWeak, MagnetStrong} {
		if p := snap(t, sp, Pt{x, 140}, Magnet{On: true, Mode: mode}, Mods{Flip: true}); p.Price != 160 {
			t.Errorf("on (%d) and flipped, 10 dp from the high: %v", mode, p.Price)
		}
	}
	if p := snap(t, sp, Pt{x, 50}, Magnet{Mode: MagnetStrong}, Mods{Flip: true}); p.Price != 150 {
		t.Errorf("off with strong stored and flipped, 100 dp from the high: %v", p.Price)
	}
	if p := snap(t, sp, Pt{x, 50}, Magnet{}, Mods{Flip: true}); p.Price != 150 {
		t.Errorf("off with nothing stored and flipped: %v", p.Price)
	}
	if p := snap(t, sp, Pt{x, 50}, Magnet{Mode: MagnetWeak}, Mods{Flip: true}); p.Price != 250 {
		t.Errorf("off with weak stored and flipped, 100 dp away: %v", p.Price)
	}
	if p := snap(t, sp, Pt{x, 140}, Magnet{Mode: MagnetStrong}, Mods{}); p.Price != 160 {
		t.Errorf("off: %v", p.Price)
	}
}

func TestNoMagnetPastTheLastBar(t *testing.T) {
	sp := magnetSpace()
	if p := snap(t, sp, Pt{barX(sp, 21), 152}, Magnet{On: true, Mode: MagnetStrong}, Mods{}); p.Price != 148 || p.Time != 21*3600 {
		t.Errorf("two bars past the last: %v", p)
	}
}

func TestSnapWithoutBars(t *testing.T) {
	sp := magnetSpace()
	sp.Bars = nil
	if p, ok := Snap(sp, Pt{100, 100}, Magnet{On: true}, Mods{}); ok {
		t.Errorf("Snap without bars: %v", p)
	}
}

func TestSnapOnALogScale(t *testing.T) {
	sp := magnetSpace()
	sp.Log, sp.Top, sp.PerDp = true, 1000, 0.01
	x := barX(sp, 5)
	if p := snap(t, sp, Pt{x, sp.Y(150) - 10}, Magnet{On: true, Mode: MagnetWeak}, Mods{}); p.Price != 150 {
		t.Errorf("10 dp above the high on a log scale: %v", p.Price)
	}
	// Below the pane's bottom a log scale still has a price, above zero.
	if p := snap(t, sp, Pt{x, 5000}, Magnet{}, Mods{}); !(p.Price > 0) || !finite(p.Price) {
		t.Errorf("far down a log scale: %v", p.Price)
	}
}

// at is the point at angle deg from anchor, r dp away, on screen (y down, so a positive angle is up).
func at(anchor Pt, deg, r float64) Pt {
	rad := deg * math.Pi / 180
	return Pt{anchor.X + r*math.Cos(rad), anchor.Y - r*math.Sin(rad)}
}

func TestConstrainAngles(t *testing.T) {
	a := Pt{400, 300}
	for _, c := range []struct {
		deg  float64
		want int
	}{{21.8, 0}, {-19.3, 0}, {27.7, 45}, {35, 45}, {43.5, 45}, {55.3, 45}, {60, 45}, {80, 90}, {0, 0}, {90, 90}} {
		// The angle and its mirror images in the other three quadrants.
		for _, deg := range []float64{c.deg, 180 - c.deg, 180 + c.deg, -c.deg} {
			if _, got := Constrain(a, at(a, deg, 100)); got != c.want {
				t.Errorf("%v° (as %v°): %d, want %d", c.deg, deg, got, c.want)
			}
		}
	}
}

func TestConstrainKeeps(t *testing.T) {
	a := Pt{400, 300}
	if p, ang := Constrain(a, Pt{470, 310}); ang != 0 || p != (Pt{470, 300}) {
		t.Errorf("at 0°: %v %d", p, ang)
	}
	if p, ang := Constrain(a, Pt{395, 200}); ang != 90 || p != (Pt{400, 200}) {
		t.Errorf("at 90°: %v %d", p, ang)
	}
	// Offsets 30 and 50: both 40, each with its sign.
	for _, c := range [][2]Pt{
		{{430, 250}, {440, 260}},
		{{370, 250}, {360, 260}},
		{{350, 330}, {360, 340}},
		{{430, 350}, {440, 340}},
	} {
		if p, ang := Constrain(a, c[0]); ang != 45 || p != c[1] {
			t.Errorf("at 45° to %v: %v %d, want %v", c[0], p, ang, c[1])
		}
	}
	if p, ang := Constrain(a, a); p != a || ang != 0 {
		t.Errorf("on the anchor: %v %d", p, ang)
	}
}

// Shift with the magnet on (P): at 45° the price is the line's, and the strong magnet doesn't move it; at 90°
// the point keeps the anchor's time and the weak magnet moves its price on that bar.
func TestShiftWithTheMagnet(t *testing.T) {
	sp := magnetSpace()
	anchor := Point{5 * 3600, 100} // y 200
	// Offsets 30 right and 50 up: both 40, four bars right and 140 at y 160, 10 dp below the high.
	d := trendAt(t, anchor, Point{8 * 3600, 120})
	DragHandle(&d, sp, 1, Pt{barX(sp, 5) + 30, 150}, Magnet{On: true, Mode: MagnetStrong}, Mods{Shift: true})
	if d.Points[1] != (Point{9 * 3600, 140}) {
		t.Errorf("at 45° with the strong magnet: %v", d.Points[1])
	}
	// Upright: 40 dp above the high snaps to it, 55 doesn't.
	weak := Magnet{On: true, Mode: MagnetWeak}
	d = trendAt(t, anchor, Point{8 * 3600, 120})
	DragHandle(&d, sp, 1, Pt{barX(sp, 5) + 3, 110}, weak, Mods{Shift: true})
	if d.Points[1] != (Point{5 * 3600, 150}) {
		t.Errorf("at 90°, 40 dp above the high with the weak magnet: %v", d.Points[1])
	}
	DragHandle(&d, sp, 1, Pt{barX(sp, 5) + 3, 95}, weak, Mods{Shift: true})
	if d.Points[1] != (Point{5 * 3600, 205}) {
		t.Errorf("at 90°, 55 dp above the high with the weak magnet: %v", d.Points[1])
	}
	// Flat: the anchor's price, whatever the magnet.
	DragHandle(&d, sp, 1, Pt{barX(sp, 12), 195}, Magnet{On: true, Mode: MagnetStrong}, Mods{Shift: true})
	if d.Points[1] != (Point{12 * 3600, 100}) {
		t.Errorf("at 0° with the strong magnet: %v", d.Points[1])
	}
}

// On a chart that draws only the closes, a Line chart, the magnet snaps to the close (measurements 25.1): a
// click 3 px above a bar's high saved its close.
func TestMagnetOnALineChart(t *testing.T) {
	sp := magnetSpace()
	sp.Closes = true
	x := barX(sp, 5)
	for _, m := range []Magnet{{On: true, Mode: MagnetWeak}, {On: true, Mode: MagnetStrong}} {
		if p := snap(t, sp, Pt{x, 150 - 3}, m, Mods{}); p.Price != 120 {
			t.Errorf("3 dp above the high, magnet %d: %v, want the close", m.Mode, p.Price)
		}
	}
	// The weak magnet's reach is from the close: 50 dp below it is too far, though the low is 10 dp away.
	if p := snap(t, sp, Pt{x, 180 + 50}, Magnet{On: true, Mode: MagnetWeak}, Mods{}); p.Price != 70 {
		t.Errorf("50 dp below the close: %v, want the pointer's 70", p.Price)
	}
}

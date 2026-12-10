package drawings

import "math"

// MagnetMode is the magnet's mode, which the toolbar keeps while the magnet is off (measurements 24.9).
type MagnetMode uint8

const (
	MagnetOff MagnetMode = iota // nothing stored, which reads as strong
	MagnetWeak
	MagnetStrong
)

// Magnet is the toolbar's magnet.
type Magnet struct {
	On   bool
	Mode MagnetMode // the stored mode, used when On or when Flip turns it on; MagnetOff reads as strong
}

// weakReach is how near the weak magnet pulls, in dp on screen: 49 snapped and 50 didn't (25.1).
const weakReach = 50

// Snap is the saved point for the pointer at `at`. Its time is the nearest bar's, or a whole step past the
// ends (25.1, "A point's place"). Its price is the pointer's unless the magnet moves it to the nearest of
// that bar's open, high, low and close, or to its close on a chart that draws only the closes (25.1, the
// magnet on a Line chart): the weak magnet when the pointer is less than 50 dp from it, the strong one
// always. Right of the last bar there is no bar and nothing snaps. Flip turns the magnet the
// other way for this point. It is false without bars.
func Snap(sp Space, at Pt, m Magnet, mods Mods) (Point, bool) {
	p, i, ok := place(sp, at)
	if !ok {
		return Point{}, false
	}
	p.Price = magnet(sp, i, p.Price, at.Y, m, mods)
	return p, finite(p.Price)
}

// place is the point at `at` without the magnet, and the index of its bar.
func place(sp Space, at Pt) (Point, int, bool) {
	axis := sp.Axis()
	t := axis.Snap(sp.Time(at.X))
	i, ok := axis.Index(t)
	if !ok || !finite(t) {
		return Point{}, 0, false
	}
	return Point{t, sp.Price(at.Y)}, int(math.Round(i)), true
}

// magnet is price, at y on screen, moved by the magnet to bar i's nearest price that the chart draws, or as
// it is.
func magnet(sp Space, i int, price, y float64, m Magnet, mods Mods) float64 {
	if m.On == mods.Flip { // off, or on and flipped
		return price
	}
	bar, ok := sp.Bar(i)
	if !ok {
		return price
	}
	prices := []float64{bar.Open, bar.High, bar.Low, bar.Close}
	if sp.CloseOnly() {
		prices = prices[3:]
	}
	best, bestD := price, math.Inf(1)
	for _, v := range prices {
		if d := math.Abs(sp.Y(v) - y); d < bestD {
			best, bestD = v, d
		}
	}
	if m.Mode == MagnetWeak && !(bestD < weakReach) {
		return price
	}
	return best
}

// Constrain is where the second point goes with Shift, on screen, and the angle it chose (25.1). The angle
// of `to` from anchor, folded into 0° to 90°, goes to the nearest of 0°, 45° and 90°. At 0° the result has
// to's x and anchor's y; at 90° anchor's x and to's y; at 45° both offsets are the mean of the pointer's two,
// each with its sign. The caller puts its x on a bar's middle as for any point.
func Constrain(anchor, to Pt) (Pt, int) {
	dx, dy := to.X-anchor.X, to.Y-anchor.Y
	deg := math.Atan2(math.Abs(dy), math.Abs(dx)) * 180 / math.Pi
	switch {
	case dx == 0 && dy == 0, deg < 22.5:
		return Pt{to.X, anchor.Y}, 0
	case deg < 67.5:
		m := (math.Abs(dx) + math.Abs(dy)) / 2
		return Pt{anchor.X + math.Copysign(m, dx), anchor.Y + math.Copysign(m, dy)}, 45
	}
	return Pt{anchor.X, to.Y}, 90
}

// shifted is the point for the pointer at `at` with Shift held, anchored at the point anchor: the constraint
// wins over the magnet where it fixes the price. Flat, the point has the anchor's price exactly; upright, its
// time exactly, and the magnet may move its price on that bar. At 45° the price is the line's at the mean
// offset and the x then goes to its bar's middle, as 25.1 measured, so the line is at 45° only when that
// offset is a whole number of bars. (P): TradingView's Shift with the magnet on wasn't measured.
func shifted(sp Space, anchor Point, at Pt, m Magnet, mods Mods) (Point, bool) {
	a := Pt{sp.X(anchor.Time), sp.Y(anchor.Price)}
	if !finitePt(a) {
		return Snap(sp, at, m, mods)
	}
	c, angle := Constrain(a, at)
	switch angle {
	case 0:
		p, _, ok := place(sp, c)
		p.Price = anchor.Price
		return p, ok
	case 90:
		axis := sp.Axis()
		i, ok := axis.Index(anchor.Time)
		if !ok {
			return Point{}, false
		}
		p := Point{anchor.Time, magnet(sp, int(math.Round(i)), sp.Price(c.Y), c.Y, m, mods)}
		return p, finite(p.Price)
	}
	p, _, ok := place(sp, c)
	return p, ok && finite(p.Price)
}

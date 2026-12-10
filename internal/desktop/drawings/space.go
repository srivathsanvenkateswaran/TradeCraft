package drawings

import (
	"math"
	"strconv"
	"strings"

	"tradecraft/internal/series"
)

// Space is the price pane as a drawing sees it. The chart gives one (PR 2), made of its time and price
// scales; Linear stands in for it in tests.
type Space interface {
	X(t float64) float64     // dp from the pane's left edge; NaN without bars
	Time(x float64) float64  // X's inverse; NaN without bars
	Y(price float64) float64 // dp from the pane's top, in whatever mode the scale is
	Price(y float64) float64
	Size() Pt
	BarSpacing() float64 // dp from one bar's middle to the next
	Axis() Axis
	Bar(i int) (series.Candle, bool) // the bar at a whole index
	CloseOnly() bool                 // the chart draws one price a bar, its close: Line and the types like it
	Visible() (first, last int)      // the bars wholly in view, for a position's default size; last < first without any
	MinMove() float64                // the price step: 10^-decimals
	LogScale() bool                  // the price scale is logarithmic
	PriceText(v float64) string      // a price as the price axis writes it: "65,789.43"
	VolumeText(v float64) string     // a volume as the legend writes it: "532.38 K"
}

// Linear is a Space for tests: Spacing dp a bar with the last bar's middle at Right, and a linear price
// scale with Top at y 0 and PerDp prices a dp downwards. With Log the scale is logarithmic: PerDp is then in
// decades (powers of ten) a dp, and a price at or below zero has no place (Y is NaN or infinite). Inverted
// turns the scale upside down, Top at the pane's bottom. Future is the times of the bars to come, as the
// chart has them (Axis.Future). StepS is the timeframe's seconds: the Axis's Step with fewer than two bars,
// and its Frame.
type Linear struct {
	Bars           []series.Candle
	Future         []int64
	StepS          float64
	Spacing, Right float64
	Top, PerDp     float64 // the price at y 0, and prices per dp downwards; PerDp isn't 0
	W, H           float64
	Min            float64 // MinMove; PriceText writes as many decimals as it has
	Log, Inverted  bool
	Closes         bool // CloseOnly
}

// Axis is the bars' times with the browser's step, the last two bars' distance or StepS, and StepS a bar
// past the bars to come.
func (l Linear) Axis() Axis {
	times := make([]int64, len(l.Bars))
	for i, b := range l.Bars {
		times[i] = b.Time
	}
	step := l.StepS
	if n := len(times); n > 1 {
		step = float64(times[n-1] - times[n-2])
	}
	return Axis{Times: times, Future: l.Future, Step: step, Frame: l.StepS}
}

func (l Linear) last() float64 { return float64(len(l.Bars) - 1) }

func (l Linear) X(t float64) float64 {
	i, ok := l.Axis().Index(t)
	if !ok {
		return math.NaN()
	}
	return l.Right + (i-l.last())*l.Spacing
}

func (l Linear) Time(x float64) float64 {
	t, ok := l.Axis().Time(l.last() + (x-l.Right)/l.Spacing)
	if !ok {
		return math.NaN()
	}
	return t
}

func (l Linear) Y(price float64) float64 {
	y := (l.Top - price) / l.PerDp
	if l.Log {
		y = (math.Log10(l.Top) - math.Log10(price)) / l.PerDp
	}
	if l.Inverted {
		y = l.H - y
	}
	return y
}

func (l Linear) Price(y float64) float64 {
	if l.Inverted {
		y = l.H - y
	}
	if l.Log {
		return math.Pow(10, math.Log10(l.Top)-y*l.PerDp)
	}
	return l.Top - y*l.PerDp
}
func (l Linear) Size() Pt            { return Pt{l.W, l.H} }
func (l Linear) BarSpacing() float64 { return l.Spacing }
func (l Linear) MinMove() float64    { return l.Min }
func (l Linear) CloseOnly() bool     { return l.Closes }
func (l Linear) LogScale() bool      { return l.Log }

func (l Linear) Bar(i int) (series.Candle, bool) {
	if i < 0 || i >= len(l.Bars) {
		return series.Candle{}, false
	}
	return l.Bars[i], true
}

// Visible is the bars whose whole width, Spacing about their middle, is inside 0 to W.
func (l Linear) Visible() (first, last int) {
	if len(l.Bars) == 0 || !(l.Spacing > 0) {
		return 0, -1
	}
	const eps = 1e-9
	half := l.Spacing / 2
	first = int(math.Ceil(l.last() - (l.Right-half)/l.Spacing - eps))
	last = int(math.Floor(l.last() + (l.W-half-l.Right)/l.Spacing + eps))
	return max(first, 0), min(last, len(l.Bars)-1)
}

// PriceText is v with Min's decimals, thousands separators and the minus sign U+2212, as the chart's price
// axis writes a symbol's prices (chart/scale FormatFixed).
func (l Linear) PriceText(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	d := 0
	if l.Min > 0 && l.Min < 1 {
		d = int(math.Round(-math.Log10(l.Min)))
	}
	return withMinus(groupThousands(strconv.FormatFloat(v, 'f', d, 64)))
}

// VolumeText is v as the chart's legend writes a volume (chart/scale FormatVolume): a whole number under
// 1,000, then up to 2 decimals and K, M, B or T after a space.
func (l Linear) VolumeText(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	divs := []float64{1, 1e3, 1e6, 1e9, 1e12}
	suffix := []string{"", " K", " M", " B", " T"}
	a := math.Abs(v)
	i := 0
	for i < len(divs)-1 && a >= divs[i+1] {
		i++
	}
	// What rounds to 1,000 of a unit is written in the next.
	if i == 0 && math.Round(a) >= 1000 || i > 0 && i < len(divs)-1 && math.Round(a/divs[i]*100)/100 >= 1000 {
		i++
	}
	if i == 0 {
		s := strconv.FormatFloat(v, 'f', 0, 64)
		if s == "-0" {
			return "0"
		}
		return withMinus(s)
	}
	s := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v/divs[i], 'f', 2, 64), "0"), ".")
	return withMinus(s + suffix[i])
}

func groupThousands(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		whole, frac = s[:dot], s[dot:]
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	b.WriteString(frac)
	return b.String()
}

func withMinus(s string) string {
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		return "−" + rest
	}
	return s
}

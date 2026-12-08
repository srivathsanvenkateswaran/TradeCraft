package scale

import (
	"math"
	"strings"
	"testing"
)

func TestConvRoundTrips(t *testing.T) {
	convs := []Conv{
		{},
		{Mode: Log},
		{Mode: Log, Log: DefaultLogFormula},
		{Mode: Log, Log: LogFormulaFor(0.5, 0.5003)},
		{Mode: Percent, Base: 97.25},
		{Mode: Percent, Base: -3},
		{Mode: Indexed, Base: 97.25},
		{Mode: Indexed, Base: -3},
	}
	for _, c := range convs {
		prev := math.Inf(-1)
		for _, p := range []float64{-1e7, -97123.45, -5, -0.0001, 0, 0.0001, 0.00123456, 0.9134, 1, 42, 97123.45, 1e7} {
			v := c.To(p)
			if got := c.From(v); math.Abs(got-p) > 1e-9*math.Max(math.Abs(p), 1e-4) {
				t.Errorf("%+v: From(To(%v)) = %v", c, p, got)
			}
			if !(v > prev) {
				t.Errorf("%+v: To(%v) = %v is not above the next lower price's %v", c, p, v, prev)
			}
			prev = v
		}
	}
	// The base itself reads 0% and 100, also when it is negative, and converts back.
	for _, b := range []float64{97.25, -3} {
		if ToPercent(b, b) != 0 || ToIndexed(b, b) != 100 || FromPercent(0, b) != b || FromIndexed(100, b) != b {
			t.Errorf("base %v: %v%%, indexed %v, back to %v and %v", b, ToPercent(b, b), ToIndexed(b, b), FromPercent(0, b), FromIndexed(100, b))
		}
	}
	if !near(ToPercent(110, 100), 10) || !near(ToIndexed(110, 100), 110) || !near(ToPercent(-9, -10), 10) {
		t.Errorf("10%% up reads %v, %v, %v", ToPercent(110, 100), ToIndexed(110, 100), ToPercent(-9, -10))
	}
}

func TestLogFormula(t *testing.T) {
	cases := []struct {
		lo, hi float64
		want   LogFormula
	}{
		{100, 200, DefaultLogFormula},
		{1, 2, DefaultLogFormula},
		{5, 5, DefaultLogFormula},
		{0.5, 0.5003, LogFormula{8, 1e-8}},
		{0, 0.1, LogFormula{5, 1e-5}}, // whole powers of ten don't round up a digit
		{0, 0.001, LogFormula{7, 1e-7}},
	}
	for _, c := range cases {
		if got := LogFormulaFor(c.lo, c.hi); got != c.want {
			t.Errorf("LogFormulaFor(%v, %v) = %v, want %v", c.lo, c.hi, got, c.want)
		}
	}
}

func TestLogConvHandlesZeroAndNegative(t *testing.T) {
	c := Conv{Mode: Log, Log: DefaultLogFormula}
	if c.To(0) != 0 || c.From(0) != 0 || c.To(-5) != -c.To(5) {
		t.Fatalf("To(0) = %v, From(0) = %v, To(±5) = %v, %v", c.To(0), c.From(0), c.To(-5), c.To(5))
	}
	s := NewPriceScaleIn(600, -3, 0, 0.01, Conv{Mode: Log}, false)
	ticks := s.Ticks(FontSize, 0.01)
	if len(ticks) == 0 {
		t.Fatal("no ticks over -3..0")
	}
	for _, tk := range ticks {
		for _, v := range []float64{tk.Price, tk.Logical, tk.Y} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("tick %+v", tk)
			}
		}
	}
}

func TestLogTicks(t *testing.T) {
	// Five decades: labels at least a mark height apart, each on its price's y, with smaller
	// steps further down.
	s := NewPriceScaleIn(600, 1, 100000, 0.01, Conv{Mode: Log}, false)
	ticks := s.Ticks(FontSize, 0.01)
	if len(ticks) < 8 {
		t.Fatalf("ticks %v", ticks)
	}
	for i, tk := range ticks {
		if !near(s.Y(tk.Price), tk.Y) || tk.Logical != s.Conv.To(tk.Price) || tk.Label != FormatPrice(tk.Price) {
			t.Errorf("tick %+v: Y(price) %v", tk, s.Y(tk.Price))
		}
		if i > 0 && tk.Y-ticks[i-1].Y < math.Ceil(FontSize*tickMarkDensity) {
			t.Errorf("ticks %v and %v are %v apart", ticks[i-1].Price, tk.Price, tk.Y-ticks[i-1].Y)
		}
	}
	if n := len(ticks); ticks[0].Price-ticks[1].Price <= 100*(ticks[n-2].Price-ticks[n-1].Price) {
		t.Errorf("steps don't shrink going down: %v", ticks)
	}
}

func TestPercentBaseZeroFallsBack(t *testing.T) {
	for _, m := range []Mode{Percent, Indexed} {
		for _, b := range []float64{0, math.NaN(), math.Inf(1), math.Inf(-1)} {
			c := Conv{Mode: m, Base: b}
			if c.To(42) != 42 || c.From(42) != 42 || c.Label(42) != "42.00" {
				t.Errorf("%+v: To %v, From %v, label %q", c, c.To(42), c.From(42), c.Label(42))
			}
			got := NewPriceScaleIn(600, 0.913, 0.914, 1e-6, c, false).Ticks(FontSize, 1e-6)
			want := NewPriceScale(600, 0.913, 0.914, 1e-6).Ticks(FontSize, 1e-6)
			if len(got) == 0 || len(got) != len(want) {
				t.Fatalf("%+v: ticks %v, want %v", c, got, want)
			}
			for i := range got {
				if got[i] != want[i] || got[i].Label != FormatPrice(got[i].Price) {
					t.Errorf("%+v: tick %+v, want %+v", c, got[i], want[i])
				}
			}
		}
	}
}

func TestPercentLabels(t *testing.T) {
	s := NewPriceScaleIn(600, 90, 120, 0.01, Conv{Mode: Percent, Base: 100}, false)
	zero := 0
	for _, tk := range s.Ticks(FontSize, 0.01) {
		if !strings.HasSuffix(tk.Label, "%") {
			t.Errorf("label %q", tk.Label)
		}
		if tk.Label == "0.00%" {
			zero++
			if !near(tk.Y, s.Y(100)) || !near(tk.Price, 100) {
				t.Errorf("0%% is %+v, the base's y is %v", tk, s.Y(100))
			}
		}
	}
	if zero != 1 {
		t.Errorf("%d ticks at 0.00%%: %v", zero, s.Ticks(FontSize, 0.01))
	}
}

// Steps that would put marks just under the mark height apart lose every second mark. The
// "thinned" golden case has Lightweight Charts' own labels for this in Normal.
func TestTicksKeepTheirDistance(t *testing.T) {
	for _, c := range []Conv{{}, {Mode: Percent, Base: 100}, {Mode: Indexed, Base: 100}} {
		for _, inverted := range []bool{false, true} {
			ticks := NewPriceScaleIn(600, 100, 114.9768, 0.01, c, inverted).Ticks(FontSize, 0.01)
			if len(ticks) < 5 {
				t.Fatalf("%+v: ticks %v", c, ticks)
			}
			for i := 1; i < len(ticks); i++ {
				if d := math.Abs(ticks[i].Y - ticks[i-1].Y); d < 28 {
					t.Errorf("%+v: %s and %s are %v apart", c, ticks[i-1].Label, ticks[i].Label, d)
				}
			}
		}
	}
}

func TestInvertedFlipsY(t *testing.T) {
	for _, c := range []Conv{{}, {Mode: Log}, {Mode: Percent, Base: 120}, {Mode: Indexed, Base: 120}} {
		s := NewPriceScaleIn(1000, 100, 170, 0.01, c, true)
		if !(s.Y(170) > s.Y(100)) {
			t.Errorf("%+v: hi at %v, lo at %v", c, s.Y(170), s.Y(100))
		}
		// The margins stay where they are on screen: 20% above the low, 10% below the high.
		if !near(s.Y(100), 200) || !near(s.Y(170), 1000-1-100) {
			t.Errorf("%+v: lo at %v, hi at %v", c, s.Y(100), s.Y(170))
		}
		if p := s.Price(s.Y(123.4)); math.Abs(p-123.4) > 1e-9 {
			t.Errorf("%+v: Price(Y(123.4)) = %v", c, p)
		}
	}
}

func TestManualRangeIsKept(t *testing.T) {
	if r := ManualPriceScale(500, Range{1, 2}, Conv{}, false).Range(); r != (Range{1, 2}) {
		t.Fatalf("range %v", r)
	}
	// A manual scale with an autoscaled one's range and conversion is the same scale.
	auto := NewPriceScaleIn(500, 0.5, 0.5003, 1e-6, Conv{Mode: Log}, true)
	if got := ManualPriceScale(500, auto.Range(), auto.Conv, true); got != auto {
		t.Fatalf("manual %+v, auto %+v", got, auto)
	}
}

func TestModesOnDegenerateData(t *testing.T) {
	cases := [][2]float64{
		{0, 0}, {0.91337, 0.91337}, {0.91337, math.Nextafter(0.91337, 1)}, {-7, -7}, {1e15, 1e15 + 0.125},
		{1e-8, 1e7}, {-1e7, 1e7}, {0, 1e-9}, {math.NaN(), math.NaN()}, {math.Inf(1), math.Inf(-1)},
	}
	for _, c := range []Conv{{Mode: Log}, {Mode: Percent, Base: 0.9}, {Mode: Indexed, Base: -0.9}} {
		for _, r := range cases {
			for _, minMove := range []float64{0, 1e-8, 0.01} {
				done(t, "ticks", func() {
					s := NewPriceScaleIn(600, r[0], r[1], minMove, c, false)
					if !(s.Max > s.Min) || math.IsInf(s.Max-s.Min, 0) {
						t.Errorf("%+v %v: scale %v..%v", c, r, s.Min, s.Max)
					}
					ticks := s.Ticks(FontSize, minMove)
					if len(ticks) > 60 {
						t.Errorf("%+v %v: %d ticks", c, r, len(ticks))
					}
					for _, tk := range ticks {
						if math.IsNaN(tk.Y) || tk.Y < 0 || tk.Y > 599 {
							t.Errorf("%+v %v: tick %+v", c, r, tk)
						}
					}
				})
			}
		}
	}
	// One price is widened by 5 whole points of percent or index, and by 5 price steps in log.
	if s := NewPriceScaleIn(600, 110, 110, 0.01, Conv{Mode: Percent, Base: 100}, false); !near(s.Min, 5) || !near(s.Max, 15) {
		t.Errorf("flat percent range %v", s.Range())
	}
	if s := NewPriceScaleIn(600, 110, 110, 0.01, Conv{Mode: Log}, false); !near(s.Conv.From(s.Min), 109.95) || !near(s.Conv.From(s.Max), 110.05) {
		t.Errorf("flat log range %v..%v", s.Conv.From(s.Min), s.Conv.From(s.Max))
	}
	// Dragged far out, a log scale's top price overflows; it draws no ticks rather than hanging.
	done(t, "overflow", func() { ManualPriceScale(600, Range{-500, 500}, Conv{Mode: Log}, false).Ticks(FontSize, 0.01) })
}

// A price's label is the one its tick has, and in Log the price isn't rounded on the way.
func TestPriceLabel(t *testing.T) {
	for _, tc := range []struct {
		c    Conv
		p    float64
		want string
	}{
		{Conv{}, 1e6, "1.00M"},
		{Conv{Mode: Log}, 1e6, "1.00M"},
		{Conv{Mode: Log}, 50000.25, "50,000.25"},
		{Conv{Mode: Percent, Base: 80}, 60, "−25.00%"},
		{Conv{Mode: Percent, Base: 80}, 80, "0.00%"},
		{Conv{Mode: Indexed, Base: 80}, 60, "75.00"},
		{Conv{Mode: Percent}, 60, "60.00"}, // no base
	} {
		if got := tc.c.PriceLabel(tc.p); got != tc.want {
			t.Errorf("%+v: %v reads %q, want %q", tc.c, tc.p, got, tc.want)
		}
	}
	for p := 1e-6; p < 1e9; p *= 10 { // where FormatPrice changes its digits
		if got, want := (Conv{Mode: Log}).PriceLabel(p), FormatPrice(p); got != want {
			t.Errorf("log: %v reads %q, want %q", p, got, want)
		}
	}
}

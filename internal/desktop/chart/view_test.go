package chart

import (
	"math"
	"testing"
	"time"

	"tradecraft/internal/series"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestZoomKeepsBarUnderCursor(t *testing.T) {
	v := View{Width: 1000, Spacing: 12, Right: 108}
	for _, x := range []float64{0, 250, 999} {
		w := v
		before := w.Index(x)
		w.Zoom(1.7, x, 1, 100)
		if !near(w.Index(x), before) {
			t.Fatalf("x=%v: index %v before zoom, %v after", x, before, w.Index(x))
		}
		if !near(w.Spacing, 12*1.7) {
			t.Fatalf("spacing %v", w.Spacing)
		}
	}
	// Clamped spacing still keeps the anchor.
	w := v
	before := w.Index(400)
	w.Zoom(100, 400, 1, 50)
	if w.Spacing != 50 || !near(w.Index(400), before) {
		t.Fatalf("clamped zoom: spacing %v, index %v want %v", w.Spacing, w.Index(400), before)
	}
}

func TestPanAndVisible(t *testing.T) {
	v := View{Width: 600, Spacing: 10, Right: 99}
	if x := v.X(99); x != 600 {
		t.Fatalf("X(99) = %v", x)
	}
	lo, hi := v.Visible(100)
	if lo != 38 || hi != 99 {
		t.Fatalf("visible %d..%d", lo, hi)
	}
	v.Pan(100) // drag right by 10 bars
	if v.Right != 89 {
		t.Fatalf("right after pan %v", v.Right)
	}
	v.Clamp(100)
	v.Right = -50
	v.Clamp(100)
	if v.Right != 4 {
		t.Fatalf("clamped right %v", v.Right)
	}
}

func TestPriceScaleMargins(t *testing.T) {
	s := NewPriceScale(0, 1000, 100, 170)
	if !near(s.Y(170), 200) || !near(s.Y(100), 900) {
		t.Fatalf("hi at %v, lo at %v", s.Y(170), s.Y(100))
	}
	if !near(s.Price(s.Y(123.4)), 123.4) {
		t.Fatal("Price is not the inverse of Y")
	}
}

func TestPriceTicks(t *testing.T) {
	ticks, step := PriceTicks(10123, 10987, 8)
	if step != 200 || ticks[0] != 10200 || ticks[len(ticks)-1] != 10800 {
		t.Fatalf("step %v ticks %v", step, ticks)
	}
	if s := FormatAxisPrice(0.25, 0.05); s != "0.25" {
		t.Fatalf("axis label %q", s)
	}
}

func TestFormatPrice(t *testing.T) {
	cases := map[float64]string{
		97123.456: "97,123.46", 123456.5: "123,456.50", 42.1: "42.10", 42: "42.00",
		1.23456: "1.2346", 0.0123456: "0.012346", -1500: "-1,500.00",
	}
	for v, want := range cases {
		if got := FormatPrice(v); got != want {
			t.Errorf("FormatPrice(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestTimeMarksPreferBiggerBoundaries(t *testing.T) {
	// Daily bars from 20 Dec 2025 to 10 Feb 2026.
	var bars []series.Candle
	for d := time.Date(2025, 12, 20, 0, 0, 0, 0, time.UTC); d.Before(time.Date(2026, 2, 11, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
		bars = append(bars, series.Candle{Time: d.Unix()})
	}
	w := TimeWeights(bars, time.UTC)
	v := View{Width: float64(len(bars)) * 10, Spacing: 10, Right: float64(len(bars)) - 0.5}
	marks := TimeMarks(v, bars, w, 0, len(bars)-1, 60, time.UTC)
	labels := map[string]bool{}
	for _, m := range marks {
		labels[m.Label] = true
	}
	if !labels["2026"] || !labels["Feb"] {
		t.Fatalf("year and month boundaries missing: %v", marks)
	}
	if labels["1"] {
		t.Fatalf("1 Jan should be labelled as the year: %v", marks)
	}
}

package ta

import (
	"math"

	"tradecraft/internal/series"
)

// CandlePatterns marks engulfing bars, hammers and stars (morning/evening and shooting).
func CandlePatterns(bars []series.Candle) []Marker {
	markers := []Marker{}
	for i := 2; i < len(bars); i++ {
		b, p, pp := bars[i], bars[i-1], bars[i-2]
		body := math.Abs(b.Close - b.Open)
		rng := b.High - b.Low
		if rng == 0 || math.IsNaN(rng) {
			rng = 1e-12
		}
		upper := b.High - jsMax(b.Open, b.Close)
		lower := jsMin(b.Open, b.Close) - b.Low
		pBody := math.Abs(p.Close - p.Open)
		bull, pBull := b.Close > b.Open, p.Close > p.Open
		pRange := p.High - p.Low
		if pRange == 0 || math.IsNaN(pRange) {
			pRange = 1
		}
		name, up := "", true
		switch {
		case !pBull && bull && b.Open <= p.Close && b.Close >= p.Open && body > pBody:
			name = "Engulfing"
		case pBull && !bull && b.Open >= p.Close && b.Close <= p.Open && body > pBody:
			name, up = "Engulfing", false
		case lower >= 2*body && upper <= body*0.5 && body/rng < 0.35:
			name = "Hammer"
		case upper >= 2*body && lower <= body*0.5 && body/rng < 0.35:
			name, up = "Star", false
		case pp.Close < pp.Open && math.Abs(p.Close-p.Open)/pRange < 0.3 && bull && b.Close > (pp.Open+pp.Close)/2:
			name = "Star"
		case pp.Close > pp.Open && math.Abs(p.Close-p.Open)/pRange < 0.3 && !bull && b.Close < (pp.Open+pp.Close)/2:
			name, up = "Star", false
		}
		if name == "" {
			continue
		}
		m := Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: "#1c9f77", Text: name}
		if !up {
			m.Position, m.Shape, m.Color = "aboveBar", "arrowDown", "#e0506a"
		}
		markers = append(markers, m)
	}
	return markers
}

// pivotMarkers finds pivot highs and lows like ta.pivothigh / ta.pivotlow: a bar is a pivot once `right`
// later bars have closed and nothing in its window of left + right + 1 bars beats it. Ties go to the
// earlier bar: the pivot must be strictly beyond the `left` bars before it and at least level with the
// `right` bars after it. The label sits on the pivot bar itself and shows its price.
func pivotMarkers(bars []series.Candle, left, right int) []Marker {
	markers := []Marker{}
	for c := left; c+right < len(bars); c++ {
		if c < 0 {
			continue
		}
		b := bars[c]
		isHigh, isLow := true, true
		for j := 1; j <= left; j++ {
			if bars[c-j].High >= b.High {
				isHigh = false
			}
			if bars[c-j].Low <= b.Low {
				isLow = false
			}
		}
		for j := 1; j <= right; j++ {
			if bars[c+j].High > b.High {
				isHigh = false
			}
			if bars[c+j].Low < b.Low {
				isLow = false
			}
		}
		if isHigh {
			markers = append(markers, Marker{Time: b.Time, Position: "aboveBar", Shape: "circle", Color: "#e0506a", Text: jsString(b.High)})
		}
		if isLow {
			markers = append(markers, Marker{Time: b.Time, Position: "belowBar", Shape: "circle", Color: "#1c9f77", Text: jsString(b.Low)})
		}
	}
	return markers
}

// fractalMarkers finds Williams fractals with the rules of TradingView's built-in: the n bars after the
// fractal bar must be strictly lower (higher for a down fractal); before it there must be n strictly lower
// bars, optionally behind up to four bars that only match it. Marked on the fractal bar, so the newest n
// bars never carry one.
func fractalMarkers(bars []series.Candle, n int) []Marker {
	markers := []Marker{}
	// val(i) is "more extreme is higher": highs for an up fractal, negated lows for a down fractal. Past
	// either end it is NaN, which fails every comparison, as undefined does in JS.
	high := func(i int) float64 {
		if i < 0 || i >= len(bars) {
			return nan
		}
		return bars[i].High
	}
	low := func(i int) float64 {
		if i < 0 || i >= len(bars) {
			return nan
		}
		return -bars[i].Low
	}
	isFractal := func(c int, val func(int) float64) bool {
		x := val(c)
		for j := 1; j <= n; j++ {
			if !(val(c+j) < x) {
				return false
			}
		}
		for k := 0; k <= 4; k++ {
			ok := true
			for j := 1; j <= k; j++ {
				if !(val(c-j) <= x) {
					ok = false
				}
			}
			for j := 1; j <= n && ok; j++ {
				if !(val(c-k-j) < x) {
					ok = false
				}
			}
			if ok {
				return true
			}
		}
		return false
	}
	for c := n; c+n < len(bars); c++ {
		if c < 0 {
			continue
		}
		if isFractal(c, high) {
			markers = append(markers, Marker{Time: bars[c].Time, Position: "aboveBar", Shape: "arrowDown", Color: "#e0506a"})
		}
		if isFractal(c, low) {
			markers = append(markers, Marker{Time: bars[c].Time, Position: "belowBar", Shape: "arrowUp", Color: "#1c9f77"})
		}
	}
	return markers
}

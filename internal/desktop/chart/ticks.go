package chart

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/series"
)

// PriceTicks returns round prices between lo and hi, at most about maxTicks of them, stepping by
// 1, 2, 2.5 or 5 times a power of ten.
func PriceTicks(lo, hi float64, maxTicks int) (ticks []float64, step float64) {
	if !(hi > lo) || maxTicks < 1 {
		return nil, 0
	}
	raw := (hi - lo) / float64(maxTicks)
	pow := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if step = m * pow; step >= raw {
			break
		}
	}
	for p := math.Ceil(lo/step) * step; p <= hi; p += step {
		ticks = append(ticks, p)
	}
	return ticks, step
}

// FormatPrice follows fmtPrice in web/js/api.js (en-US locale): up to 2 decimals from 100, 4 from
// 1, 6 from 0.01 and 8 below that, never fewer than 2, with thousands separators.
func FormatPrice(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	a := math.Abs(v)
	d := 8
	switch {
	case a >= 100:
		d = 2
	case a >= 1:
		d = 4
	case a >= 0.01:
		d = 6
	}
	s := strconv.FormatFloat(v, 'f', d, 64)
	// toLocaleString with maximumFractionDigits d and minimum 2: trim zeros past 2 decimals.
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		end := len(s)
		for end > dot+3 && s[end-1] == '0' {
			end--
		}
		s = s[:end]
	}
	return groupThousands(s)
}

// FormatAxisPrice formats an axis tick with the step's decimals, as the price scale does.
func FormatAxisPrice(v, step float64) string {
	d := 0
	for d < 8 && math.Abs(step*math.Pow(10, float64(d))-math.Round(step*math.Pow(10, float64(d)))) > 1e-9 {
		d++
	}
	return groupThousands(strconv.FormatFloat(v, 'f', d, 64))
}

func groupThousands(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, frac := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, frac = s[:dot], s[dot:]
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	b.WriteString(frac)
	return b.String()
}

// FormatVolume is the "volume" price format: 1.2K, 3.4M, 5.6B.
func FormatVolume(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return strconv.FormatFloat(v/1e9, 'f', 2, 64) + "B"
	case a >= 1e6:
		return strconv.FormatFloat(v/1e6, 'f', 2, 64) + "M"
	case a >= 1e3:
		return strconv.FormatFloat(v/1e3, 'f', 2, 64) + "K"
	}
	return strconv.FormatFloat(v, 'f', 0, 64)
}

// Time-mark weights, highest first, like Lightweight Charts' tick mark weights.
const (
	wMinute uint8 = iota + 1
	wHour
	wDay
	wMonth
	wYear
)

// TimeWeights gives each bar the size of the calendar boundary it starts (a new year, month,
// day, hour or minute), in loc. Bar 0 counts as a new year.
func TimeWeights(bars []series.Candle, loc *time.Location) []uint8 {
	w := make([]uint8, len(bars))
	var prev time.Time
	for i, b := range bars {
		t := time.Unix(b.Time, 0).In(loc)
		switch {
		case i == 0 || t.Year() != prev.Year():
			w[i] = wYear
		case t.Month() != prev.Month():
			w[i] = wMonth
		case t.Day() != prev.Day():
			w[i] = wDay
		case t.Hour() != prev.Hour():
			w[i] = wHour
		default:
			w[i] = wMinute
		}
		prev = t
	}
	return w
}

// TimeMark is one label on the time axis.
type TimeMark struct {
	Index int
	Label string
}

// TimeMarks picks labels for bars lo..hi: bigger boundaries first, each at least minGap px from
// the others, the way Lightweight Charts spaces its time scale.
func TimeMarks(v View, bars []series.Candle, weights []uint8, lo, hi int, minGap float64, loc *time.Location) []TimeMark {
	var taken []float64 // x of accepted marks, kept sorted
	var marks []TimeMark
	fits := func(x float64) bool {
		k := sort.SearchFloat64s(taken, x)
		return (k == len(taken) || taken[k]-x >= minGap) && (k == 0 || x-taken[k-1] >= minGap)
	}
	for w := wYear; w >= wMinute; w-- {
		for i := lo; i <= hi; i++ {
			if weights[i] != w {
				continue
			}
			x := v.X(float64(i))
			if x < 0 || x > v.Width || !fits(x) {
				continue
			}
			k := sort.SearchFloat64s(taken, x)
			taken = append(taken, 0)
			copy(taken[k+1:], taken[k:])
			taken[k] = x
			marks = append(marks, TimeMark{i, timeLabel(time.Unix(bars[i].Time, 0).In(loc), w)})
		}
	}
	return marks
}

func timeLabel(t time.Time, w uint8) string {
	switch w {
	case wYear:
		return strconv.Itoa(t.Year())
	case wMonth:
		return t.Format("Jan")
	case wDay:
		return strconv.Itoa(t.Day())
	}
	return t.Format("15:04")
}

package drawings

import (
	"math"
	"strconv"
	"strings"
)

// Stats is what a range's label says about the way from a to b (measurements 25.4, 24.6 and 30.4).
type Stats struct {
	Change, Percent float64 // b's price less a's, and that as a percent of a's (0 from a price of 0)
	Ticks           float64 // Change in price steps, a whole number: one too large for an int64 stays whole
	Bars            int     // whole bars from a to b
	Seconds         float64 // b's time less a's: calendar time, weekends counted
	Volume          float64 // of the bars from a's to b's, both counted, that the chart has
	HasVolume       bool    // some bar between them has a volume
}

// StatsOf is the way from a to b in sp. Without bars it has the change alone.
func StatsOf(sp Space, a, b Point) Stats { return statsOf(sp, a, b, true) }

// statsOf is StatsOf, with the volume only when volume is set: summing it reads every bar between the
// points, which a range that doesn't show it needn't do in every build.
func statsOf(sp Space, a, b Point, volume bool) Stats {
	s := Stats{Change: b.Price - a.Price, Seconds: b.Time - a.Time}
	if a.Price != 0 {
		s.Percent = s.Change / math.Abs(a.Price) * 100
	}
	if mm := sp.MinMove(); mm > 0 {
		s.Ticks = math.Round(s.Change / mm)
	}
	axis := sp.Axis()
	ia, okA := axis.Index(a.Time)
	ib, okB := axis.Index(b.Time)
	if !okA || !okB {
		return s
	}
	from, to := int(math.Round(ia)), int(math.Round(ib))
	s.Bars = to - from
	if !volume {
		return s
	}
	// The bars the chart has between them; past either end there are none to count.
	for i := max(min(from, to), 0); i <= max(from, to); i++ {
		bar, ok := sp.Bar(i)
		if !ok {
			break
		}
		if v := bar.Volume; finite(v) && v != 0 {
			s.Volume += v
			s.HasVolume = true
		}
	}
	return s
}

// PriceLine is the change as the price axis writes a price, the percent with two decimals in brackets, and
// the change in price steps with thousands separators: "12,384.16 (20.82%) 1,238,416",
// "−30,272.97 (−26.82%) −3,027,297". Each part has U+2212 when its own rounded number is below zero, so a
// change smaller than a step reads "0.00 (0.00%) 0".
func (s Stats) PriceLine(sp Space) string {
	minus := func(neg bool, text string) string {
		if neg && strings.Trim(text, "0.,") != "" {
			return "−" + text
		}
		return text
	}
	return minus(s.Change < 0, sp.PriceText(math.Abs(s.Change))) +
		" (" + minus(s.Percent < 0, strconv.FormatFloat(math.Abs(s.Percent), 'f', 2, 64)) + "%) " +
		minus(s.Ticks < 0, groupThousands(strconv.FormatFloat(math.Abs(s.Ticks), 'f', 0, 64)))
}

// falls is whether the way from a to b is down by a price step or more: a change smaller than a step is a
// rise, as its price line has no sign. Without a step, any fall is.
func falls(sp Space, a, b Point) bool {
	if mm := sp.MinMove(); mm > 0 {
		return math.Round((b.Price-a.Price)/mm) < 0
	}
	return b.Price < a.Price
}

// TimeLine is the bars and the time between the points in days, hours, minutes and seconds, a part of zero
// left out: "33 bars, 33d", "26 bars, 1d 2h", "5 bars, 5h". TradingView writes no weeks or years. Leftward
// both numbers have an ASCII hyphen, "-5 bars, -5h"; both points on one bar it is "0 bars, " (measurements
// 30.4). Minutes and seconds are (P): no range under an hour was measured; seconds come from the seconds
// intervals, "20 bars, 20s", and a minute chart's span keeps them, "3h 1m 30s".
func (s Stats) TimeLine() string {
	return strconv.Itoa(s.Bars) + " bars, " + span(s.Seconds)
}

// span is secs as days, hours, minutes and seconds, "" for none.
func span(secs float64) string {
	n := int64(math.Round(math.Abs(secs)))
	var parts []string
	for _, u := range []struct {
		n    int64
		unit string
	}{{n / 86400, "d"}, {n % 86400 / 3600, "h"}, {n % 3600 / 60, "m"}, {n % 60, "s"}} {
		if u.n > 0 {
			parts = append(parts, strconv.FormatInt(u.n, 10)+u.unit)
		}
	}
	if len(parts) > 0 && secs < 0 {
		parts[0] = "-" + parts[0]
	}
	return strings.Join(parts, " ")
}

// VolumeLine is "Vol " and the volume as the legend writes it, with a narrow no-break space (U+202F) before
// its K, M or B: "Vol 28.39 K". Without volume it is "Vol 0", as on TradingView (measurements 30.4).
func (s Stats) VolumeLine(sp Space) string {
	if !s.HasVolume {
		return "Vol 0"
	}
	return "Vol " + strings.Replace(sp.VolumeText(s.Volume), " ", " ", 1)
}

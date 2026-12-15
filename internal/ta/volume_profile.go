package ta

import (
	"math"
	"strings"

	"tradecraft/internal/series"
)

// The vpvr, svp and frvp indicators only pass their settings to the chart, which builds the profiles
// (quant-terminal/public/js/volume-profile.js). These are that file's pure parts, for server-side use
// (a point of control or value area in a scan) and for the reference tests.

// Profile is the volume per price row over some bars, split into up and down volume, with the point of
// control (the busiest row) and the value area (the rows around it holding the asked-for share).
type Profile struct {
	Lo, Step float64   // the bottom of row 0 and the height of a row
	Up, Down []float64 // volume of bars that closed up (or flat) and down, per row
	Total    []float64
	POC      int // busiest row
	VALow    int // value area, first and last row
	VAHigh   int
	Max      float64 // the busiest row's volume
}

// VolumeProfileOf builds the profile of bars in rows rows, with a value area of valueAreaPct percent.
// It returns nil when the bars have no price range or no volume (JS VolumeProfile.profile).
func VolumeProfileOf(bars []series.Candle, rows int, valueAreaPct float64) *Profile {
	p := &Profile{}
	if !VolumeProfileInto(p, bars, rows, valueAreaPct) {
		return nil
	}
	return p
}

// VolumeProfileInto is VolumeProfileOf into p, in the slices p has where they hold rows values, so that
// a chart can build profiles as it draws without garbage. It returns false where VolumeProfileOf
// returns nil, and p is then not a profile.
func VolumeProfileInto(p *Profile, bars []series.Candle, rows int, valueAreaPct float64) bool {
	hi, lo := math.Inf(-1), math.Inf(1)
	for _, b := range bars {
		hi = jsMax(hi, b.High)
		lo = jsMin(lo, b.Low)
	}
	if math.IsNaN(hi) || math.IsInf(hi, 0) || hi <= lo || rows <= 0 {
		return false
	}
	step := (hi - lo) / float64(rows)
	up, down, total := zeros(p.Up, rows), zeros(p.Down, rows), zeros(p.Total, rows)
	for _, b := range bars {
		v := orZero(b.Volume)
		if v == 0 {
			continue
		}
		a := int(jsMin(float64(rows-1), math.Floor((b.Low-lo)/step)))
		z := int(jsMin(float64(rows-1), math.Floor((b.High-lo)/step)))
		share := v / float64(z-a+1)
		side := down
		if b.Close >= b.Open {
			side = up
		}
		for k := a; k <= z; k++ {
			side[k] += share
		}
	}
	sum := 0.0
	for k := range total {
		total[k] = up[k] + down[k]
		sum += total[k]
	}
	*p = Profile{Up: up, Down: down, Total: total}
	if sum == 0 || math.IsNaN(sum) {
		return false
	}
	poc := 0
	for k, t := range total {
		if t > total[poc] {
			poc = k
		}
	}
	inside, a, z := total[poc], poc, poc
	for inside < (sum*valueAreaPct)/100 && (a > 0 || z < rows-1) {
		below, above := -1.0, -1.0
		if a > 0 {
			below = total[a-1]
		}
		if z < rows-1 {
			above = total[z+1]
		}
		if above >= below {
			z++
			inside += total[z]
		} else {
			a--
			inside += total[a]
		}
	}
	mx := math.Inf(-1)
	for _, t := range total {
		mx = jsMax(mx, t)
	}
	*p = Profile{Lo: lo, Step: step, Up: up, Down: down, Total: total, POC: poc, VALow: a, VAHigh: z, Max: mx}
	return true
}

// zeros is n zeros in s if it has room for them, or in a new slice.
func zeros(s []float64, n int) []float64 {
	if cap(s) < n {
		return make([]float64, n)
	}
	s = s[:n]
	clear(s)
	return s
}

// ProfilePeriod is the session length a session volume profile uses: the choice lower-cased, or for
// "Auto" days on intraday charts, months on daily ones and years on weekly and slower.
func ProfilePeriod(choice string, tfSeconds int64) string {
	if choice != "" && choice != "Auto" {
		return strings.ToLower(choice)
	}
	switch {
	case tfSeconds < 86400:
		return "day"
	case tfSeconds < 7*86400:
		return "month"
	}
	return "year"
}

// Span is a range of bar indexes, both ends included.
type Span struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// ProfileSessions splits the bars into runs that share a period  by the trading days of on's
// symbol, as VWAP's anchor does. Bars before and after the regular session are in the day's: the help page on the
// Session Volume Profile (support/solutions/43000703072) says so of "All", its default.
func ProfileSessions(bars []series.Candle, period string, on On) []Span {
	out := []Span{}
	days := daysOf(bars, on)
	var key int64
	have := false
	for i, b := range bars {
		k := days.period(b.Time, period)
		if !have || k != key {
			out = append(out, Span{i, i})
			key, have = k, true
		} else {
			out[len(out)-1].To = i
		}
	}
	return out
}

// RangeSpan is the bars a fixed range profile covers: from the first bar at or after fromTime to the last
// at or before toTime. A 0 end runs to the latest bar, a 0 start means the last 150 bars, ends the wrong
// way round are swapped, and ok is false when the range holds no bars.
func RangeSpan(bars []series.Candle, fromTime, toTime int64) (Span, bool) {
	n := len(bars)
	if n == 0 {
		return Span{}, false
	}
	t0, t1 := fromTime, toTime
	if t0 != 0 && t1 != 0 && t1 < t0 {
		t0, t1 = t1, t0
	}
	a := max(0, n-150)
	if t0 != 0 {
		a = -1
		for i, b := range bars {
			if b.Time >= t0 {
				a = i
				break
			}
		}
	}
	if a < 0 {
		return Span{}, false
	}
	z := n - 1
	if t1 != 0 {
		z = -1
		for i := n - 1; i >= 0; i-- {
			if bars[i].Time <= t1 {
				z = i
				break
			}
		}
	}
	if z < a {
		return Span{}, false
	}
	return Span{a, z}, true
}

// Package seasonals is web/lib/seasonals.js in Go: how a symbol moved through each calendar year, from daily
// bars (UTC dates). Each year's path is measured from the previous year's last close, so 1 January's move
// counts; a year whose year before is missing is measured from its first open. The watchlist's details draw
// it (overview, decision 26).
//
// It imports only internal/series of this module, so that the page's wasm build may link it.
package seasonals

import (
	"slices"
	"time"

	"tradecraft/internal/series"
)

// Point is a day of a year's path: the change in % from the base by the close of that day of the year (1 is
// 1 January).
type Point struct {
	Doy int
	Pct float64
}

// Year is one calendar year's path. Total is its last point's change; HasTotal is false for a year without
// points, which the bars never give. Complete is whether the whole year is held: it isn't the current year,
// the year before it is there, and its last bar is after day 350.
type Year struct {
	Year     int
	Points   []Point
	Total    float64
	HasTotal bool
	Complete bool
}

// MonthRow is one year's monthly changes: each month's last close against the month before's (the year's base
// for its first month with bars). Has is false for a month without bars.
type MonthRow struct {
	Year     int
	Months   [12]float64
	Has      [12]bool
	Total    float64
	HasTotal bool
}

// MonthAvg is a calendar month over every year that has it: the average change, the share of years in which
// it rose (in %), and how many years count. N is 0 for a month no year has.
type MonthAvg struct {
	Avg, UpPct float64
	N          int
}

// Result is the browser's: the years oldest first, the monthly table, the average path over the complete
// years (366 points, none when no year is complete), and each month's average.
type Result struct {
	Years         []Year
	Monthly       []MonthRow
	Average       []Point
	MonthAvg      [12]MonthAvg
	CompleteYears int
}

// dayOfYear is the UTC day of the year of t, 1 for 1 January.
func dayOfYear(t int64) int { return time.Unix(t, 0).UTC().YearDay() }

// Of is bars' seasonals, the bars a day's each, oldest first. thisYear is the current year, which is never
// complete: the browser reads it from its clock.
func Of(bars []series.Candle, thisYear int) Result {
	byYear := map[int][]series.Candle{}
	var list []int
	for _, b := range bars {
		y := time.Unix(b.Time, 0).UTC().Year()
		if _, ok := byYear[y]; !ok {
			list = append(list, y)
		}
		byYear[y] = append(byYear[y], b)
	}
	slices.Sort(list)
	var r Result
	for k, y := range list {
		rows := byYear[y]
		hasPrev := k > 0 && list[k-1] == y-1
		base := rows[0].Open
		if hasPrev {
			prev := byYear[y-1]
			base = prev[len(prev)-1].Close
		}
		yr := Year{Year: y, Points: make([]Point, len(rows))}
		for i, b := range rows {
			yr.Points[i] = Point{Doy: dayOfYear(b.Time), Pct: (b.Close/base - 1) * 100}
		}
		if n := len(yr.Points); n > 0 {
			yr.Total, yr.HasTotal = yr.Points[n-1].Pct, true
		}
		yr.Complete = y != thisYear && hasPrev && dayOfYear(rows[len(rows)-1].Time) > 350
		r.Years = append(r.Years, yr)

		row := MonthRow{Year: y, Total: yr.Total, HasTotal: yr.HasTotal}
		last := base
		for m := range 12 {
			close, has := 0.0, false
			for _, b := range rows {
				if int(time.Unix(b.Time, 0).UTC().Month())-1 == m {
					close, has = b.Close, true
				}
			}
			if !has {
				continue
			}
			row.Months[m], row.Has[m] = (close/last-1)*100, true
			last = close
		}
		r.Monthly = append(r.Monthly, row)
	}

	// The average path over the complete years: each year sampled per day of the year, carrying the last value
	// over weekends and holidays.
	var done []Year
	for _, y := range r.Years {
		if y.Complete {
			done = append(done, y)
		}
	}
	r.CompleteYears = len(done)
	if len(done) > 0 {
		sampled := make([][367]float64, len(done))
		for k, y := range done {
			i, cur := 0, 0.0
			for d := 1; d <= 366; d++ {
				for i < len(y.Points) && y.Points[i].Doy <= d {
					cur = y.Points[i].Pct
					i++
				}
				sampled[k][d] = cur
			}
		}
		for d := 1; d <= 366; d++ {
			sum := 0.0
			for k := range sampled {
				sum += sampled[k][d]
			}
			r.Average = append(r.Average, Point{Doy: d, Pct: sum / float64(len(sampled))})
		}
	}
	for m := range 12 {
		var a MonthAvg
		sum, up := 0.0, 0
		for _, row := range r.Monthly {
			if !row.Has[m] {
				continue
			}
			a.N++
			sum += row.Months[m]
			if row.Months[m] > 0 {
				up++
			}
		}
		if a.N > 0 {
			a.Avg, a.UpPct = sum/float64(a.N), float64(up)/float64(a.N)*100
		}
		r.MonthAvg[m] = a
	}
	return r
}
